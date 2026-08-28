package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	kiroTokenRefreshSkew   = 10 * time.Minute
	kiroTokenCacheSkew     = 5 * time.Minute
	kiroDefaultRegion      = "us-east-1"
	kiroIDEVersion         = "0.7.5"
	kiroOriginAIEditor     = "AI_EDITOR"
	kiroChatTriggerManual  = "MANUAL"

	kiroRefreshURLTemplate = "https://prod.%s.auth.desktop.kiro.dev/refreshToken"
	kiroSSOOIDCURLTemplate = "https://oidc.%s.amazonaws.com/token"

	// generateAssistantResponse endpoint (codewhisperer host).
	KiroAPIPath    = "/generateAssistantResponse"

	kiroAPIHostTemplate = "https://codewhisperer.%s.amazonaws.com"

	kiroAuthMethodSocial = "social"
	kiroAuthMethodOIDC   = "builder-id"
)

// KiroTokenCache token cache interface (reuse GeminiTokenCache).
type KiroTokenCache = GeminiTokenCache

// KiroCredentials holds all credential fields for a Kiro account.
type KiroCredentials struct {
	UUID                  string
	AccessToken           string
	RefreshToken          string
	ClientID              string
	ClientSecret          string
	ClientSecretExpiresAt int64
	AuthMethod            string
	ExpiresAt             string
	ProfileARN            string
	Region                string
}

// KiroTokenProvider manages access_token for Kiro accounts.
type KiroTokenProvider struct {
	accountRepo AccountRepository
	tokenCache  KiroTokenCache
	httpClient  *http.Client
}

func NewKiroTokenProvider(
	accountRepo AccountRepository,
	tokenCache KiroTokenCache,
) *KiroTokenProvider {
	return &KiroTokenProvider{
		accountRepo: accountRepo,
		tokenCache:  tokenCache,
		httpClient:  &http.Client{Timeout: 30 * time.Second},
	}
}

// GetAccessToken returns a valid access_token for a Kiro account.
func (p *KiroTokenProvider) GetAccessToken(ctx context.Context, account *Account) (string, error) {
	if account == nil {
		return "", errors.New("account is nil")
	}
	if account.Platform != PlatformAnthropic || account.Type != AccountTypeKiro {
		return "", errors.New("not a kiro account (must be platform=anthropic type=kiro)")
	}

	cacheKey := kiroTokenCacheKey(account)
	if p.tokenCache != nil {
		if token, err := p.tokenCache.GetAccessToken(ctx, cacheKey); err == nil && strings.TrimSpace(token) != "" {
			return token, nil
		}
	}

	creds := kiroCredsFromAccount(account)

	// If token still valid, use it.
	if strings.TrimSpace(creds.AccessToken) != "" && !kiroIsExpiryNear(creds.ExpiresAt, kiroTokenRefreshSkew) {
		if p.tokenCache != nil {
			_ = p.tokenCache.SetAccessToken(ctx, cacheKey, creds.AccessToken, time.Minute*5)
		}
		return creds.AccessToken, nil
	}

	// Try to refresh.
	if strings.TrimSpace(creds.RefreshToken) != "" {
		newToken, newRefresh, newExpiry, err := p.refreshToken(ctx, creds)
		if err == nil {
			p.persistCreds(ctx, account, newToken, newRefresh, newExpiry)
			if p.tokenCache != nil {
				ttl := time.Until(newExpiry) - kiroTokenCacheSkew
				if ttl < time.Minute {
					ttl = time.Minute
				}
				_ = p.tokenCache.SetAccessToken(ctx, cacheKey, newToken, ttl)
			}
			return newToken, nil
		}
		// Fall through to existing token if refresh failed.
	}

	if strings.TrimSpace(creds.AccessToken) == "" {
		return "", errors.New("kiro access_token not found in credentials and refresh failed")
	}
	return creds.AccessToken, nil
}

// ForceRefreshAccessToken forces a token refresh regardless of expiry.
func (p *KiroTokenProvider) ForceRefreshAccessToken(ctx context.Context, account *Account) (string, error) {
	creds := kiroCredsFromAccount(account)
	if strings.TrimSpace(creds.RefreshToken) == "" {
		return "", errors.New("kiro refresh_token not found in credentials")
	}
	newToken, newRefresh, newExpiry, err := p.refreshToken(ctx, creds)
	if err != nil {
		return "", err
	}
	p.persistCreds(ctx, account, newToken, newRefresh, newExpiry)
	cacheKey := kiroTokenCacheKey(account)
	if p.tokenCache != nil {
		ttl := time.Until(newExpiry) - kiroTokenCacheSkew
		if ttl < time.Minute {
			ttl = time.Minute
		}
		_ = p.tokenCache.SetAccessToken(ctx, cacheKey, newToken, ttl)
	}
	return newToken, nil
}

func (p *KiroTokenProvider) refreshToken(ctx context.Context, creds KiroCredentials) (string, string, time.Time, error) {
	if creds.ClientID != "" && creds.ClientSecret != "" {
		return p.refreshSSOOIDC(ctx, creds)
	}
	return p.refreshSocial(ctx, creds)
}

func (p *KiroTokenProvider) refreshSocial(ctx context.Context, creds KiroCredentials) (string, string, time.Time, error) {
	region := creds.Region
	if region == "" {
		region = kiroDefaultRegion
	}
	body, _ := json.Marshal(map[string]string{"refreshToken": creds.RefreshToken})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf(kiroRefreshURLTemplate, region), bytes.NewReader(body))
	if err != nil {
		return "", "", time.Time{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", kiroUserAgentHeader(creds))

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", "", time.Time{}, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 400 {
		return "", "", time.Time{}, fmt.Errorf("kiro social token refresh failed: status=%d body=%s", resp.StatusCode, truncateString(string(respBody), 200))
	}

	var out struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		ProfileARN   string `json:"profileArn"`
		ExpiresIn    int64  `json:"expiresIn"`
	}
	if err := json.Unmarshal(respBody, &out); err != nil {
		return "", "", time.Time{}, err
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		return "", "", time.Time{}, errors.New("kiro social token refresh returned empty accessToken")
	}
	expiresIn := out.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	newRefresh := out.RefreshToken
	if newRefresh == "" {
		newRefresh = creds.RefreshToken
	}
	return out.AccessToken, newRefresh, time.Now().Add(time.Duration(expiresIn) * time.Second), nil
}

func (p *KiroTokenProvider) refreshSSOOIDC(ctx context.Context, creds KiroCredentials) (string, string, time.Time, error) {
	if creds.ClientSecretExpiresAt > 0 && time.Unix(creds.ClientSecretExpiresAt, 0).Before(time.Now()) {
		return "", "", time.Time{}, errors.New("kiro oidc client credentials expired; re-authenticate the account")
	}
	region := creds.Region
	if region == "" {
		region = kiroDefaultRegion
	}
	body, _ := json.Marshal(map[string]string{
		"grantType":    "refresh_token",
		"clientId":     creds.ClientID,
		"clientSecret": creds.ClientSecret,
		"refreshToken": creds.RefreshToken,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf(kiroSSOOIDCURLTemplate, region), bytes.NewReader(body))
	if err != nil {
		return "", "", time.Time{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", "", time.Time{}, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 400 {
		return "", "", time.Time{}, fmt.Errorf("kiro oidc token refresh failed: status=%d body=%s", resp.StatusCode, truncateString(string(respBody), 200))
	}

	var out struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		ExpiresIn    int64  `json:"expiresIn"`
	}
	if err := json.Unmarshal(respBody, &out); err != nil {
		return "", "", time.Time{}, err
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		return "", "", time.Time{}, errors.New("kiro oidc refresh returned empty accessToken")
	}
	expiresIn := out.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	newRefresh := out.RefreshToken
	if newRefresh == "" {
		newRefresh = creds.RefreshToken
	}
	return out.AccessToken, newRefresh, time.Now().Add(time.Duration(expiresIn) * time.Second), nil
}

func (p *KiroTokenProvider) persistCreds(ctx context.Context, account *Account, newToken, newRefresh string, newExpiry time.Time) {
	creds := account.Credentials
	if creds == nil {
		creds = make(map[string]interface{})
	}
	creds["access_token"] = newToken
	if newRefresh != "" {
		creds["refresh_token"] = newRefresh
	}
	creds["expires_at"] = newExpiry.UTC().Format(time.RFC3339)
	_ = persistAccountCredentials(ctx, p.accountRepo, account, creds)
}

// KiroAPIHost returns the codewhisperer API host for the given account's region.
func KiroAPIHost(account *Account) string {
	region := account.GetCredential("region")
	if region == "" {
		region = kiroDefaultRegion
	}
	return fmt.Sprintf(kiroAPIHostTemplate, region)
}

// KiroProfileARN returns the profileArn for the account (may be empty).
func KiroProfileARN(account *Account) string {
	return account.GetCredential("profile_arn")
}

func kiroTokenCacheKey(account *Account) string {
	profileARN := strings.TrimSpace(account.GetCredential("profile_arn"))
	if profileARN != "" {
		return "kiro:arn:" + profileARN
	}
	return fmt.Sprintf("kiro:account:%d", account.ID)
}

func kiroCredsFromAccount(account *Account) KiroCredentials {
	return KiroCredentials{
		UUID:                  account.GetCredential("uuid"),
		AccessToken:           firstKiroCred(account, "access_token", "accessToken"),
		RefreshToken:          firstKiroCred(account, "refresh_token", "refreshToken"),
		ClientID:              firstKiroCred(account, "client_id", "clientId"),
		ClientSecret:          firstKiroCred(account, "client_secret", "clientSecret"),
		ClientSecretExpiresAt: account.GetCredentialAsInt64("client_secret_expires_at"),
		AuthMethod:            firstKiroCred(account, "auth_method", "authMethod"),
		ExpiresAt:             firstKiroCred(account, "expires_at", "expiresAt"),
		ProfileARN:            firstKiroCred(account, "profile_arn", "profileArn"),
		Region:                kiroCredRegion(account),
	}
}

func kiroCredRegion(account *Account) string {
	r := strings.TrimSpace(account.GetCredential("region"))
	if r == "" {
		return kiroDefaultRegion
	}
	return r
}

func firstKiroCred(account *Account, keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(account.GetCredential(key)); v != "" {
			return v
		}
	}
	return ""
}

func kiroIsExpiryNear(raw string, skew time.Duration) bool {
	if strings.TrimSpace(raw) == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return true
	}
	return time.Until(t) <= skew
}

// kiroUserAgentHeader builds the User-Agent header value for token refresh requests.
func kiroUserAgentHeader(creds KiroCredentials) string {
	machineID := kiroMachineID(creds)
	osName := runtime.GOOS + "#" + runtime.GOARCH
	nodeVersion := "20.0.0"
	return fmt.Sprintf("aws-sdk-js/1.0.0 ua/2.1 os/%s lang/js md/nodejs#%s api/codewhispererruntime#1.0.0 m/E KiroIDE-%s-%s",
		osName, nodeVersion, kiroIDEVersion, machineID)
}

// kiroHTTPHeaders returns the required headers for a Kiro API request.
func kiroHTTPHeaders(accessToken string, creds KiroCredentials) map[string]string {
	machineID := kiroMachineID(creds)
	osName := runtime.GOOS + "#" + runtime.GOARCH
	nodeVersion := "20.0.0"
	return map[string]string{
		"Authorization":          "Bearer " + accessToken,
		"Content-Type":           "application/json",
		"Accept":                 "application/json",
		"amz-sdk-request":        "attempt=1; max=1",
		"amz-sdk-invocation-id":  uuid.New().String(),
		"x-amzn-kiro-agent-mode": "vibe",
		"x-amz-user-agent":       fmt.Sprintf("aws-sdk-js/1.0.0 KiroIDE-%s-%s", kiroIDEVersion, machineID),
		"user-agent":             fmt.Sprintf("aws-sdk-js/1.0.0 ua/2.1 os/%s lang/js md/nodejs#%s api/codewhispererruntime#1.0.0 m/E KiroIDE-%s-%s", osName, nodeVersion, kiroIDEVersion, machineID),
		"Connection":             "close",
	}
}

func kiroMachineID(creds KiroCredentials) string {
	key := firstNonEmptyStr(creds.UUID, creds.ProfileARN, creds.ClientID, os.Getenv("HOSTNAME"), "KIRO_DEFAULT_MACHINE")
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
