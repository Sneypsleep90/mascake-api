package bootstrap

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed images/*.jpg images/*.png
var catalogImages embed.FS

// WriteCatalogImages installs bundled product photos without replacing existing
// files. The returned count includes only newly installed images.
func WriteCatalogImages(directory string) (int, error) {
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return 0, fmt.Errorf("creating catalog uploads directory: %w", err)
	}
	entries, err := catalogImages.ReadDir("images")
	if err != nil {
		return 0, err
	}
	var count int
	for _, entry := range entries {
		data, err := catalogImages.ReadFile("images/" + entry.Name())
		if err != nil {
			return count, err
		}
		created, err := writeCatalogImage(filepath.Join(directory, entry.Name()), data)
		if err != nil {
			return count, fmt.Errorf("installing catalog photo %s: %w", entry.Name(), err)
		}
		if created {
			count++
		}
	}
	return count, nil
}

func writeCatalogImage(path string, data []byte) (bool, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if errors.Is(err, os.ErrExist) {
		existing, err := os.ReadFile(path)
		if err != nil {
			return false, err
		}
		if !bytes.Equal(existing, data) {
			return false, errors.New("file already exists with different contents")
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		_ = os.Remove(path)
		return false, err
	}
	return true, nil
}
