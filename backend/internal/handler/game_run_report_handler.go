package handler

import (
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

func (h *GameRunReportHandler) Report(c *gin.Context) {
	var input service.GameRunReportInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid game run report")
		return
	}
	accepted, err := h.service.Record(c.Request.Context(), input)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, gin.H{"accepted": accepted})
}
