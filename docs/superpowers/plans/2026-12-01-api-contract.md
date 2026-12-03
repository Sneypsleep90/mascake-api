# API Contract Implementation Plan

> **For agentic workers:** Execute with superpowers:executing-plans, checking each task against the attached consumer contracts.

**Goal:** Make all 26 operations in the supplied OpenAPI usable and verified on the existing Go backend.

**Architecture:** Keep the existing Chi routes, application ports, shop domain and PostgreSQL repositories. Correct request validation at the HTTP boundary and image validation before storage. Exercise actual services and SQL through HTTP integration tests against an isolated database.

**Tech Stack:** Go 1.26, net/http/httptest, Chi, pgx, Goose, PostgreSQL.

## Scope and design

The requested design is defined by `/Users/magomedbersanov/Downloads/API_CONTRACT.md` and `openapi.json`. All named routes already exist in the working tree. Preserve existing marketplace routes and in-progress changes. Implement only the declared contract; the proposed quote, refresh, payments and push extensions have no agreed API in this task.

## Task 1: Version the consumer contract

- [x] Copy the supplied Markdown to `docs/API_CONTRACT.md` and JSON to `docs/api/openapi.json`.
- [x] Link both from `README.md`; preserve supplied content and distinguish the contract from operational setup in `docs/SHOP_API.md`.

## Task 2: Reproduce and correct contract gaps

Files: `internal/adapters/inbound/http/auth_handler.go`, `shop_handler.go`, `image_handler.go`, new `shop_requests.go` and request tests; `internal/domain/shop/settings.go` and tests.

- [x] Add failing HTTP tests: reject `null`, null properties, server-owned cake `id`, omitted required settings and checkout fields; preserve omitted optional fields and explicit false/zero patches.
- [x] Run `go test ./internal/adapters/inbound/http ./internal/domain/shop` and confirm failures identify the actual gaps.
- [x] Decode one non-null JSON object, reject null property values, check explicitly required fields, and use a cake write DTO without a client ID.
- [x] Reject noncanonical business hours and corrupted image payloads after checking dimensions.
- [x] Repeat focused tests and check valid requests, exact conflict messages and error statuses.

## Task 3: Verify the full API with PostgreSQL

Files: `internal/adapters/inbound/http/contract_integration_test.go`, domain calculation tests, test run instructions in `docs/SHOP_API.md`.

- [x] Add integration tests behind `//go:build integration`. Create a separate database on `TEST_DATABASE_URL`, apply embedded migrations and remove that database on cleanup.
- [x] Exercise all 26 operations with real JWT, bcrypt, repositories and temporary upload files.
- [x] Assert server pricing (4950/743/300/4507), private order access, filters/pagination, unchanged snapshots, aggregate counts and all delivery/pickup transitions.
- [x] Assert repeated/concurrent checkout never double-spends stock, separate keys never oversell and cancellation restores stock only once while preserving availability/deletion.
- [x] Fix any reproduced SQL/runtime defects with regression tests.

## Task 4: Final verification

- [x] Run `gofmt` on touched Go files, `go vet ./...`, `go test -race ./...`, `go test -race -tags=integration ./...` with the isolated database, and `go build ./...`.
- [x] Lint the copied OpenAPI and inspect the final patch, preserving pre-existing work.
- [x] Request an independent code review and address actionable findings.
- [x] Report actual changes and verification results; leave commits/deployment to the user.
