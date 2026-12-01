package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// MetricsAccessGuard exige um token exclusivo para coleta de metricas.
// Sem segredo forte configurado, o endpoint permanece desabilitado.
func MetricsAccessGuard(secret string) gin.HandlerFunc {
	enabled := len(secret) >= 32

	return func(c *gin.Context) {
		if !enabled {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}

		authorization := c.GetHeader("Authorization")

		if !strings.HasPrefix(authorization, "Bearer ") {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}

		provided := strings.TrimPrefix(authorization, "Bearer ")

		if subtle.ConstantTimeCompare(
			[]byte(provided),
			[]byte(secret),
		) != 1 {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}

		c.Next()
	}
}
