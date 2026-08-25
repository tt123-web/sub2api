package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type pandaRelayLogBatchRequest struct {
	Events []service.PandaRelayLogInput `json:"events" binding:"required"`
}

func (h *PandaLicenseHandler) ReportLogs(c *gin.Context) {
	var req pandaRelayLogBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "日志数据无效")
		return
	}
	result, err := h.service.IngestLogs(c.Request.Context(), req.Events)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, result)
}
