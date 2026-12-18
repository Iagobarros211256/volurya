package usecase

import (
	"api/models"
	"errors"
	"fmt"
	"math"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrInvalidProduct = errors.New("invalid product")

const maxProductPriceCents = int64(9999999999) // NUMERIC(10,2)

func invalidProduct(reason string) error {
	return fmt.Errorf("%w: %s", ErrInvalidProduct, reason)
}

// validateProductForCreate normaliza o payload administrativo antes de qualquer escrita.
func validateProductForCreate(userID int, product models.Product) (models.Product, error) {
	if userID <= 0 {
		return models.Product{}, invalidProduct("administrador não identificado")
	}
	valid, err := normalizeProduct(product, isStaticCatalogImage)
	if err != nil {
		return models.Product{}, err
	}
	valid.ID = 0
	valid.UserID = userID
	return valid, nil
}

// validateProductForUpdate aplica as mesmas regras da criação a uma edição.
// A única diferença: a imagem atual é aceita mesmo fora de /static/imagens/,
// porque pode ser uma URL do R2 gravada pelo fluxo de upload.
func validateProductForUpdate(current models.Product, product models.Product) (models.Product, error) {
	keepsCurrentImage := func(image string) bool {
		return isStaticCatalogImage(image) || (current.ImageURL != "" && image == current.ImageURL)
	}
	valid, err := normalizeProduct(product, keepsCurrentImage)
	if err != nil {
		return models.Product{}, err
	}
	valid.ID = current.ID
	valid.UserID = current.UserID
	return valid, nil
}

// isStaticCatalogImage aceita só caminhos limpos de /static/imagens/.
func isStaticCatalogImage(image string) bool {
	ext := strings.ToLower(path.Ext(image))
	validExt := ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".webp"
	return strings.HasPrefix(image, "/static/imagens/") &&
		len(image) > len("/static/imagens/") &&
		path.Clean(image) == image && !strings.Contains(image, "\\") &&
		!strings.ContainsAny(image, "?#%") && validExt &&
		// O navegador descarta TAB e quebras de linha da URL; a vitrine recusa.
		!strings.ContainsFunc(image, unicode.IsControl)
}

// maxDescriptionRunes limita a descrição exibida na vitrine e na mensagem.
const maxDescriptionRunes = 1000

// normalizeProduct contém as regras comuns a criação e edição.
func normalizeProduct(product models.Product, imageAllowed func(string) bool) (models.Product, error) {
	product.Name = strings.TrimSpace(product.Name)
	if product.Name == "" || utf8.RuneCountInString(product.Name) > 160 {
		return models.Product{}, invalidProduct("nome deve conter de 1 a 160 caracteres")
	}
	product.Description = strings.TrimSpace(product.Description)
	if utf8.RuneCountInString(product.Description) > maxDescriptionRunes {
		return models.Product{}, invalidProduct(fmt.Sprintf("descrição deve ter no máximo %d caracteres", maxDescriptionRunes))
	}
	product.SalesType = strings.ToLower(strings.TrimSpace(product.SalesType))
	if product.SalesType == "" {
		product.SalesType = models.SalesTypeStandard
	}
	if product.SalesType != models.SalesTypeStandard && product.SalesType != models.SalesTypePreorder {
		return models.Product{}, invalidProduct("tipo de venda inválido")
	}
	if product.Stock < 0 {
		return models.Product{}, invalidProduct("estoque não pode ser negativo")
	}
	if math.IsNaN(product.Price) || math.IsInf(product.Price, 0) || product.Price < 0 || product.Price > float64(maxProductPriceCents)/100 {
		return models.Product{}, invalidProduct("preço inválido")
	}
	cents := math.Round(product.Price * 100)
	if math.Abs(product.Price*100-cents) > 1e-6 {
		return models.Product{}, invalidProduct("preço deve ter no máximo duas casas decimais")
	}
	product.Price = cents / 100

	// Imagem local do catálogo; imagens R2 são atribuídas pelo fluxo de upload.
	product.ImageURL = strings.TrimSpace(product.ImageURL)
	if product.ImageURL != "" && !imageAllowed(product.ImageURL) {
		return models.Product{}, invalidProduct("imagem deve ser um caminho estático válido")
	}

	if len(product.Variants) > 32 {
		return models.Product{}, invalidProduct("máximo de 32 tamanhos por produto")
	}
	if product.SalesType == models.SalesTypeStandard {
		if len(product.Variants) != 0 {
			return models.Product{}, invalidProduct("variantes exigem modalidade de pré-venda")
		}
		if product.Price == 0 {
			return models.Product{}, invalidProduct("produto normal precisa de preço positivo")
		}
		product.Variants = nil
	} else {
		if len(product.Variants) == 0 {
			return models.Product{}, invalidProduct("pré-venda exige ao menos um tamanho com preço")
		}
		seen := make(map[string]bool, len(product.Variants))
		var minCents int64
		for i := range product.Variants {
			v := &product.Variants[i]
			v.Label = strings.TrimSpace(v.Label)
			if v.Label == "" || utf8.RuneCountInString(v.Label) > 64 {
				return models.Product{}, invalidProduct("tamanho inválido")
			}
			key := strings.ToLower(v.Label)
			if seen[key] {
				return models.Product{}, invalidProduct("tamanhos duplicados")
			}
			seen[key] = true
			if v.PriceCents <= 0 || v.PriceCents > maxProductPriceCents {
				return models.Product{}, invalidProduct("preço de tamanho inválido")
			}
			if v.DisplayOrder < 0 {
				return models.Product{}, invalidProduct("ordem de tamanho inválida")
			}
			v.ID = 0
			v.ProductID = 0
			if i == 0 || v.PriceCents < minCents {
				minCents = v.PriceCents
			}
		}
		// Preço-base coerente com a menor variante, evitando valor fictício.
		product.Price = float64(minCents) / 100
	}
	return product, nil
}
