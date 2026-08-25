package admin

import (
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type GameRunReportHandler struct {
	service *service.GameRunReportService
}

func NewGameRunReportHandler(
	service *service.GameRunReportService,
) *GameRunReportHandler {
	return &GameRunReportHandler{service: service}
}

func (h *GameRunReportHandler) List(c *gin.Context) {
	from, ok := parseGameRunReportTime(c, "from")
	if !ok {
		return
	}
	to, ok := parseGameRunReportTime(c, "to")
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, result, err := h.service.List(
		c.Request.Context(),
		pagination.PaginationParams{
			Page:     page,
			PageSize: pageSize,
		},
		service.GameRunReportFilter{
			GameName: strings.TrimSpace(c.Query("game_name")),
			StopType: strings.TrimSpace(c.Query("stop_type")),
			From:     from,
			To:       to,
		},
	)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, items, result.Total, result.Page, result.PageSize)
}

func parseGameRunReportTime(
	c *gin.Context,
	name string,
) (*time.Time, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return nil, true
	}
	value, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		response.BadRequest(c, name+" must be RFC3339")
		return nil, false
	}
	return &value, true
}
