//go:build integration

package repository_test

import (
	"api/db"
	"api/models"
	"api/repository"
	"context"
	"errors"
	"testing"
)

func seedPreorder(t *testing.T, repo *repository.ProductRepository, userID int) models.Product {
	t.Helper()
	created, err := repo.CreateProductWithContext(context.Background(), models.Product{
		Name: "Camiseta de teste", SalesType: models.SalesTypePreorder, Price: 69.9,
		Variants: []models.ProductVariant{
			{Label: "P", PriceCents: 6990, DisplayOrder: 1},
			{Label: "M", PriceCents: 7490, DisplayOrder: 2},
		},
	}, userID)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func seedUser(t *testing.T, email string) (*repository.ProductRepository, int) {
	t.Helper()
	conn := db.SetupTestDB(t)
	var userID int
	if err := conn.QueryRow(`INSERT INTO users (email, password) VALUES ($1, $2) RETURNING id`,
		email, "test-password").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewProductRepository(conn)
	return repo, userID
}

func TestUpdateProductWithContextSubstituiTamanhos(t *testing.T) {
	repo, userID := seedUser(t, "edicao-transacao@example.invalid")
	created := seedPreorder(t, repo, userID)

	updated, err := repo.UpdateProductWithContext(context.Background(), models.Product{
		ID: created.ID, Name: "Camiseta editada", SalesType: models.SalesTypePreorder, Price: 74.9,
		Variants: []models.ProductVariant{
			{Label: "M", PriceCents: 7490, DisplayOrder: 1},
			{Label: "GG", PriceCents: 8490, DisplayOrder: 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.UserID != userID || len(updated.Variants) != 2 {
		t.Fatalf("retorno incorreto: %+v", updated)
	}

	got, err := repo.GetProductById(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Camiseta editada" || got.Price != 74.9 || len(got.Variants) != 2 ||
		got.Variants[0].Label != "M" || got.Variants[1].Label != "GG" {
		t.Fatalf("banco não reflete a edição: %+v", got)
	}
}

func TestUpdateProductWithContextPreVendaParaNormalRemoveTamanhos(t *testing.T) {
	repo, userID := seedUser(t, "edicao-conversao@example.invalid")
	created := seedPreorder(t, repo, userID)

	if _, err := repo.UpdateProductWithContext(context.Background(), models.Product{
		ID: created.ID, Name: "Camiseta", SalesType: models.SalesTypeStandard, Price: 79.9, Stock: 3,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetProductById(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SalesType != models.SalesTypeStandard || got.Stock != 3 || len(got.Variants) != 0 {
		t.Fatalf("conversão incorreta: %+v", got)
	}
}

func TestUpdateProductWithContextRollbackQuandoTamanhoFalha(t *testing.T) {
	repo, userID := seedUser(t, "edicao-rollback@example.invalid")
	created := seedPreorder(t, repo, userID)

	// UNIQUE(product_id, label): o segundo "G" falha depois do UPDATE e do DELETE.
	_, err := repo.UpdateProductWithContext(context.Background(), models.Product{
		ID: created.ID, Name: "Nome que não pode ficar", SalesType: models.SalesTypePreorder, Price: 80,
		Variants: []models.ProductVariant{
			{Label: "G", PriceCents: 8000, DisplayOrder: 1},
			{Label: "G", PriceCents: 8100, DisplayOrder: 2},
		},
	})
	if err == nil {
		t.Fatal("esperado erro de tamanho duplicado")
	}

	got, err := repo.GetProductById(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Camiseta de teste" || got.Price != 69.9 || len(got.Variants) != 2 ||
		got.Variants[0].Label != "P" || got.Variants[1].Label != "M" {
		t.Fatalf("rollback incompleto: %+v", got)
	}
}

func TestUpdateProductWithContextProdutoInexistente(t *testing.T) {
	repo, _ := seedUser(t, "edicao-inexistente@example.invalid")
	_, err := repo.UpdateProductWithContext(context.Background(), models.Product{
		ID: 999999, Name: "Fantasma", SalesType: models.SalesTypeStandard, Price: 10,
	})
	if !errors.Is(err, repository.ErrProductNotFound) {
		t.Fatalf("esperado ErrProductNotFound, recebido %v", err)
	}
}
