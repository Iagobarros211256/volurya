//go:build integration

package controller

import (
	"api/auth"
	"api/db"
	"api/models"
	"api/repository"
	"api/usecase"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestProductUpdateHTTP exercita PUT /api/products/:id com o controller real,
// o guard de administrador e PostgreSQL. A identidade é simulada como no
// teste de cadastro; a cadeia JWT está em auth/middleware_chain_test.go.
func TestProductUpdateHTTP(t *testing.T) {
	conn := db.SetupTestDB(t)

	var userID int
	if err := conn.QueryRow(
		`INSERT INTO users (email, password) VALUES ($1, $2) RETURNING id`,
		"edicao-http@example.invalid", "test-password",
	).Scan(&userID); err != nil {
		t.Fatal(err)
	}

	repo := repository.NewProductRepository(conn)
	pc := NewProductController(usecase.NewProductUsecase(repo), repo, nil, nil)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	identity := func(c *gin.Context) {
		switch c.GetHeader("X-Test-Identity") {
		case "admin":
			c.Set("user_id", userID)
			c.Set("role", "admin")
		case "member":
			c.Set("user_id", userID)
			c.Set("role", "member")
		}
		c.Next()
	}
	router.GET("/api/products/:productId", pc.GetProductById)
	router.POST("/api/products", identity, auth.RequireAdminRole(), pc.CreateProduct)
	router.PUT("/api/products/:productId", identity, auth.RequireAdminRole(), pc.UpdateProduct)

	send := func(method, url, body, who string, expected int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if who != "" {
			req.Header.Set("X-Test-Identity", who)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != expected {
			t.Fatalf("%s %s (%s): HTTP %d, esperado %d: %s", method, url, who, rec.Code, expected, rec.Body.String())
		}
		return rec
	}
	public := func(id int) models.PublicProduct {
		t.Helper()
		var p models.PublicProduct
		rec := send(http.MethodGet, fmt.Sprintf("/api/products/%d", id), "", "", http.StatusOK)
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// Produtos fictícios de teste: nunca tocam produção.
	rec := send(http.MethodPost, "/api/products",
		`{"name":"Camiseta de pré-venda de teste","sales_type":"preorder",`+
			`"image_url":"/static/imagens/volurya-camiseta-colapsu-prevenda.webp",`+
			`"variants":[{"label":"P","price_cents":6990,"display_order":1},{"label":"M","price_cents":6990,"display_order":2}]}`,
		"admin", http.StatusCreated)
	var created models.Product
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("/api/products/%d", created.ID)

	t.Run("admin obrigatorio", func(t *testing.T) {
		send(http.MethodPut, url, `{"name":"x","price":10}`, "", http.StatusUnauthorized)
		send(http.MethodPut, url, `{"name":"x","price":10}`, "member", http.StatusForbidden)
	})

	t.Run("pre-venda editada substitui tamanhos e recalcula preco", func(t *testing.T) {
		send(http.MethodPut, url,
			`{"name":"Camiseta editada","sales_type":"preorder",`+
				`"image_url":"/static/imagens/volurya-camiseta-colapsu-prevenda.webp",`+
				`"variants":[{"label":"M","price_cents":7490,"display_order":1},{"label":"GG","price_cents":8490,"display_order":2}]}`,
			"admin", http.StatusOK)
		p := public(created.ID)
		if p.Name != "Camiseta editada" || p.Price != 74.9 || len(p.Variants) != 2 ||
			p.Variants[0].Label != "M" || p.Variants[1].Label != "GG" {
			t.Fatalf("catálogo não reflete a edição: %+v", p)
		}
	})

	t.Run("entrada invalida retorna 400 e nao altera nada", func(t *testing.T) {
		before := public(created.ID)
		for _, body := range []string{
			`{`,
			`{"stock":5}`,
			`{"name":"Camiseta","sales_type":"preorder","variants":[]}`,
			`{"name":"Camiseta","sales_type":"preorder","variants":[{"label":"P","price_cents":100},{"label":"p","price_cents":200}]}`,
			`{"name":"Camiseta","price":10,"image_url":"https://exemplo.invalid/x.png"}`,
		} {
			rec := send(http.MethodPut, url, body, "admin", http.StatusBadRequest)
			var resp struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Error == "" {
				t.Fatalf("erro sem mensagem legível: %s", rec.Body.String())
			}
		}
		after := public(created.ID)
		if after.Name != before.Name || after.Price != before.Price || len(after.Variants) != len(before.Variants) {
			t.Fatalf("tentativa inválida alterou o produto: antes=%+v depois=%+v", before, after)
		}
	})

	t.Run("imagem do R2 ja gravada continua aceita", func(t *testing.T) {
		const r2 = "https://imagens.exemplo.invalid/products/123.webp"
		if _, err := conn.Exec(`UPDATE products SET image_url=$1 WHERE id=$2`, r2, created.ID); err != nil {
			t.Fatal(err)
		}
		send(http.MethodPut, url,
			`{"name":"Camiseta editada","sales_type":"preorder","image_url":"`+r2+`",`+
				`"variants":[{"label":"M","price_cents":7490,"display_order":1}]}`,
			"admin", http.StatusOK)
		if got := public(created.ID).ImageURL; got != r2 {
			t.Fatalf("imagem perdida: %q", got)
		}
	})

	t.Run("pre-venda convertida em venda normal", func(t *testing.T) {
		send(http.MethodPut, url, `{"name":"Camiseta","sales_type":"standard","price":79.90,"stock":3}`,
			"admin", http.StatusOK)
		p := public(created.ID)
		if p.SalesType != models.SalesTypeStandard || p.Price != 79.9 || p.Stock != 3 || len(p.Variants) != 0 {
			t.Fatalf("conversão incorreta: %+v", p)
		}
	})

	t.Run("id inexistente ou invalido", func(t *testing.T) {
		send(http.MethodPut, "/api/products/999999", `{"name":"x","price":10}`, "admin", http.StatusNotFound)
		send(http.MethodPut, "/api/products/abc", `{"name":"x","price":10}`, "admin", http.StatusBadRequest)
		send(http.MethodPut, "/api/products/0", `{"name":"x","price":10}`, "admin", http.StatusBadRequest)
	})
}
