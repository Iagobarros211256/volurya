package usecase

import (
	"api/models"
	"errors"
	"testing"
)

func TestValidateProductForUpdateMantemIdentidadeDoAtual(t *testing.T) {
	current := models.Product{ID: 12, UserID: 3, Name: "Antigo", Price: 50, SalesType: models.SalesTypeStandard}
	// id e user_id vindos do corpo devem ser ignorados.
	p, err := validateProductForUpdate(current, models.Product{
		ID: 999, UserID: 777, Name: " Novo nome ", Price: 89.9, Stock: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != 12 || p.UserID != 3 || p.Name != "Novo nome" || p.SalesType != models.SalesTypeStandard {
		t.Fatalf("edição incorreta: %+v", p)
	}
}

func TestValidateProductForUpdatePreVendaRecalculaPreco(t *testing.T) {
	current := models.Product{ID: 1, UserID: 1, SalesType: models.SalesTypePreorder}
	p, err := validateProductForUpdate(current, models.Product{
		Name: "Camiseta", SalesType: "preorder", Price: 999,
		Variants: []models.ProductVariant{
			{ID: 55, ProductID: 1, Label: "G", PriceCents: 8490, DisplayOrder: 2},
			{Label: "P", PriceCents: 7490, DisplayOrder: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Price != 74.9 || p.Variants[0].ID != 0 || p.Variants[0].ProductID != 0 {
		t.Fatalf("pré-venda incorreta: %+v", p)
	}
}

func TestValidateProductForUpdateImagem(t *testing.T) {
	const r2 = "https://imagens.exemplo.invalid/products/123.webp"
	withR2 := models.Product{ID: 1, UserID: 1, ImageURL: r2}
	withoutImage := models.Product{ID: 1, UserID: 1}
	base := models.Product{Name: "Camiseta", Price: 10}

	accepted := []struct {
		name    string
		current models.Product
		image   string
	}{
		{"mantém a URL do R2 já gravada", withR2, r2},
		{"troca por imagem estática", withR2, "/static/imagens/basicamasculina.jpg"},
		{"remove a imagem", withR2, ""},
	}
	for _, tc := range accepted {
		t.Run(tc.name, func(t *testing.T) {
			p := base
			p.ImageURL = tc.image
			if _, err := validateProductForUpdate(tc.current, p); err != nil {
				t.Fatalf("deveria aceitar: %v", err)
			}
		})
	}

	rejected := []struct {
		name    string
		current models.Product
		image   string
	}{
		{"outra URL externa", withR2, "https://imagens.exemplo.invalid/products/456.webp"},
		{"URL externa sem imagem atual", withoutImage, r2},
		{"protocolo-relativa", withR2, "//imagens.exemplo.invalid/products/123.webp"},
		{"caminho com ..", withR2, "/static/imagens/../x.png"},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			p := base
			p.ImageURL = tc.image
			if _, err := validateProductForUpdate(tc.current, p); !errors.Is(err, ErrInvalidProduct) {
				t.Fatalf("esperado ErrInvalidProduct, recebido %v", err)
			}
		})
	}
}

func TestValidateProductForUpdateRecusaCorpoIncompleto(t *testing.T) {
	current := models.Product{ID: 1, UserID: 1, Name: "Camiseta", Price: 79.9, Stock: 2}
	// Antes, {"stock":5} zerava nome e preço. Agora a edição é recusada.
	cases := map[string]models.Product{
		"só estoque":           {Stock: 5},
		"preço com três casas": {Name: "Camiseta", Price: 10.123},
		"preço zero em normal": {Name: "Camiseta", Price: 0},
		"tipo desconhecido":    {Name: "Camiseta", Price: 10, SalesType: "outro"},
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := validateProductForUpdate(current, p); !errors.Is(err, ErrInvalidProduct) {
				t.Fatalf("esperado ErrInvalidProduct, recebido %v", err)
			}
		})
	}
}
