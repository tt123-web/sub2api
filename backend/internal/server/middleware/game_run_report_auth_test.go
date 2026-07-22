package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGameRunReportAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name       string
		configured string
		provided   string
		wantStatus int
	}{
		{name: "disabled", wantStatus: http.StatusServiceUnavailable},
		{name: "wrong token", configured: "secret", provided: "wrong", wantStatus: http.StatusUnauthorized},
		{name: "valid token", configured: "secret", provided: "secret", wantStatus: http.StatusNoContent},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.GameRunReport.ServiceToken = test.configured
			router := gin.New()
			router.Use(GameRunReportAuth(cfg))
			router.GET("/", func(c *gin.Context) {
				c.Status(http.StatusNoContent)
			})

			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.Header.Set(gameRunReportTokenHeader, test.provided)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			require.Equal(t, test.wantStatus, recorder.Code)
		})
	}
}
