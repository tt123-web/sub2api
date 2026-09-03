package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

func RegisterStatsRoutes(admin *gin.RouterGroup, h *handler.Handlers) {
	admin.GET("/main-accounts", h.Admin.Stats.MainAccounts)
	stats := admin.Group("/stats")
	{
		stats.GET("/call_count", h.Admin.Stats.CallCount)
		stats.GET("/call_logs", h.Admin.Stats.CallLogs)
		stats.GET("/user_profit", h.Admin.Stats.UserProfit)
		stats.GET("/room_summary", h.Admin.Stats.RoomSummary)
	}
}
