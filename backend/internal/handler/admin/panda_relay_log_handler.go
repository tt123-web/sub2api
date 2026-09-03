package admin

import (
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *PandaLicenseHandler) Logs(c *gin.Context) {
	from, err := parsePandaLogTime(c.Query("from"))
	if err != nil {
		response.BadRequest(c, "开始时间无效")
		return
	}
	to, err := parsePandaLogTime(c.Query("to"))
	if err != nil {
		response.BadRequest(c, "结束时间无效")
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, result, err := h.service.ListLogs(c.Request.Context(), pagination.PaginationParams{
		Page:      page,
		PageSize:  pageSize,
		SortBy:    c.DefaultQuery("sort_by", "reported_at"),
		SortOrder: c.DefaultQuery("sort_order", "desc"),
	}, service.PandaRelayLogFilter{
		Search:   strings.TrimSpace(c.Query("search")),
		Level:    strings.TrimSpace(c.Query("level")),
		TenantID: strings.TrimSpace(c.Query("tenant_id")),
		Event:    strings.TrimSpace(c.Query("event")),
		From:     from,
		To:       to,
	})
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, items, result.Total, result.Page, result.PageSize)
}

func (h *PandaLicenseHandler) ClearLogs(c *gin.Context) {
	deleted, err := h.service.ClearLogs(c.Request.Context())
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"deleted": deleted})
}

func parsePandaLogTime(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
