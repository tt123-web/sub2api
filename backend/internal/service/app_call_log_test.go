package service

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"testing"
	"time"
)

type fakeAppCallLogRepository struct {
	items     []AppCallLog
	createErr error
	count     AppCallCountSummary
	countErr  error
	listItems []AppCallLog
	listPage  *pagination.PaginationResult
}

func (r *fakeAppCallLogRepository) Create(_ context.Context, item *AppCallLog) error {
	if r.createErr != nil {
		return r.createErr
	}
	item.ID = int64(len(r.items) + 1)
	r.items = append(r.items, *item)
	return nil
}

func (r *fakeAppCallLogRepository) CountByUserAndDate(_ context.Context, userID string, date time.Time) (AppCallCountSummary, error) {
	if r.countErr != nil {
		return AppCallCountSummary{}, r.countErr
	}
	result := r.count
	result.UserID = userID
	result.Date = date.Format(AppStatsDateFormat)
	return result, nil
}

func (r *fakeAppCallLogRepository) List(
	_ context.Context,
	_ pagination.PaginationParams,
	_ AppCallLogFilter,
) ([]AppCallLog, *pagination.PaginationResult, error) {
	return r.listItems, r.listPage, nil
}

type fakeMqpkClient struct {
	forwardStatus int
	forwardBody   []byte
	forwardErr    error
	forwardPath   string
	forwardQuery  url.Values

	profitStatus int
	profitBody   []byte
	profitErr    error

	roomStatus int
	roomBody   []byte
	roomErr    error
}

func (c *fakeMqpkClient) Forward(_ context.Context, action string, query url.Values) (int, []byte, error) {
	if c.forwardErr != nil {
		return 0, nil, c.forwardErr
	}
	c.forwardPath = "/" + action
	c.forwardQuery = query
	return c.forwardStatus, c.forwardBody, nil
}

func (c *fakeMqpkClient) UserProfit(_ context.Context, userID, date string) (int, []byte, error) {
	if c.profitErr != nil {
		return 0, nil, c.profitErr
	}
	c.profitBody = []byte(`{"user_id":"` + userID + `","date":"` + date + `"}`)
	return c.profitStatus, c.profitBody, nil
}

func (c *fakeMqpkClient) RoomSummary(_ context.Context, room, date string) (int, []byte, error) {
	if c.roomErr != nil {
		return 0, nil, c.roomErr
	}
	c.roomBody = []byte(`{"room":"` + room + `","date":"` + date + `"}`)
	return c.roomStatus, c.roomBody, nil
}

func TestValidateAppCallIdentifiers(t *testing.T) {
	if value, err := ValidateAppCallUserID(" 123562 "); err != nil || value != "123562" {
		t.Fatalf("ValidateAppCallUserID() = %q, %v", value, err)
	}
	if _, err := ValidateAppCallUserID("12a"); !errors.Is(err, ErrAppCallInvalidUserID) {
		t.Fatalf("ValidateAppCallUserID() error = %v", err)
	}
	if _, err := ValidateAppCallRoom(strings.Repeat("9", 65)); !errors.Is(err, ErrAppCallInvalidRoom) {
		t.Fatalf("ValidateAppCallRoom() error = %v", err)
	}
}

func TestParseAppCallDate(t *testing.T) {
	location := time.FixedZone("CST", 8*3600)
	parsed, formatted, err := ParseAppCallDate("2026-09-01", location)
	if err != nil {
		t.Fatalf("ParseAppCallDate() error = %v", err)
	}
	if formatted != "2026-09-01" || parsed.Location() != location {
		t.Fatalf("unexpected parsed date: %v, %q", parsed, formatted)
	}
	if _, _, err := ParseAppCallDate("2026/09/01", location); !errors.Is(err, ErrAppCallInvalidDate) {
		t.Fatalf("ParseAppCallDate() error = %v", err)
	}
}

func TestRecordAndForwardSuccess(t *testing.T) {
	repo := &fakeAppCallLogRepository{}
	client := &fakeMqpkClient{forwardStatus: 200, forwardBody: []byte(`{"ok":true}`)}
	svc := NewAppCallLogService(repo, client, "Asia/Shanghai")

	query := url.Values{"user": []string{"123562"}, "room": []string{"889900"}}
	status, body, err := svc.RecordAndForward(context.Background(), AppCallActionInject, "123562", "889900", query)
	if err != nil {
		t.Fatalf("RecordAndForward() error = %v", err)
	}
	if status != 200 || string(body) != `{"ok":true}` {
		t.Fatalf("RecordAndForward() = %d, %q", status, body)
	}
	if client.forwardPath != "/inject" || client.forwardQuery.Encode() != query.Encode() {
		t.Fatalf("unexpected forward request: %s, %v", client.forwardPath, client.forwardQuery)
	}
	if len(repo.items) != 1 || repo.items[0].UserID != "123562" || repo.items[0].Room != "889900" {
		t.Fatalf("unexpected recorded item: %+v", repo.items)
	}
}

func TestRecordAndForwardDoesNotCallMqpkWhenCreateFails(t *testing.T) {
	repo := &fakeAppCallLogRepository{createErr: errors.New("db unavailable")}
	client := &fakeMqpkClient{}
	svc := NewAppCallLogService(repo, client, "")

	_, _, err := svc.RecordAndForward(context.Background(), AppCallActionPeek, "", "889900", url.Values{"room": []string{"889900"}})
	if err == nil || !strings.Contains(err.Error(), "record app call") {
		t.Fatalf("RecordAndForward() error = %v", err)
	}
	if client.forwardPath != "" {
		t.Fatalf("mqpk should not be called, got %s", client.forwardPath)
	}
}

func TestUserProfitValidationAndProxy(t *testing.T) {
	client := &fakeMqpkClient{profitStatus: 200}
	svc := NewAppCallLogService(&fakeAppCallLogRepository{}, client, "Asia/Shanghai")

	if _, err := svc.UserProfit(context.Background(), "bad-id", "2026-09-01"); !errors.Is(err, ErrAppCallInvalidUserID) {
		t.Fatalf("UserProfit() error = %v", err)
	}
	if _, err := svc.UserProfit(context.Background(), "123562", "bad-date"); !errors.Is(err, ErrAppCallInvalidDate) {
		t.Fatalf("UserProfit() error = %v", err)
	}

	data, err := svc.UserProfit(context.Background(), "123562", "2026-09-01")
	if err != nil {
		t.Fatalf("UserProfit() error = %v", err)
	}
	if !strings.Contains(string(data), `"user_id":"123562"`) {
		t.Fatalf("unexpected profit body: %s", data)
	}
}

func TestRoomSummaryValidationError(t *testing.T) {
	svc := NewAppCallLogService(&fakeAppCallLogRepository{}, &fakeMqpkClient{}, "")
	_, err := svc.RoomSummary(context.Background(), "room-1", "2026-09-01")
	if !errors.Is(err, ErrAppCallInvalidRoom) {
		t.Fatalf("RoomSummary() error = %v", err)
	}
}

func TestDecodeMqpkJSON(t *testing.T) {
	data, err := decodeMqpkJSON(200, []byte(`{"ok":true}`), nil)
	if err != nil || string(data) != `{"ok":true}` {
		t.Fatalf("decodeMqpkJSON() = %s, %v", data, err)
	}
	if _, err := decodeMqpkJSON(404, []byte("missing"), nil); err == nil {
		t.Fatal("decodeMqpkJSON() expected HTTP error")
	} else {
		var httpErr *MqpkHTTPError
		if !errors.As(err, &httpErr) || httpErr.Status != 404 || httpErr.Body != "missing" {
			t.Fatalf("unexpected error: %#v", err)
		}
	}
	if _, err := decodeMqpkJSON(200, []byte("not-json"), nil); err == nil {
		t.Fatal("decodeMqpkJSON() expected invalid JSON error")
	}
}
