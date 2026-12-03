# MAS_Cake Android API implementation plan

**Goal:** Provide a persistent HTTP API for the actual `StudioProjects/MAS_Cake` application and a ready-to-use Android integration prompt.

**Architecture:** Preserve the existing marketplace API. Add a bakery module under `/api/v1/shop`, reusing PostgreSQL, JWT, bcrypt and the existing hexagonal boundaries. Business data is server-owned; cart, favorites, recent searches and UI preferences remain local. An explicitly provisioned ADMIN manages the single bakery; public registration cannot create administrators.

**Contract:** Cake fields follow Android Models.kt (bilingual names/descriptions, category, integer RUB prices, tags, stock, promo, imageKey/imageUrl). Orders have server-generated numeric IDs, item snapshots, weight/quantity, delivery details, integer totals and millisecond timestamps. Statuses are NEW, PREPARING, OUT_FOR_DELIVERY, COMPLETED, CANCELLED. Existing marketplace statuses and UUID orders remain separate.

- [x] Implement supported weights, per-piece pricing, rounding, promo-only discounts, free-delivery threshold, combined stock demand, validation and status transitions. User explicitly requested no tests for now; do not create test files.
- [x] Implement shop domain types, validation, repository port and application service. Calculate prices exclusively from locked server data.
- [x] Add additive Goose migration: phone/ADMIN role, shop cakes/settings/orders, constraints, indexes, idempotency keys. Implement PostgreSQL repository with atomic checkout, deterministic row locking, idempotent retries and one-time stock restoration on cancellation.
- [x] Extend auth with phone and current-user profile. Keep email/password login (Android must require email, transmit password and use minimum 8 characters); provision ADMIN through a separate CLI.
- [x] Add HTTP routes for public catalog/settings, customer checkout/history/detail, admin cake CRUD/settings/orders/status/customers/analytics and validated image uploads. Require JWT/role at protected boundaries.
- [x] Add migration/admin/seed commands, catalog seed from the real Android catalog, Dockerfile and complete Compose startup with persistent images.
- [x] Check build and vet; manually verify an HTTP flow against isolated PostgreSQL. Do not write tests.
- [x] Document routes, request/response examples, startup commands and verification limits. Write `docs/ANDROID_INTEGRATION_PROMPT.md` with concrete instructions for the Android agent. Leave Android source unchanged as requested.

**Validation:** `go vet ./...`, `go build ./...`, manual HTTP requests, `docker compose config --quiet`. Docker runtime is only claimed tested if the daemon is available. No test files at the user's request.
