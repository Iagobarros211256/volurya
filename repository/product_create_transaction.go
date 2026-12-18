package repository

import (
	"api/models"
	"context"
	"database/sql"
	"fmt"
)

// CreateProductWithContext grava produto e variantes numa única transação.
// Nenhum registro permanece se a gravação de qualquer tamanho falhar.
func (pr *ProductRepository) CreateProductWithContext(ctx context.Context, product models.Product, userID int) (models.Product, error) {
	if product.SalesType == "" {
		product.SalesType = models.SalesTypeStandard
	}

	tx, err := pr.db.BeginTx(ctx, nil)
	if err != nil {
		return models.Product{}, fmt.Errorf("begin product transaction: %w", err)
	}
	defer tx.Rollback()

	err = tx.QueryRowContext(ctx, `
        INSERT INTO products (user_id, name, description, price, stock, sales_type, image_url)
        VALUES ($1, $2, $3, $4, $5, $6, $7)
        RETURNING id
    `, userID, product.Name, product.Description, product.Price,
		product.Stock, product.SalesType, product.ImageURL).Scan(&product.ID)
	if err != nil {
		return models.Product{}, fmt.Errorf("insert product: %w", err)
	}

	product.UserID = userID
	saved, err := insertVariants(ctx, tx, product.ID, product.Variants)
	if err != nil {
		return models.Product{}, err
	}

	if err := tx.Commit(); err != nil {
		return models.Product{}, fmt.Errorf("commit product transaction: %w", err)
	}
	product.Variants = saved
	return product, nil
}

// insertVariants grava os tamanhos de um produto dentro da transação recebida.
func insertVariants(ctx context.Context, tx *sql.Tx, productID int, variants []models.ProductVariant) ([]models.ProductVariant, error) {
	saved := make([]models.ProductVariant, 0, len(variants))
	for _, variant := range variants {
		variant.ProductID = productID
		err := tx.QueryRowContext(ctx, `
            INSERT INTO product_variants (product_id, label, price_cents, display_order)
            VALUES ($1, $2, $3, $4)
            RETURNING id
        `, variant.ProductID, variant.Label, variant.PriceCents,
			variant.DisplayOrder).Scan(&variant.ID)
		if err != nil {
			return nil, fmt.Errorf("insert product variant: %w", err)
		}
		saved = append(saved, variant)
	}
	return saved, nil
}
