package http

import "github.com/Sneypsleep90/mascake-api/internal/domain/shop"

// Cake writes do not accept server-owned identity or persistence fields.
type cakeWrite struct {
	NameEn     string   `json:"nameEn"`
	NameRu     string   `json:"nameRu"`
	Category   string   `json:"category"`
	PricePerKg int64    `json:"pricePerKg"`
	ImageKey   string   `json:"imageKey"`
	ImageURL   string   `json:"imageUrl"`
	DescEn     string   `json:"descEn"`
	DescRu     string   `json:"descRu"`
	Tags       []string `json:"tags"`
	IsPerPiece bool     `json:"isPerPiece"`
	Available  bool     `json:"available"`
	Stock      int      `json:"stock"`
	OnPromo    bool     `json:"onPromo"`
}

func (request cakeWrite) cake() shop.Cake {
	return shop.Cake{
		NameEn: request.NameEn, NameRu: request.NameRu, Category: request.Category,
		PricePerKg: request.PricePerKg, ImageKey: request.ImageKey, ImageURL: request.ImageURL,
		DescEn: request.DescEn, DescRu: request.DescRu, Tags: request.Tags,
		IsPerPiece: request.IsPerPiece, Available: request.Available, Stock: request.Stock, OnPromo: request.OnPromo,
	}
}
