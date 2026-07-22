package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

// RegisterBlackjackDesktopRoutes contains the public, device-bound desktop
// flow. It does not expose the internal service token used by relay services.
func RegisterBlackjackDesktopRoutes(v1 *gin.RouterGroup, h *handler.BlackjackDesktopHandler) {
	desktop := v1.Group("/desktop/blackjack")
	{
		desktop.POST("/register", h.Register)
		desktop.POST("/activate", h.Activate)
		desktop.POST("/report", h.Report)
	}
}
