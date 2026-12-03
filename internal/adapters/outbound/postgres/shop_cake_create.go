package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func shopRequestHash(input any) (string, error) {
	encoded, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(encoded)
	return hex.EncodeToString(hash[:]), nil
}

func (r *ShopRepository) CreateCake(ctx context.Context, actorID, key uuid.UUID, cake shop.Cake) (shop.Cake, error) {
	if actorID == uuid.Nil || key == uuid.Nil {
		return shop.Cake{}, domain.ErrInvalidInput
	}
	cake.ID = uuid.Nil
	requestHash, err := shopRequestHash(cake)
	if err != nil {
		return shop.Cake{}, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return shop.Cake{}, fmt.Errorf("starting cake creation: %w", err)
	}
	defer rollbackShop(tx)
	lockKey := "CREATE_CAKE:" + actorID.String() + ":" + key.String()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, lockKey); err != nil {
		return shop.Cake{}, fmt.Errorf("locking cake creation key: %w", err)
	}
	var previousHash string
	var response []byte
	err = tx.QueryRow(ctx, `SELECT request_hash, response FROM shop_idempotency_results
		WHERE actor_id = $1 AND operation = 'CREATE_CAKE' AND idempotency_key = $2`, actorID, key).
		Scan(&previousHash, &response)
	if err == nil {
		if previousHash != requestHash {
			return shop.Cake{}, shop.ErrIdempotencyConflict
		}
		var previous shop.Cake
		if err := json.Unmarshal(response, &previous); err != nil {
			return shop.Cake{}, fmt.Errorf("decoding cake creation result: %w", err)
		}
		return previous, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return shop.Cake{}, fmt.Errorf("looking up cake creation key: %w", err)
	}
	if err := cake.Validate(); err != nil {
		return shop.Cake{}, err
	}
	cake.ID = uuid.New()
	cake.NameEn, cake.NameRu = strings.TrimSpace(cake.NameEn), strings.TrimSpace(cake.NameRu)
	if cake.Tags == nil {
		cake.Tags = []string{}
	}
	created, err := insertShopCake(ctx, tx, cake)
	if err != nil {
		return shop.Cake{}, fmt.Errorf("creating shop cake: %w", err)
	}
	response, err = json.Marshal(created)
	if err != nil {
		return shop.Cake{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO shop_idempotency_results
		(actor_id, operation, idempotency_key, request_hash, response)
		VALUES ($1, 'CREATE_CAKE', $2, $3, $4)`, actorID, key, requestHash, response)
	if err != nil {
		return shop.Cake{}, fmt.Errorf("saving cake creation result: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return shop.Cake{}, fmt.Errorf("committing cake creation: %w", err)
	}
	return created, nil
}
