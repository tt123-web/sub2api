package middleware

import (
	"crypto/subtle"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
)

const gameRunReportTokenHeader = "X-Game-Run-Report-Token"

func GameRunReportAuth(cfg *config.Config) gin.HandlerFunc {
	expected := ""
	if cfg != nil {
		expected = strings.TrimSpace(cfg.GameRunReport.ServiceToken)
	}
	return func(c *gin.Context) {
		if expected == "" {
			AbortWithError(
				c,
				503,
				"GAME_RUN_REPORT_SERVICE_DISABLED",
				"Game run report service is not configured",
			)
			return
		}
		provided := strings.TrimSpace(c.GetHeader(gameRunReportTokenHeader))
		if subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			AbortWithError(
				c,
				401,
				"GAME_RUN_REPORT_SERVICE_UNAUTHORIZED",
				"Invalid game run report token",
			)
			return
		}
		c.Next()
	}
}
