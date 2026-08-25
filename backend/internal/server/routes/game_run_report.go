package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

func RegisterGameRunReportInternalRoutes(
	v1 *gin.RouterGroup,
	h *handler.GameRunReportHandler,
	auth gin.HandlerFunc,
) {
	reports := v1.Group("/internal/game-run-reports")
	reports.Use(auth)
	reports.POST("", h.Report)
}

func registerGameRunReportRoutes(
	admin *gin.RouterGroup,
	h *handler.Handlers,
) {
	admin.GET("/game-run-reports", h.Admin.GameRunReport.List)
}
