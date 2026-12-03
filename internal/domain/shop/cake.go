package shop

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/google/uuid"
)

var imageKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{0,100}$`)

type Cake struct {
	ID         uuid.UUID `json:"id"`
	NameEn     string    `json:"nameEn"`
	NameRu     string    `json:"nameRu"`
	Category   string    `json:"category"`
	PricePerKg int64     `json:"pricePerKg"`
	ImageKey   string    `json:"imageKey"`
	ImageURL   string    `json:"imageUrl"`
	DescEn     string    `json:"descEn"`
	DescRu     string    `json:"descRu"`
	Tags       []string  `json:"tags"`
	IsPerPiece bool      `json:"isPerPiece"`
	Available  bool      `json:"available"`
	Stock      int       `json:"stock"`
	OnPromo    bool      `json:"onPromo"`
}

func (c Cake) Validate() error {
	validNames := strings.TrimSpace(c.NameEn) != "" && strings.TrimSpace(c.NameRu) != ""
	validLengths := len(c.NameEn) <= 500 && len(c.NameRu) <= 500 && len(c.DescEn) <= 20000 && len(c.DescRu) <= 20000
	validNumbers := c.PricePerKg > 0 && c.PricePerKg <= 1000000 && c.Stock >= 0 && c.Stock <= 1000000
	if !validNames || !validLengths || !validNumbers {
		return domain.ErrInvalidInput
	}
	if !ValidCategory(c.Category) || !imageKeyPattern.MatchString(c.ImageKey) || len(c.Tags) > 3 {
		return domain.ErrInvalidInput
	}
	seen := make(map[string]bool, len(c.Tags))
	for _, tag := range c.Tags {
		if !ValidTag(tag) || seen[tag] {
			return domain.ErrInvalidInput
		}
		seen[tag] = true
	}
	if c.ImageURL == "" {
		return nil
	}
	if strings.HasPrefix(c.ImageURL, "/uploads/") {
		name := strings.TrimPrefix(c.ImageURL, "/uploads/")
		if len(name) == 40 && (strings.HasSuffix(name, ".jpg") || strings.HasSuffix(name, ".png")) {
			if _, err := uuid.Parse(name[:36]); err == nil {
				return nil
			}
		}
		return domain.ErrInvalidInput
	}
	u, err := url.ParseRequestURI(c.ImageURL)
	if err != nil || len(c.ImageURL) > 2048 || u.Host == "" || u.User != nil {
		return domain.ErrInvalidInput
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return domain.ErrInvalidInput
	}
	return nil
}

func ValidCategory(value string) bool {
	return value == "WEDDING" || value == "BIRTHDAY" || value == "USUAL"
}

func ValidTag(value string) bool {
	return value == "CHOCOLATE" || value == "FRUIT" || value == "BESTSELLER"
}

type CakeFilter struct {
	Query    string
	Category string
	Tag      string
	Promo    bool
	Sort     string
	Limit    int
	Offset   int
}

type CakePatch struct {
	Available *bool `json:"available"`
	OnPromo   *bool `json:"onPromo"`
	Stock     *int  `json:"stock"`
}
