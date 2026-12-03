//go:build integration

package http_test

import (
	"testing"

	"github.com/Sneypsleep90/mascake-api/internal/bootstrap"
	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
)

func TestCatalogSeedBackfillsPhotosWithoutResettingProducts(t *testing.T) {
	f := newContractFixture(t)
	catalog, err := bootstrap.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	// Simulate the already installed catalog from before photos were bundled.
	withoutPhotos := make([]shop.Cake, len(catalog))
	copy(withoutPhotos, catalog)
	for i := range withoutPhotos {
		withoutPhotos[i].ImageURL = ""
	}
	count, err := f.shop.SeedCakes(t.Context(), withoutPhotos)
	if err != nil || count != int64(len(catalog)) {
		t.Fatalf("initial seed: count=%d, error=%v", count, err)
	}
	editedID, customID, deletedID := catalog[0].ID, catalog[1].ID, catalog[2].ID
	if _, err = f.pool.Exec(t.Context(), `UPDATE shop_cakes SET name_ru='Правка администратора',stock=2,available=false,on_promo=false WHERE id=$1`, editedID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.pool.Exec(t.Context(), `UPDATE shop_cakes SET image_url='https://example.com/custom.jpg' WHERE id=$1`, customID); err != nil {
		t.Fatal(err)
	}
	if err = f.shop.DeleteCake(t.Context(), deletedID); err != nil {
		t.Fatal(err)
	}
	// Set a valid photo URL explicitly so the test also exposes repository behavior
	// before the bundled JSON has been updated.
	for i := range catalog {
		catalog[i].ImageURL = "/uploads/" + catalog[i].ID.String() + ".jpg"
	}
	for attempt := range 2 {
		count, err = f.shop.SeedCakes(t.Context(), catalog)
		if err != nil || count != 0 {
			t.Fatalf("repeat %d: inserted=%d error=%v", attempt, count, err)
		}
		cake, err := f.shop.GetCake(t.Context(), editedID)
		if err != nil {
			t.Fatal(err)
		}
		if cake.ImageURL != catalog[0].ImageURL {
			t.Fatalf("missing photo was not backfilled: %q", cake.ImageURL)
		}
		if cake.NameRu != "Правка администратора" || cake.Stock != 2 || cake.Available || cake.OnPromo {
			t.Fatalf("seed reset admin edits: %+v", cake)
		}
		custom, err := f.shop.GetCake(t.Context(), customID)
		if err != nil {
			t.Fatal(err)
		}
		if custom.ImageURL != "https://example.com/custom.jpg" {
			t.Fatal("seed replaced a custom photo")
		}
		var deleted bool
		var photo string
		if err = f.pool.QueryRow(t.Context(), "SELECT deleted,image_url FROM shop_cakes WHERE id=$1", deletedID).Scan(&deleted, &photo); err != nil {
			t.Fatal(err)
		}
		if !deleted || photo != "" {
			t.Fatal("seed changed a deleted card")
		}
	}
}
