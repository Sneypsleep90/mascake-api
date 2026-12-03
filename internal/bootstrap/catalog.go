package bootstrap

import (
	_ "embed"
	"encoding/json"

	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
)

//go:embed catalog.json
var catalogJSON []byte

func Catalog() ([]shop.Cake, error) {
	cakes := []shop.Cake{}
	err := json.Unmarshal(catalogJSON, &cakes)
	return cakes, err
}
