package middleware

import (
	"fmt"
	"net"
	"strings"

	"github.com/gin-gonic/gin"
)

// ConfigureTrustedProxy limita a origem confiavel de X-Forwarded-For a um
// unico proxy. Nao confia em X-Real-IP, mesmo quando a requisicao vem do proxy.
//
// Em producao, a ausencia de um IP valido impede a inicializacao. Fora de
// producao, ausencia significa nao confiar em nenhum proxy (fail-closed).
func ConfigureTrustedProxy(router *gin.Engine, rawIP string, production bool) error {
	if router == nil {
		return fmt.Errorf("roteador Gin ausente")
	}

	router.RemoteIPHeaders = []string{"X-Forwarded-For"}
	router.TrustedPlatform = ""

	value := strings.TrimSpace(rawIP)
	if value == "" {
		if production {
			return fmt.Errorf("TRUSTED_PROXY_IP obrigatorio em producao")
		}
		return router.SetTrustedProxies(nil)
	}

	ip := net.ParseIP(value)
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() {
		return fmt.Errorf("TRUSTED_PROXY_IP deve ser um unico endereco IP valido")
	}

	return router.SetTrustedProxies([]string{ip.String()})
}
