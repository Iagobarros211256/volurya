//go:build integration

package controller

import (
	"api/auth"
	"api/db"
	"api/models"
	"api/repository"
	"api/usecase"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestProductCreateHTTPValidationAndCatalog exercises the actual controller,
// administrator-role guard and PostgreSQL-backed public catalogue.
// The identity middleware simulates a previously validated JWT; token signature
// verification is covered by the auth package, not by this test.
func TestProductCreateHTTPValidationAndCatalog(t *testing.T) {
	conn := db.SetupTestDB(t)

	var userID int
	if err := conn.QueryRow(
		`INSERT INTO users (email, password) VALUES ($1, $2) RETURNING id`,
		"catalogo-http@example.invalid", "test-password",
	).Scan(&userID); err != nil {
		t.Fatal(err)
	}

	repo := repository.NewProductRepository(conn)
	pc := NewProductController(usecase.NewProductUsecase(repo), repo, nil, nil)
	gin.SetMode(gin.TestMode)
	router := gin.New()

	// Public catalogue and protected write use the same URLs as the application.
	router.GET("/api/products", pc.GetProducts)
	router.POST("/api/products", func(c *gin.Context) {
		// Test-only replacement for the upstream auth.Middleware.
		switch c.GetHeader("X-Test-Identity") {
		case "admin":
			c.Set("user_id", userID)
			c.Set("role", "admin")
		case "member":
			c.Set("user_id", userID)
			c.Set("role", "member")
		}
		c.Next()
	}, auth.RequireAdminRole(), pc.CreateProduct)

	post := func(body, identity string, expected int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/products", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if identity != "" {
			req.Header.Set("X-Test-Identity", identity)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != expected {
			t.Fatalf("identity=%q: HTTP %d, esperado %d, resposta=%s", identity, rec.Code, expected, rec.Body.String())
		}
		return rec
	}

	// The tests below use fictitious merchandise/prices and never touch production.
	standardJSON := `{"name":"Camiseta de teste","price":79.90,"stock":2}`

	t.Run("admin obrigatorio", func(t *testing.T) {
		post(standardJSON, "", http.StatusUnauthorized)
		post(standardJSON, "member", http.StatusForbidden)
	})

	t.Run("entrada invalida retorna 400", func(t *testing.T) {
		cases := []string{
			`{`,
			`{"price":79.90,"stock":2}`,
			`{"name":"Camiseta de teste","sales_type":"preorder","variants":[]}`,
			`{"name":"Camiseta de teste","sales_type":"preorder","variants":[{"label":"P","price_cents":6990},{"label":"p","price_cents":7990}]}`,
		}
		for _, body := range cases {
			rec := post(body, "admin", http.StatusBadRequest)
			var response struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || response.Error == "" {
				t.Fatalf("resposta de validação inválida: body=%s err=%v", rec.Body.String(), err)
			}
		}
	})

	var count int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM products`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("tentativas não autorizadas/inválidas alteraram o catálogo: %d", count)
	}

	t.Run("produto comum criado", func(t *testing.T) {
		rec := post(standardJSON, "admin", http.StatusCreated)
		var created models.Product
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		if created.ID <= 0 || created.UserID != userID || created.Name != "Camiseta de teste" ||
			created.SalesType != models.SalesTypeStandard || created.Price != 79.90 || len(created.Variants) != 0 {
			t.Fatalf("produto comum incorreto: %+v", created)
		}
	})

	t.Run("pre-venda com tamanhos criada", func(t *testing.T) {
		body := `{"name":"Camiseta de pré-venda de teste","price":0,"stock":0,"sales_type":"preorder",` +
			`"image_url":"/static/imagens/volurya-camiseta-colapsu-prevenda.webp",` +
			`"variants":[{"label":"P","price_cents":7990,"display_order":1},` +
			`{"label":"M","price_cents":6990,"display_order":2}]}`
		rec := post(body, "admin", http.StatusCreated)
		var created models.Product
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		if created.ID <= 0 || created.SalesType != models.SalesTypePreorder ||
			created.Price != 69.90 || len(created.Variants) != 2 {
			t.Fatalf("pré-venda incorreta: %+v", created)
		}
		for _, variant := range created.Variants {
			if variant.ID <= 0 || variant.ProductID != created.ID {
				t.Fatalf("variante sem identidade persistida: %+v", variant)
			}
		}
	})

	t.Run("catálogo público devolve variantes sem dados internos", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/products?limit=12", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/products HTTP %d: %s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), `"user_id"`) {
			t.Fatalf("catálogo público expôs user_id: %s", rec.Body.String())
		}
		var result struct {
			Data []models.PublicProduct `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if len(result.Data) != 2 {
			t.Fatalf("catálogo deveria conter 2 produtos: %+v", result.Data)
		}
		var found bool
		for _, product := range result.Data {
			if product.SalesType == models.SalesTypePreorder {
				found = product.ID > 0 && product.Price == 69.90 && len(product.Variants) == 2
			}
		}
		if !found {
			t.Fatalf("pré-venda e variantes não retornadas pelo catálogo: %+v", result.Data)
		}
	})

	if err := conn.QueryRow(`SELECT COUNT(*) FROM products`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("esperados 2 produtos persistidos, obtidos %d", count)
	}
	if err := conn.QueryRow(`SELECT COUNT(*) FROM product_variants`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("esperadas 2 variantes persistidas, obtidas %d", count)
	}
}
