# Android QA backend fixes — implementation plan

**Goal:** implement F01/F04/F05/G01 and deliver `docs/ANDROID_QA_FIXES_CONTRACT.md`.

**Architecture:** extend existing shop ports/domain/pgx transactions. Persist cake creation receipts by actor, operation and UUID; keep original response snapshots. Persist customer-bound quotes for 15 minutes, calculate using BuildOrder, and compare the complete effective item snapshot and monetary breakdown under checkout locks. Look up successful idempotent orders before validating quote expiry or pickup date. Preserve legacy request hashing and free-text historical dates. Store nullable sale_unit without guessing historical values.

**Environment:** work in the supplied checkout; preserve pre-existing changes (baseline archive outside the repository). All DB tests create disposable databases on a separate PostgreSQL 16 container. Do not start the main API, apply migrations to its DB, change Android, or commit the mixed working tree.

- [ ] Add HTTP regressions for cake repeats/conflicts/concurrency, date errors, quote binding/expiry/price changes/stock, snapshots, and legacy retries. Run them before implementation and capture actual failures.
- [ ] Add domain date validation and sale units, plus focused deterministic tests. RFC3339 with explicit offset (including Z), Moscow hours [open,close), strictly future. Keep static validation separate from time validation.
- [ ] Add additive Goose migrations: cake receipts; nullable order-item units; quotes and nullable order quote reference. Verify old dates, accounts, orders and hashes survive migration.
- [ ] Implement transactional cake receipts with operation-scoped advisory locking and immutable response JSON. Keep ADMIN middleware.
- [ ] Implement quote persistence with a consistent snapshot, no stock updates, and shared BuildOrder pricing. Confirm only matching, live, own quotes and recheck stock/time/prices under existing sorted row locks. Preserve successful historical retries with omitted quoteId.
- [ ] Update existing contract tests to the confirmed quote flow, preserving assertions for existing operations and cancellation. Run isolated PostgreSQL regressions.
- [ ] Write final Android fixes contract and update SHOP_API.md, API_CONTRACT.md and OpenAPI with exact fields, statuses/codes, retries and deployment order.
- [ ] Run `go test -race ./...`, isolated `go test -race -tags=integration ./...`, `go vet ./...`, `go build ./...`, OpenAPI validation and diff/whitespace checks. Review only task changes against baseline; report verified results and limits. Stop/remove only the disposable test container.
