package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// KiroGatewayService handles forwarding Anthropic /v1/messages requests to Kiro API.
type KiroGatewayService struct {
	accountRepo    AccountRepository
	tokenProvider  *KiroTokenProvider
	httpUpstream   HTTPUpstream
	settingService *SettingService
}

func NewKiroGatewayService(
	accountRepo AccountRepository,
	tokenProvider *KiroTokenProvider,
	httpUpstream HTTPUpstream,
	settingService *SettingService,
) *KiroGatewayService {
	return &KiroGatewayService{
		accountRepo:    accountRepo,
		tokenProvider:  tokenProvider,
		httpUpstream:   httpUpstream,
		settingService: settingService,
	}
}

// Forward forwards an Anthropic /v1/messages request to Kiro API.
func (s *KiroGatewayService) Forward(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	body []byte,
) (*ForwardResult, error) {
	startTime := time.Now()
	prefix := logPrefix(getSessionID(c), account.Name)

	// 1. Get access token.
	accessToken, err := s.tokenProvider.GetAccessToken(ctx, account)
	if err != nil {
		logger.LegacyPrintf("service.kiro_gateway", "%s failed to get access token: %v", prefix, err)
		return nil, &UpstreamFailoverError{
			StatusCode:   http.StatusBadGateway,
			ResponseBody: buildClaudeErrorJSON("authentication_error", "Failed to get Kiro access token"),
		}
	}

	requestedModel := kiroExtractModel(body)
	modelID := kiroModelID(requestedModel)
	streamReq := gjson.GetBytes(body, "stream").Bool()
	profileArn := KiroProfileARN(account)

	doRequest := func(token string) (*http.Response, []byte, error) {
		payload, buildErr := buildKiroRequest(body, profileArn)
		if buildErr != nil {
			return nil, nil, buildErr
		}
		req, httpErr := buildKiroHTTPRequest(account, token, payload)
		if httpErr != nil {
			return nil, nil, httpErr
		}
		req = req.WithContext(ctx)

		proxyURL := ""
		if account.ProxyID != nil && account.Proxy != nil {
			proxyURL = account.Proxy.URL()
		}

		resp, doErr := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
		if doErr != nil {
			return nil, nil, doErr
		}
		if resp.StatusCode >= 400 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
			_ = resp.Body.Close()
			return nil, b, &kiroHTTPError{status: resp.StatusCode, body: b}
		}
		return resp, nil, nil
	}

	resp, errBody, err := doRequest(accessToken)
	if err != nil {
		if httpErr, ok := err.(*kiroHTTPError); ok {
			// 401: force refresh token and retry once.
			if httpErr.status == http.StatusUnauthorized {
				logger.LegacyPrintf("service.kiro_gateway", "%s 401 received, force refreshing token", prefix)
				newToken, refreshErr := s.tokenProvider.ForceRefreshAccessToken(ctx, account)
				if refreshErr != nil {
					logger.LegacyPrintf("service.kiro_gateway", "%s force refresh failed: %v", prefix, refreshErr)
				} else {
					accessToken = newToken
					resp, errBody, err = doRequest(accessToken)
				}
			}
		}
	}

	if err != nil {
		if httpErr, ok := err.(*kiroHTTPError); ok {
			logger.LegacyPrintf("service.kiro_gateway", "%s upstream error status=%d body=%s",
				prefix, httpErr.status, truncateString(string(httpErr.body), 200))

			// Context limit — return 400 directly, no failover.
			if isKiroContextLimit(httpErr.status, httpErr.body) {
				s.writeClaudeError(c, http.StatusBadRequest, "invalid_request_error",
					"Context length exceeds the model's limit")
				return &ForwardResult{Model: requestedModel}, nil
			}

			normalizedStatus, errType, errMsg := normalizeKiroUpstreamStatus(httpErr.status, httpErr.body)
			return nil, &UpstreamFailoverError{
				StatusCode:   normalizedStatus,
				ResponseBody: buildClaudeErrorJSON(errType, errMsg),
			}
		}
		// Network error.
		logger.LegacyPrintf("service.kiro_gateway", "%s upstream request failed: %v", prefix, err)
		return nil, &UpstreamFailoverError{
			StatusCode:   http.StatusBadGateway,
			ResponseBody: buildClaudeErrorJSON("api_error", "Kiro upstream request failed"),
		}
	}
	_ = errBody

	defer func() { _ = resp.Body.Close() }()

	// Handle successful response.
	var usage *ClaudeUsage
	var firstTokenMs *int
	var clientDisconnect bool

	if streamReq {
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")
		c.Status(http.StatusOK)

		streamResult := streamKiroToAnthropic(c, resp, requestedModel, startTime)
		usage = streamResult.usage
		firstTokenMs = streamResult.firstTokenMs
		clientDisconnect = streamResult.clientDisconnect
	} else {
		responseBody, responseUsage, err := collectKiroToAnthropic(resp, requestedModel)
		if err != nil {
			logger.LegacyPrintf("service.kiro_gateway", "%s collect response failed: %v", prefix, err)
			s.writeClaudeError(c, http.StatusBadGateway, "api_error", "Failed to collect Kiro response")
			return nil, fmt.Errorf("collect kiro response: %w", err)
		}
		usage = responseUsage
		c.Header("Content-Type", "application/json")
		c.Status(http.StatusOK)
		_, _ = c.Writer.Write(responseBody)
	}

	duration := time.Since(startTime)
	logger.LegacyPrintf("service.kiro_gateway", "%s status=success model=%s kiro_model=%s duration_ms=%d input=%d output=%d",
		prefix, requestedModel, modelID, duration.Milliseconds(), usage.InputTokens, usage.OutputTokens)

	return &ForwardResult{
		Model:            requestedModel,
		UpstreamModel:    modelID,
		Stream:           streamReq,
		Duration:         duration,
		FirstTokenMs:     firstTokenMs,
		ClientDisconnect: clientDisconnect,
		Usage: ClaudeUsage{
			InputTokens:  usage.InputTokens,
			OutputTokens: usage.OutputTokens,
		},
	}, nil
}

// TestConnection tests a Kiro account's connection with a minimal request.
func (s *KiroGatewayService) TestConnection(ctx context.Context, account *Account, modelName string) (*TestConnectionResult, error) {
	if modelName == "" {
		modelName = "claude-sonnet-4-5"
	}

	accessToken, err := s.tokenProvider.GetAccessToken(ctx, account)
	if err != nil {
		return nil, fmt.Errorf("获取 access_token 失败: %w", err)
	}

	testBody := fmt.Sprintf(`{"model":%q,"max_tokens":32,"messages":[{"role":"user","content":"hi"}]}`, modelName)

	kiroPayload, err := buildKiroRequest([]byte(testBody), KiroProfileARN(account))
	if err != nil {
		return nil, fmt.Errorf("构建请求失败: %w", err)
	}

	req, err := buildKiroHTTPRequest(account, accessToken, kiroPayload)
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}
	req = req.WithContext(ctx)

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if err != nil {
		return nil, fmt.Errorf("上游请求失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		return nil, fmt.Errorf("上游错误 status=%d: %s", resp.StatusCode, truncateString(string(respBody), 200))
	}

	responseBody, _, err := collectKiroToAnthropic(resp, modelName)
	if err != nil {
		return nil, fmt.Errorf("收集响应失败: %w", err)
	}

	text := gjson.GetBytes(responseBody, "content.0.text").String()
	if text == "" {
		text = "连接成功（无文本返回）"
	}

	return &TestConnectionResult{
		Text:        truncateString(text, 200),
		MappedModel: kiroModelID(modelName),
	}, nil
}

// WriteClaudeError writes an Anthropic-format error response.
func (s *KiroGatewayService) WriteClaudeError(c *gin.Context, statusCode int, errType, message string) {
	s.writeClaudeError(c, statusCode, errType, message)
}

func (s *KiroGatewayService) writeClaudeError(c *gin.Context, statusCode int, errType, message string) {
	c.Header("Content-Type", "application/json")
	c.Status(statusCode)
	_, _ = c.Writer.Write(buildClaudeErrorJSON(errType, message))
}

// KiroSupportedModels returns the list of user-facing model names supported by Kiro.
func KiroSupportedModels() []map[string]string {
	models := make([]map[string]string, 0, len(kiroModelMapping))
	for id := range kiroModelMapping {
		models = append(models, map[string]string{
			"id":           id,
			"display_name": id,
			"type":         "model",
		})
	}
	return models
}

// IsKiroAccount reports whether an account should be handled by KiroGatewayService.
func IsKiroAccount(account *Account) bool {
	return account != nil && account.Platform == PlatformAnthropic && account.Type == AccountTypeKiro
}

func kiroExtractModel(body []byte) string {
	m := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	if m == "" {
		return "claude-sonnet-4-5"
	}
	return m
}

// buildClaudeErrorJSON builds an Anthropic-format error JSON body.
func buildClaudeErrorJSON(errType, message string) []byte {
	body := map[string]interface{}{
		"type": "error",
		"error": map[string]interface{}{
			"type":    errType,
			"message": message,
		},
	}
	out, _ := json.Marshal(body)
	return out
}

// normalizeKiroUpstreamStatus maps Kiro error status codes / error types to
// normalized status + Anthropic error type + message.
func normalizeKiroUpstreamStatus(status int, body []byte) (int, string, string) {
	// Parse error type from body.
	errorType := gjson.GetBytes(body, "__type").String()
	if errorType == "" {
		errorType = gjson.GetBytes(body, "type").String()
	}
	errorMsg := gjson.GetBytes(body, "message").String()
	if errorMsg == "" {
		errorMsg = gjson.GetBytes(body, "errorMessage").String()
	}

	switch {
	case strings.Contains(errorType, "ThrottlingException"),
		strings.Contains(errorMsg, "INSUFFICIENT_MODEL_CAPACITY"),
		strings.Contains(errorMsg, "high traffic"):
		return http.StatusTooManyRequests, "rate_limit_error", "Kiro rate limit exceeded: " + truncateString(errorMsg, 150)
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return status, "authentication_error", "Kiro authentication failed"
	case status == http.StatusTooManyRequests:
		return status, "rate_limit_error", "Kiro rate limit exceeded"
	case status >= 500:
		return http.StatusBadGateway, "api_error", "Kiro upstream error"
	default:
		msg := truncateString(string(body), 200)
		return status, "api_error", msg
	}
}

// isKiroContextLimit returns true when the response indicates the input exceeds the context limit.
func isKiroContextLimit(status int, body []byte) bool {
	if status != http.StatusBadRequest {
		return false
	}
	bodyLower := strings.ToLower(string(body))
	return strings.Contains(bodyLower, "content_length_exceeds_threshold") ||
		strings.Contains(bodyLower, "context length") ||
		strings.Contains(bodyLower, "token limit") ||
		strings.Contains(bodyLower, "context window")
}

// kiroHTTPError is an internal sentinel for non-2xx Kiro responses.
type kiroHTTPError struct {
	status int
	body   []byte
}

func (e *kiroHTTPError) Error() string {
	return fmt.Sprintf("kiro upstream HTTP %d: %s", e.status, truncateString(string(e.body), 100))
}
