package middleware

import (
	"crypto/subtle"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
)

const mqpkAppTokenHeader = "X-App-Token"

// MqpkAppAuth optionally protects legacy mqpk app endpoints. When no token is
// configured, the current app's unauthenticated request format keeps working.
func MqpkAppAuth(cfg *config.Config) gin.HandlerFunc {
	expected := ""
	if cfg != nil {
		expected = strings.TrimSpace(cfg.Mqpk.AppAccessToken)
	}
	return func(c *gin.Context) {
		if expected == "" {
			c.Next()
			return
		}
		provided := strings.TrimSpace(c.GetHeader(mqpkAppTokenHeader))
		if provided == "" {
			provided = strings.TrimSpace(c.Query("token"))
		}
		if subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			AbortWithError(c, 401, "MQPK_APP_UNAUTHORIZED", "Invalid app token")
			return
		}
		c.Next()
	}
}
