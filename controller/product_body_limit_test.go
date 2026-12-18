package controller

import (
	"api/usecase"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// O corpo é recusado antes de chegar ao banco: o usecase pode ficar sem repositório.
func bodyLimitRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	pc := NewProductController(usecase.NewProductUsecase(nil), nil, nil, nil)
	r := gin.New()
	r.POST("/api/products", func(c *gin.Context) { c.Set("user_id", 1); pc.CreateProduct(c) })
	r.PUT("/api/products/:productId", pc.UpdateProduct)
	return r
}

func sendJSON(r *gin.Engine, method, url, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestProdutoCorpoGrandeDemaisRecebe413(t *testing.T) {
	r := bodyLimitRouter()
	// JSON válido com 70 KiB de descrição: o limite é de 64 KiB.
	big := `{"name":"Camiseta","price":10,"description":"` + strings.Repeat("x", 70<<10) + `"}`
	for _, tc := range []struct{ method, url string }{
		{http.MethodPost, "/api/products"},
		{http.MethodPut, "/api/products/1"},
	} {
		rec := sendJSON(r, tc.method, tc.url, big)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("%s %s: HTTP %d, esperado 413: %s", tc.method, tc.url, rec.Code, rec.Body.String())
		}
	}
}

func TestProdutoDescricaoLongaRecebe400ComMensagem(t *testing.T) {
	r := bodyLimitRouter()
	body := `{"name":"Camiseta","price":10,"description":"` + strings.Repeat("ç", 1001) + `"}`
	rec := sendJSON(r, http.MethodPost, "/api/products", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("HTTP %d, esperado 400: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || !strings.Contains(resp.Error, "descrição") {
		t.Fatalf("mensagem inesperada: %s", rec.Body.String())
	}
}
