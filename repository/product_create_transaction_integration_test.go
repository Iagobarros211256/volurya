//go:build integration

package repository_test

import (
	"api/db"
	"api/models"
	"api/repository"
	"context"
	"testing"
)

func TestCreateProductWithContextGravaVariantes(t *testing.T) {
	conn := db.SetupTestDB(t)
	var userID int
	err := conn.QueryRow(`INSERT INTO users (email, password) VALUES ($1, $2) RETURNING id`, "catalogo-transacao@example.invalid", "test-password").Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}

	repo := repository.NewProductRepository(conn)
	created, err := repo.CreateProductWithContext(context.Background(), models.Product{
		Name: "Camiseta Volurya", Description: "Pré-venda", SalesType: models.SalesTypePreorder,
		Price: 69.9, Stock: 0, ImageURL: "/static/imagens/volurya-camiseta-colapsu-prevenda.webp",
		Variants: []models.ProductVariant{
			{Label: "P", PriceCents: 6990, DisplayOrder: 0},
			{Label: "M", PriceCents: 7990, DisplayOrder: 1},
		},
	}, userID)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID <= 0 || len(created.Variants) != 2 || created.Variants[0].ID <= 0 {
		t.Fatalf("produto criado inválido: %+v", created)
	}

	var salesType string
	if err := conn.QueryRow(`SELECT sales_type FROM products WHERE id=$1`, created.ID).Scan(&salesType); err != nil {
		t.Fatal(err)
	}
	if salesType != models.SalesTypePreorder {
		t.Fatalf("tipo inesperado: %s", salesType)
	}
	var n int
	if err := conn.QueryRow(`SELECT count(*) FROM product_variants WHERE product_id=$1`, created.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("variantes gravadas: %d", n)
	}
}

func TestCreateProductWithContextRollbackQuandoVarianteFalha(t *testing.T) {
	conn := db.SetupTestDB(t)
	var userID int
	err := conn.QueryRow(`INSERT INTO users (email, password) VALUES ($1, $2) RETURNING id`, "catalogo-rollback@example.invalid", "test-password").Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}
	repo := repository.NewProductRepository(conn)

	// Duplicata viola a constraint UNIQUE(product_id, label) depois do primeiro INSERT.
	_, err = repo.CreateProductWithContext(context.Background(), models.Product{
		Name: "Camiseta rollback", Price: 69.9, SalesType: models.SalesTypePreorder,
		Variants: []models.ProductVariant{
			{Label: "P", PriceCents: 6990},
			{Label: "P", PriceCents: 7990},
		},
	}, userID)
	if err == nil {
		t.Fatal("esperado erro ao inserir variante duplicada")
	}

	var n int
	if err := conn.QueryRow(`SELECT count(*) FROM products WHERE user_id=$1`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("produto parcial após rollback: %d", n)
	}
	if err := conn.QueryRow(`SELECT count(*) FROM product_variants`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("variante parcial após rollback: %d", n)
	}
}
