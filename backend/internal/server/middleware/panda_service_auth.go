package middleware

import (
	"crypto/subtle"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
)

const pandaServiceTokenHeader = "X-Panda-Service-Token"

func PandaServiceAuth(cfg *config.Config) gin.HandlerFunc {
	expected := ""
	if cfg != nil {
		expected = strings.TrimSpace(cfg.PandaLicense.ServiceToken)
	}
	return func(c *gin.Context) {
		if expected == "" {
			AbortWithError(c, 503, "PANDA_LICENSE_SERVICE_DISABLED", "Panda license service is not configured")
			return
		}
		provided := strings.TrimSpace(c.GetHeader(pandaServiceTokenHeader))
		if subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			AbortWithError(c, 401, "PANDA_LICENSE_SERVICE_UNAUTHORIZED", "Invalid Panda service token")
			return
		}
		c.Next()
	}
}
