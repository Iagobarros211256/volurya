package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// Testes da cadeia usada em produção para as rotas administrativas:
// Middleware() -> RequireAdminRole() -> handler.
// Cada token inválido precisa parar em 401 antes de chegar ao handler.

// adminChainRouter monta a mesma ordem de middlewares do cmd/main.go.
func adminChainRouter(reached *bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api")
	api.Use(Middleware())
	admin := api.Group("/products")
	admin.Use(RequireAdminRole())
	admin.POST("", func(c *gin.Context) {
		*reached = true
		c.JSON(http.StatusOK, gin.H{"user_id": c.GetInt("user_id")})
	})
	return r
}

type chainRequest struct {
	bearer string
	cookie string
	header string // Authorization bruto, quando o teste precisa de formato específico
}

func runChain(t *testing.T, req chainRequest) (int, bool, *httptest.ResponseRecorder) {
	t.Helper()
	var reached bool
	r := adminChainRouter(&reached)
	httpReq := httptest.NewRequest(http.MethodPost, "/api/products", strings.NewReader("{}"))
	switch {
	case req.header != "":
		httpReq.Header.Set("Authorization", req.header)
	case req.bearer != "":
		httpReq.Header.Set("Authorization", "Bearer "+req.bearer)
	}
	if req.cookie != "" {
		httpReq.AddCookie(&http.Cookie{Name: "access_token", Value: req.cookie})
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httpReq)
	return rec.Code, reached, rec
}

// signWith assina claims com o método e a chave informados.
func signWith(t *testing.T, method jwt.SigningMethod, key any, claims Claims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatalf("assinar token de teste: %v", err)
	}
	return token
}

func claimsFor(userID int, role string, notBefore, expiresAt time.Time) Claims {
	return Claims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(notBefore),
			NotBefore: jwt.NewNumericDate(notBefore),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
}

func validToken(t *testing.T, userID int, role string) string {
	t.Helper()
	token, err := GenerateToken(userID, role, 15*time.Minute)
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	return token
}

func TestAdminChain_AceitaAdminValido(t *testing.T) {
	cases := map[string]chainRequest{
		"header Bearer":       {bearer: validToken(t, 42, "admin")},
		"cookie access_token": {cookie: validToken(t, 42, "admin")},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			code, reached, rec := runChain(t, req)
			if code != http.StatusOK || !reached {
				t.Fatalf("esperado 200 e handler alcançado, obtido %d (alcançado=%v): %s", code, reached, rec.Body.String())
			}
			var body struct {
				UserID int `json:"user_id"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.UserID != 42 {
				t.Fatalf("user_id não propagado do token: body=%s err=%v", rec.Body.String(), err)
			}
		})
	}
}

func TestAdminChain_UsuarioComumRecebe403(t *testing.T) {
	code, reached, _ := runChain(t, chainRequest{bearer: validToken(t, 7, "user")})
	if code != http.StatusForbidden || reached {
		t.Fatalf("esperado 403 sem alcançar o handler, obtido %d (alcançado=%v)", code, reached)
	}
}

func TestAdminChain_RecusaTokensInvalidos(t *testing.T) {
	now := time.Now()

	otherSecret := []byte("outro-segredo-de-teste-com-mais-de-32-caracteres")
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gerar chave RSA: %v", err)
	}

	// Token de usuário comum com a role trocada para admin no payload,
	// mantendo a assinatura original.
	userToken := validToken(t, 7, "user")
	parts := strings.Split(userToken, ".")
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decodificar payload: %v", err)
	}
	tampered := strings.Replace(string(payload), `"role":"user"`, `"role":"admin"`, 1)
	if tampered == string(payload) {
		t.Fatalf("payload não contém role user: %s", payload)
	}
	tamperedToken := parts[0] + "." + base64.RawURLEncoding.EncodeToString([]byte(tampered)) + "." + parts[2]

	// alg "none": jwt-go só assina com esse método usando a constante abaixo,
	// justamente para simular o ataque.
	noneToken := signWith(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType,
		claimsFor(1, "admin", now, now.Add(time.Hour)))

	cases := map[string]chainRequest{
		"sem token":              {},
		"lixo no lugar do token": {bearer: "nao-e-um-jwt"},
		"assinado com outro segredo": {bearer: signWith(t, jwt.SigningMethodHS256, otherSecret,
			claimsFor(1, "admin", now, now.Add(time.Hour)))},
		"role adulterada no payload": {bearer: tamperedToken},
		"alg none":                   {bearer: noneToken},
		"assinatura RS256 (método não-HMAC)": {bearer: signWith(t, jwt.SigningMethodRS256, rsaKey,
			claimsFor(1, "admin", now, now.Add(time.Hour)))},
		"expirado": {bearer: signWith(t, jwt.SigningMethodHS256, secret,
			claimsFor(1, "admin", now.Add(-2*time.Hour), now.Add(-time.Hour)))},
		"ainda não válido (nbf futuro)": {bearer: signWith(t, jwt.SigningMethodHS256, secret,
			claimsFor(1, "admin", now.Add(time.Hour), now.Add(2*time.Hour)))},
		"esquema Basic":     {header: "Basic " + validToken(t, 1, "admin")},
		"bearer minúsculo":  {header: "bearer " + validToken(t, 1, "admin")},
		"cookie adulterado": {cookie: tamperedToken},
	}

	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			code, reached, rec := runChain(t, req)
			if code != http.StatusUnauthorized || reached {
				t.Fatalf("esperado 401 sem alcançar o handler, obtido %d (alcançado=%v): %s", code, reached, rec.Body.String())
			}
		})
	}
}

// Comportamento ATUAL, registrado de propósito: access e refresh token usam
// o mesmo segredo e as mesmas claims (ver comentário em jwt.go), então o
// Middleware aceita um refresh token de 7 dias como se fosse access token.
// Quando a separação for implementada, este teste vai falhar e deve ser
// invertido para exigir 401.
func TestAdminChain_LacunaConhecida_RefreshTokenAceitoComoAccess(t *testing.T) {
	refresh, _, err := GenerateRefreshToken(42, "admin", 7*24*time.Hour)
	if err != nil {
		t.Fatalf("GenerateRefreshToken: %v", err)
	}
	code, reached, _ := runChain(t, chainRequest{bearer: refresh})
	if code != http.StatusOK || !reached {
		t.Fatalf("o comportamento mudou (obtido %d): se a separação foi feita, inverta este teste para exigir 401", code)
	}
}
