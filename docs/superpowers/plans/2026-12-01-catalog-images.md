# Catalog Photographs Implementation Plan

> **For agentic workers:** Execute inline with superpowers:executing-plans and verify each task before continuing.

**Goal:** Populate the running bakery catalog with all 20 cake photographs, retain complete product data, and make the result reproducible with the seed command.

**Architecture:** Reuse the matching photos already present in the Android project. Bundle those files with the Go seed binary, install them in the shared uploads directory, and fill missing image URLs on known seed IDs without overwriting existing product edits, photos, stock, or soft deletions.

**Tech Stack:** Go embed, filesystem, pgx/PostgreSQL 16, Docker Compose.

## Task 1: Verify product data and photos

- [x] Add failing tests in `internal/bootstrap/catalog_test.go` requiring nonempty bilingual names/descriptions, categories, prices, stable IDs, valid photo URLs and decodable JPEG/PNG assets for all 20 cakes.
- [x] Copy matching Android `drawable/cake_*` photos into `internal/bootstrap/images/` under stable UUID filenames; set the matching imageUrl in `internal/bootstrap/catalog.json`.
- [x] Run `go test ./internal/bootstrap` and confirm all catalog assets are valid, within upload limits, and uniquely mapped to cakes.

## Task 2: Reproducible installation and safe backfill

- [x] Test writing images into a new directory, idempotent reruns, and preservation of an existing different file.
- [x] Implement `bootstrap.WriteCatalogImages(directory)` and call it in `cmd/seed/main.go` before seeding rows. Use `UPLOADS_DIR`, default `./uploads`.
- [x] Add an isolated PostgreSQL integration test for filling blank image URLs while preserving changed stock/name/flags, existing custom images and deleted cards.
- [x] Update `ShopRepository.SeedCakes` to fill only empty photo URLs on live seed IDs.
- [x] Mount the existing uploads volume into the Compose seed service and document the new behavior in `docs/SHOP_API.md` and `README.md`.

## Task 3: Verify and populate running service

- [x] Run unit and integration tests with the race detector, `go vet ./...`, `go build ./...` and Compose validation.
- [x] Build the shared image once with `docker compose build api`; run `docker compose run --rm --no-deps seed`.
- [x] Verify all 20 returned imageUrl values resolve to the matching image bytes through the running HTTP API; verify details and catalog health.
- [x] Run seed again and confirm that no duplicate cakes/images appear and existing product values stay unchanged.
- [x] Complete an independent review and report the populated catalog.
