package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestConfigureTrustedProxyClientIP(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name       string
		trustedIP  string
		production bool
		remoteAddr string
		forwarded  string
		realIP     string
		want       string
	}{
		{
			name:      "Caddy confiavel utiliza X-Forwarded-For",
			trustedIP: "172.19.0.3", production: true,
			remoteAddr: "172.19.0.3:54321", forwarded: "198.51.100.8",
			realIP: "203.0.113.77", want: "198.51.100.8",
		},
		{
			name:      "X-Real-IP ignorado mesmo vindo do Caddy",
			trustedIP: "172.19.0.3", production: true,
			remoteAddr: "172.19.0.3:54321", realIP: "203.0.113.77",
			want: "172.19.0.3",
		},
		{
			name:      "cliente direto nao pode falsificar X-Forwarded-For",
			trustedIP: "172.19.0.3", production: true,
			remoteAddr: "198.51.100.20:43210", forwarded: "203.0.113.11",
			realIP: "203.0.113.12", want: "198.51.100.20",
		},
		{
			name:       "proxy nao configurado fora da producao falha fechado",
			remoteAddr: "198.51.100.20:43210", forwarded: "203.0.113.11",
			realIP: "203.0.113.12", want: "198.51.100.20",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			if err := ConfigureTrustedProxy(router, tc.trustedIP, tc.production); err != nil {
				t.Fatal(err)
			}
			router.GET("/ip", func(c *gin.Context) {
				c.String(http.StatusOK, c.ClientIP())
			})

			req := httptest.NewRequest(http.MethodGet, "/ip", nil)
			req.RemoteAddr = tc.remoteAddr
			if tc.forwarded != "" {
				req.Header.Set("X-Forwarded-For", tc.forwarded)
			}
			if tc.realIP != "" {
				req.Header.Set("X-Real-IP", tc.realIP)
			}

			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusOK || w.Body.String() != tc.want {
				t.Fatalf("status=%d, IP=%q; esperado %q", w.Code, w.Body.String(), tc.want)
			}
		})
	}
}

func TestConfigureTrustedProxyRejeitaConfiguracaoInsegura(t *testing.T) {
	for _, value := range []string{"", "172.19.0.0/16", "0.0.0.0/0", "172.19.0.3,172.19.0.4", "invalido", "0.0.0.0", "::"} {
		t.Run(fmt.Sprintf("valor=%q", value), func(t *testing.T) {
			if err := ConfigureTrustedProxy(gin.New(), value, true); err == nil {
				t.Fatalf("configuracao insegura %q foi aceita", value)
			}
		})
	}
}

func TestRateLimiterNaoPodeSerContornadoPorCabecalhosFalsos(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name       string
		remoteAddr string
		forwarded  string
	}{
		{name: "conexao direta", remoteAddr: "198.51.100.8:50000"},
		{name: "via Caddy", remoteAddr: "172.19.0.3:50000", forwarded: "198.51.100.8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			if err := ConfigureTrustedProxy(router, "172.19.0.3", true); err != nil {
				t.Fatal(err)
			}
			router.Use(NewRateLimiter(2, time.Minute).Middleware())
			router.GET("/limit", func(c *gin.Context) { c.Status(http.StatusOK) })

			for i, want := range []int{200, 200, 429} {
				req := httptest.NewRequest(http.MethodGet, "/limit", nil)
				req.RemoteAddr = tc.remoteAddr
				if tc.forwarded != "" {
					req.Header.Set("X-Forwarded-For", tc.forwarded)
				} else {
					req.Header.Set("X-Forwarded-For", fmt.Sprintf("203.0.113.%d", i+10))
				}
				req.Header.Set("X-Real-IP", fmt.Sprintf("203.0.113.%d", i+20))

				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				if w.Code != want {
					t.Fatalf("requisicao %d: status=%d; esperado=%d", i+1, w.Code, want)
				}
			}
		})
	}
}
