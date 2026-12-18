package repository

import (
	"api/models"
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// UpdateProductWithContext substitui os dados e os tamanhos de um produto
// numa única transação. Se qualquer tamanho falhar, nada muda.
// Os tamanhos são trocados por inteiro: nenhum pedido referencia
// product_variants, e a mensagem do WhatsApp usa o nome do tamanho.
func (pr *ProductRepository) UpdateProductWithContext(ctx context.Context, product models.Product) (models.Product, error) {
	tx, err := pr.db.BeginTx(ctx, nil)
	if err != nil {
		return models.Product{}, fmt.Errorf("begin product update: %w", err)
	}
	defer tx.Rollback()

	err = tx.QueryRowContext(ctx, `
        UPDATE products
           SET name = $1, description = $2, price = $3, stock = $4,
               sales_type = $5, image_url = $6
         WHERE id = $7
     RETURNING user_id
    `, product.Name, product.Description, product.Price, product.Stock,
		product.SalesType, product.ImageURL, product.ID).Scan(&product.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Product{}, ErrProductNotFound
	}
	if err != nil {
		return models.Product{}, fmt.Errorf("update product %d: %w", product.ID, err)
	}

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM product_variants WHERE product_id = $1`, product.ID); err != nil {
		return models.Product{}, fmt.Errorf("delete product %d variants: %w", product.ID, err)
	}

	saved, err := insertVariants(ctx, tx, product.ID, product.Variants)
	if err != nil {
		return models.Product{}, err
	}

	if err := tx.Commit(); err != nil {
		return models.Product{}, fmt.Errorf("commit product update: %w", err)
	}
	product.Variants = saved
	return product, nil
}
