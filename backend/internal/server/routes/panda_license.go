package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

func RegisterPandaLicenseInternalRoutes(v1 *gin.RouterGroup, h *handler.PandaLicenseHandler, auth gin.HandlerFunc) {
	licenses := v1.Group("/internal/panda-licenses")
	licenses.Use(auth)
	{
		licenses.POST("/apply", h.Apply)
		licenses.POST("/activate", h.Activate)
		licenses.POST("/status", h.Status)
		licenses.POST("/consume", h.Consume)
		licenses.GET("/list", h.List)
		licenses.POST("/import", h.Import)
		licenses.POST("/logs", h.ReportLogs)
	}
}
