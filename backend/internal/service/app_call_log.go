package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

const (
	AppCallActionInject    = "inject"
	AppCallActionInjectOff = "inject_off"
	AppCallActionPeek      = "peek"
)

const AppStatsDateFormat = "2006-01-02"

var appStatsIDPattern = regexp.MustCompile(`^[0-9]{1,64}$`)

var (
	ErrAppCallInvalidAction = errors.New("invalid app call action")
	ErrAppCallInvalidDate   = errors.New("date must be YYYY-MM-DD")
	ErrAppCallInvalidUserID = errors.New("user_id must contain 1-64 digits")
	ErrAppCallInvalidRoom   = errors.New("room must contain 1-64 digits")
)

type AppCallLog struct {
	ID        int64     `json:"id"`
	UserID    string    `json:"user_id"`
	Room      string    `json:"room"`
	Action    string    `json:"action"`
	CreatedAt time.Time `json:"created_at"`
}

type AppCallCountSummary struct {
	UserID     string           `json:"user_id"`
	Date       string           `json:"date"`
	TotalCalls int64            `json:"total_calls"`
	ByAction   map[string]int64 `json:"by_action"`
}

type AppCallLogFilter struct {
	UserID string
	Room   string
	Action string
	Date   *time.Time
}

type AppCallLogRepository interface {
	Create(ctx context.Context, item *AppCallLog) error
	CountByUserAndDate(ctx context.Context, userID string, date time.Time) (AppCallCountSummary, error)
	List(
		ctx context.Context,
		params pagination.PaginationParams,
		filter AppCallLogFilter,
	) ([]AppCallLog, *pagination.PaginationResult, error)
}

type MqpkStatsClient interface {
	Forward(ctx context.Context, action string, query url.Values) (int, []byte, error)
	UserProfit(ctx context.Context, userID, date string) (int, []byte, error)
	RoomSummary(ctx context.Context, room, date string) (int, []byte, error)
}

type MqpkHTTPClient struct {
	base       string
	httpClient *http.Client
}

func NewMqpkHTTPClient(baseURL string, timeoutSeconds int) *MqpkHTTPClient {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:8080"
	}
	if timeoutSeconds <= 0 {
		timeoutSeconds = 10
	}
	return &MqpkHTTPClient{
		base:       baseURL,
		httpClient: &http.Client{Timeout: time.Duration(timeoutSeconds) * time.Second},
	}
}

func (c *MqpkHTTPClient) get(ctx context.Context, path string, query url.Values) (int, []byte, error) {
	base, err := url.Parse(c.base)
	if err != nil {
		return 0, nil, fmt.Errorf("invalid mqpk base URL: %w", err)
	}
	target := *base
	target.Path = strings.TrimRight(target.Path, "/") + path
	if query != nil {
		target.RawQuery = query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return 0, nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

func (c *MqpkHTTPClient) Forward(ctx context.Context, action string, query url.Values) (int, []byte, error) {
	switch action {
	case AppCallActionInject, AppCallActionInjectOff, AppCallActionPeek:
	default:
		return 0, nil, ErrAppCallInvalidAction
	}
	return c.get(ctx, "/"+action, query)
}

func (c *MqpkHTTPClient) UserProfit(ctx context.Context, userID, date string) (int, []byte, error) {
	query := url.Values{}
	query.Set("user_id", userID)
	query.Set("date", date)
	return c.get(ctx, "/api/stats/user_profit", query)
}

func (c *MqpkHTTPClient) RoomSummary(ctx context.Context, room, date string) (int, []byte, error) {
	query := url.Values{}
	query.Set("room", room)
	query.Set("date", date)
	return c.get(ctx, "/api/stats/room_summary", query)
}

type AppCallLogService struct {
	repo     AppCallLogRepository
	mqpk     MqpkStatsClient
	location *time.Location
}

func NewAppCallLogService(repo AppCallLogRepository, mqpk MqpkStatsClient, timezone string) *AppCallLogService {
	location := time.Local
	if timezone != "" {
		if parsed, err := time.LoadLocation(timezone); err == nil {
			location = parsed
		}
	}
	return &AppCallLogService{repo: repo, mqpk: mqpk, location: location}
}

func ParseAppCallDate(value string, location *time.Location) (time.Time, string, error) {
	if location == nil {
		location = time.Local
	}
	parsed, err := time.ParseInLocation(AppStatsDateFormat, strings.TrimSpace(value), location)
	if err != nil {
		return time.Time{}, "", ErrAppCallInvalidDate
	}
	return parsed, parsed.Format(AppStatsDateFormat), nil
}

func (s *AppCallLogService) ParseDate(value string) (time.Time, string, error) {
	return ParseAppCallDate(value, s.location)
}

func ValidateAppCallUserID(value string) (string, error) {
	value = strings.TrimSpace(value)
	if !appStatsIDPattern.MatchString(value) {
		return "", ErrAppCallInvalidUserID
	}
	return value, nil
}

func ValidateAppCallRoom(value string) (string, error) {
	value = strings.TrimSpace(value)
	if !appStatsIDPattern.MatchString(value) {
		return "", ErrAppCallInvalidRoom
	}
	return value, nil
}

func (s *AppCallLogService) RecordAndForward(
	ctx context.Context,
	action, userID, room string,
	query url.Values,
) (int, []byte, error) {
	switch action {
	case AppCallActionInject, AppCallActionInjectOff, AppCallActionPeek:
	default:
		return 0, nil, ErrAppCallInvalidAction
	}

	item := &AppCallLog{UserID: userID, Room: room, Action: action, CreatedAt: time.Now().In(s.location)}
	if err := s.repo.Create(ctx, item); err != nil {
		return 0, nil, fmt.Errorf("record app call: %w", err)
	}

	if s.mqpk == nil {
		return 0, nil, errors.New("mqpk client is not configured")
	}
	return s.mqpk.Forward(ctx, action, query)
}

func (s *AppCallLogService) CallCount(ctx context.Context, userID string, date time.Time) (AppCallCountSummary, error) {
	return s.repo.CountByUserAndDate(ctx, userID, date)
}

func (s *AppCallLogService) UserProfit(ctx context.Context, userID, date string) (json.RawMessage, error) {
	if _, err := ValidateAppCallUserID(userID); err != nil {
		return nil, err
	}
	if _, _, err := ParseAppCallDate(date, s.location); err != nil {
		return nil, err
	}
	status, body, err := s.mqpk.UserProfit(ctx, userID, date)
	return decodeMqpkJSON(status, body, err)
}

func (s *AppCallLogService) RoomSummary(ctx context.Context, room, date string) (json.RawMessage, error) {
	if _, err := ValidateAppCallRoom(room); err != nil {
		return nil, err
	}
	if _, _, err := ParseAppCallDate(date, s.location); err != nil {
		return nil, err
	}
	status, body, err := s.mqpk.RoomSummary(ctx, room, date)
	return decodeMqpkJSON(status, body, err)
}

func decodeMqpkJSON(status int, body []byte, requestErr error) (json.RawMessage, error) {
	if requestErr != nil {
		return nil, requestErr
	}
	if status < 200 || status >= 300 {
		return nil, &MqpkHTTPError{Status: status, Body: strings.TrimSpace(string(body))}
	}
	if !json.Valid(body) {
		return nil, errors.New("mqpk returned invalid JSON")
	}
	return json.RawMessage(body), nil
}

type MqpkHTTPError struct {
	Status int
	Body   string
}

func (e *MqpkHTTPError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("mqpk returned status %d: %s", e.Status, e.Body)
	}
	return fmt.Sprintf("mqpk returned status %d", e.Status)
}

func (s *AppCallLogService) List(
	ctx context.Context,
	params pagination.PaginationParams,
	filter AppCallLogFilter,
) ([]AppCallLog, *pagination.PaginationResult, error) {
	if filter.Action != "" {
		switch filter.Action {
		case AppCallActionInject, AppCallActionInjectOff, AppCallActionPeek:
		default:
			return nil, nil, ErrAppCallInvalidAction
		}
	}
	return s.repo.List(ctx, params, filter)
}
