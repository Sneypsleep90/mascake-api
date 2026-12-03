package bootstrap_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sneypsleep90/mascake-api/internal/bootstrap"
)

func TestWriteCatalogImagesInstallsPhotosAndCanBeRepeated(t *testing.T) {
	t.Parallel()
	directory := filepath.Join(t.TempDir(), "uploads")
	cakes, err := bootstrap.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	count, err := bootstrap.WriteCatalogImages(directory)
	if err != nil {
		t.Fatal(err)
	}
	if count != len(cakes) {
		t.Fatalf("installed %d photos, want %d", count, len(cakes))
	}
	for _, cake := range cakes {
		name := strings.TrimPrefix(cake.ImageURL, "/uploads/")
		got, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("images", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("installed image differs: %s", name)
		}
	}
	count, err = bootstrap.WriteCatalogImages(directory)
	if err != nil || count != 0 {
		t.Fatalf("repeat install: count=%d error=%v", count, err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(cakes) {
		t.Fatal("repeat install created extra files")
	}
}

func TestWriteCatalogImagesPreservesAnExistingDifferentFile(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	cakes, err := bootstrap.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, strings.TrimPrefix(cakes[0].ImageURL, "/uploads/"))
	existing := []byte("existing photo must not be overwritten")
	if err = os.WriteFile(path, existing, 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err = bootstrap.WriteCatalogImages(directory); err == nil {
		t.Fatal("expected an error on conflicting photo contents")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, existing) {
		t.Fatal("installer overwrote an existing photo")
	}
}

func TestWriteCatalogImagesRejectsAnInvalidDirectory(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(path, []byte("file"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := bootstrap.WriteCatalogImages(path); err == nil {
		t.Fatal("expected directory creation to fail")
	}
}
