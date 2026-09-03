package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func RegisterAppCallLogRoutes(r *gin.Engine, h *handler.Handlers, auth gin.HandlerFunc) {
	app := r.Group("")
	app.Use(auth)
	{
		app.GET("/inject", h.AppCallLog.Inject)
		app.GET("/inject_off", h.AppCallLog.InjectOff)
		app.GET("/peek", h.AppCallLog.Peek)
	}
}

func MqpkAppAuth(cfg *config.Config) gin.HandlerFunc {
	return middleware.MqpkAppAuth(cfg)
}
