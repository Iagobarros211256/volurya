package usecase

import (
	"api/models"
	"errors"
	"strings"
	"testing"
)

func TestValidateProductForCreateStandardPadrao(t *testing.T) {
	p, err := validateProductForCreate(7, models.Product{
		Name: "  Camiseta Volurya  ", Price: 79.9, Stock: 3,
		ImageURL: "/static/imagens/volurya-camiseta-colapsu-prevenda.webp",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Camiseta Volurya" || p.SalesType != models.SalesTypeStandard || p.UserID != 7 || p.Price != 79.9 {
		t.Fatalf("normalização incorreta: %+v", p)
	}
}

func TestValidateProductForCreatePreorderVariantes(t *testing.T) {
	p, err := validateProductForCreate(7, models.Product{
		Name: "Camiseta Colapsu", SalesType: "PREORDER", Price: 0,
		Variants: []models.ProductVariant{
			{ID: 77, ProductID: 123, Label: "  P ", PriceCents: 6990, DisplayOrder: 0},
			{Label: "M", PriceCents: 7990, DisplayOrder: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Price != 69.9 || p.Variants[0].Label != "P" || p.Variants[0].ID != 0 || p.Variants[0].ProductID != 0 {
		t.Fatalf("pré-venda incorreta: %+v", p)
	}
}

func TestValidateProductForCreateRejeicoes(t *testing.T) {
	base := models.Product{Name: "Camiseta", Price: 79.9, Stock: 1}
	cases := []struct {
		name    string
		userID  int
		product models.Product
	}{
		{"sem usuário autenticado", 0, base},
		{"descrição com 1001 caracteres", 7, models.Product{Name: "Camiseta", Price: 10, Description: strings.Repeat("ç", 1001)}},
		{"sem nome", 7, models.Product{Price: 10}},
		{"estoque negativo", 7, models.Product{Name: "Camiseta", Price: 10, Stock: -1}},
		{"preço com três casas", 7, models.Product{Name: "Camiseta", Price: 10.123}},
		{"preço negativo", 7, models.Product{Name: "Camiseta", Price: -1}},
		{"tipo desconhecido", 7, models.Product{Name: "Camiseta", Price: 10, SalesType: "outro"}},
		{"imagem externa na criação", 7, models.Product{Name: "Camiseta", Price: 10, ImageURL: "https://exemplo.invalid/x.jpg"}},
		{"imagem protocolo-relativa", 7, models.Product{Name: "Camiseta", Price: 10, ImageURL: "//exemplo.invalid/x.png"}},
		{"imagem com ..", 7, models.Product{Name: "Camiseta", Price: 10, ImageURL: "/static/imagens/../x.png"}},
		{"imagem com barra dupla", 7, models.Product{Name: "Camiseta", Price: 10, ImageURL: "/static/imagens//x.png"}},
		{"imagem com barra invertida", 7, models.Product{Name: "Camiseta", Price: 10, ImageURL: "/static/imagens/\\x.png"}},
		{"imagem com TAB", 7, models.Product{Name: "Camiseta", Price: 10, ImageURL: "/static/imagens/x\t.png"}},
		{"preorder sem tamanhos", 7, models.Product{Name: "Camiseta", SalesType: "preorder"}},
		{"standard com tamanhos", 7, models.Product{Name: "Camiseta", Price: 10, Variants: []models.ProductVariant{{Label: "P", PriceCents: 1000}}}},
		{"tamanhos repetidos", 7, models.Product{Name: "Camiseta", SalesType: "preorder", Variants: []models.ProductVariant{{Label: "P", PriceCents: 1000}, {Label: "p", PriceCents: 1500}}}},
		{"variante sem preço", 7, models.Product{Name: "Camiseta", SalesType: "preorder", Variants: []models.ProductVariant{{Label: "P", PriceCents: 0}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := validateProductForCreate(tc.userID, tc.product)
			if !errors.Is(err, ErrInvalidProduct) {
				t.Fatalf("esperado ErrInvalidProduct, recebido %v", err)
			}
		})
	}
}

func TestValidateProductForCreateAceitaDescricaoNoLimite(t *testing.T) {
	// 1000 caracteres de 2 bytes: o limite é em caracteres, não em bytes.
	p, err := validateProductForCreate(7, models.Product{Name: "Camiseta", Price: 10, Description: strings.Repeat("ç", 1000)})
	if err != nil {
		t.Fatalf("descrição no limite recusada: %v", err)
	}
	if len(p.Description) != 2000 {
		t.Fatalf("descrição alterada: %d bytes", len(p.Description))
	}
}
