package bootstrap_test

import (
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sneypsleep90/mascake-api/internal/bootstrap"
	"github.com/google/uuid"
)

func TestCatalogHasCompleteProductsAndPhotographs(t *testing.T) {
	t.Parallel()
	cakes, err := bootstrap.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(cakes) != 20 {
		t.Fatalf("catalog size = %d, want 20", len(cakes))
	}
	seen := make(map[uuid.UUID]bool)
	categories := make(map[string]bool)
	for _, cake := range cakes {
		t.Run(cake.ImageKey, func(t *testing.T) {
			if cake.ID == uuid.Nil || seen[cake.ID] {
				t.Fatalf("missing/duplicate stable ID: %s", cake.ID)
			}
			seen[cake.ID] = true
			categories[cake.Category] = true
			if err := cake.Validate(); err != nil {
				t.Fatalf("invalid seed product: %v", err)
			}
			if cake.DescEn == "" || cake.DescRu == "" {
				t.Fatal("both descriptions must be present")
			}
			if !strings.HasPrefix(cake.ImageURL, "/uploads/"+cake.ID.String()+".") {
				t.Fatalf("missing/stable image URL: %q", cake.ImageURL)
			}
			path := filepath.Join("images", strings.TrimPrefix(cake.ImageURL, "/uploads/"))
			file, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			info, err := file.Stat()
			if err != nil {
				t.Fatal(err)
			}
			if info.Size() > 5<<20 {
				t.Fatal("seed photo exceeds upload byte limit")
			}
			config, format, err := image.DecodeConfig(file)
			if err != nil {
				t.Fatal(err)
			}
			if format != "jpeg" && format != "png" {
				t.Fatalf("unsupported format: %s", format)
			}
			if int64(config.Width)*int64(config.Height) > 25000000 {
				t.Fatal("seed photo exceeds pixel limit")
			}
			if _, err = file.Seek(0, 0); err != nil {
				t.Fatal(err)
			}
			if _, _, err = image.Decode(file); err != nil {
				t.Fatalf("corrupt photo: %v", err)
			}
		})
	}
	if len(categories) != 3 {
		t.Fatalf("expected all three categories, got %v", categories)
	}
}
