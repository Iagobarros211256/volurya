package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

const metricsTestToken = "volurya-test-token-0123456789abcdef0123456789abcdef"

func testMetricsRequest(
	secret, authorization, forwardedFor string,
) int {
	gin.SetMode(gin.TestMode)

	router := gin.New()

	router.GET(
		"/metrics",
		MetricsAccessGuard(secret),
		func(c *gin.Context) {
			c.String(http.StatusOK, "test_metric 1")
		},
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/metrics",
		nil,
	)

	req.RemoteAddr = "172.20.0.15:43000"

	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}

	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	return recorder.Code
}

func TestMetricsAccessGuard_DisabledWithoutToken(t *testing.T) {
	got := testMetricsRequest("", "", "")

	if got != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", got)
	}
}

func TestMetricsAccessGuard_DisabledWithShortToken(t *testing.T) {
	got := testMetricsRequest("short", "", "")

	if got != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", got)
	}
}

func TestMetricsAccessGuard_RejectsMissingToken(t *testing.T) {
	got := testMetricsRequest(metricsTestToken, "", "")

	if got != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", got)
	}
}

func TestMetricsAccessGuard_RejectsInvalidToken(t *testing.T) {
	got := testMetricsRequest(
		metricsTestToken,
		"Bearer invalid-token",
		"",
	)

	if got != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", got)
	}
}

func TestMetricsAccessGuard_RejectsSpoofedIP(t *testing.T) {
	got := testMetricsRequest(
		metricsTestToken,
		"",
		"127.0.0.1",
	)

	if got != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", got)
	}
}

func TestMetricsAccessGuard_AllowsValidToken(t *testing.T) {
	got := testMetricsRequest(
		metricsTestToken,
		"Bearer "+metricsTestToken,
		"",
	)

	if got != http.StatusOK {
		t.Fatalf("expected 200, got %d", got)
	}
}
