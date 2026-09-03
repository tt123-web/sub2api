package admin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type StatsHandler struct {
	service *service.AppCallLogService
}

type pandaMasterAccount struct {
	TenantID   string          `json:"tenant_id"`
	Platform   string          `json:"platform"`
	Name       string          `json:"name"`
	CUID       string          `json:"cuid"`
	Token      string          `json:"token"`
	Configured bool            `json:"configured"`
	Expired    bool            `json:"expired"`
	Amount     json.RawMessage `json:"amount"`
	Balance    json.RawMessage `json:"balance,omitempty"`
	LastUpdate int64           `json:"last_update"`
}

func NewStatsHandler(service *service.AppCallLogService) *StatsHandler {
	return &StatsHandler{service: service}
}

// MainAccounts proxies the Panda Relay runtime state. The Relay is kept on the
// host network and only the backend knows the internal service token.
func (h *StatsHandler) MainAccounts(c *gin.Context) {
	endpoint := strings.TrimSpace(os.Getenv("PANDA_RELAY_ADMIN_URL"))
	if endpoint == "" {
		endpoint = "http://host.docker.internal:18888/admin/master-accounts"
	}
	token := strings.TrimSpace(os.Getenv("PANDA_RELAY_ADMIN_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("PANDA_LICENSE_SERVICE_TOKEN"))
	}
	if token == "" {
		response.Error(c, http.StatusServiceUnavailable, "Panda Relay service token is not configured")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		response.Error(c, http.StatusBadGateway, "Panda Relay URL is invalid")
		return
	}
	req.Header.Set("X-Panda-Service-Token", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		response.Error(c, http.StatusBadGateway, "Panda Relay is unavailable")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		response.Error(c, http.StatusBadGateway, "Panda Relay returned an error")
		return
	}
	var payload struct {
		Items []pandaMasterAccount `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		response.Error(c, http.StatusBadGateway, "Invalid Panda Relay response")
		return
	}
	response.Success(c, gin.H{"items": payload.Items})
}

func (h *StatsHandler) CallCount(c *gin.Context) {
	userID := c.Query("user_id")
	if userID != "" {
		var err error
		userID, err = service.ValidateAppCallUserID(userID)
		if err != nil {
			response.BadRequest(c, "user_id must contain 1-64 digits")
			return
		}
	}
	date, _, err := h.service.ParseDate(c.Query("date"))
	if err != nil {
		response.BadRequest(c, "date must be YYYY-MM-DD")
		return
	}
	summary, err := h.service.CallCount(c.Request.Context(), userID, date)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, summary)
}

func (h *StatsHandler) UserProfit(c *gin.Context) {
	data, err := h.service.UserProfit(
		c.Request.Context(),
		c.Query("user_id"),
		c.Query("date"),
	)
	if err != nil {
		h.respondMqpkError(c, err)
		return
	}
	response.Success(c, data)
}

func (h *StatsHandler) RoomSummary(c *gin.Context) {
	data, err := h.service.RoomSummary(
		c.Request.Context(),
		c.Query("room"),
		c.Query("date"),
	)
	if err != nil {
		h.respondMqpkError(c, err)
		return
	}
	response.Success(c, data)
}

func (h *StatsHandler) CallLogs(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	filter := service.AppCallLogFilter{
		UserID: c.Query("user_id"),
		Room:   c.Query("room"),
		Action: c.Query("action"),
	}
	if value := c.Query("date"); value != "" {
		date, _, err := h.service.ParseDate(value)
		if err != nil {
			response.BadRequest(c, "date must be YYYY-MM-DD")
			return
		}
		filter.Date = &date
	}

	items, result, err := h.service.List(
		c.Request.Context(),
		pagination.PaginationParams{Page: page, PageSize: pageSize},
		filter,
	)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, items, result.Total, result.Page, result.PageSize)
}

func (h *StatsHandler) respondMqpkError(c *gin.Context, err error) {
	var httpErr *service.MqpkHTTPError
	if errors.As(err, &httpErr) {
		message := httpErr.Body
		if message == "" {
			message = "mqpk request failed"
		}
		response.Error(c, httpErr.Status, message)
		return
	}
	response.ErrorFrom(c, err)
}
