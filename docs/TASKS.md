# Team Task Allocation (4 Members)

**Product:** Sistem Informasi Manajemen (MIS) & Decision Support System (DSS) Pendataan Stok Barang  
**Organization:** Toko Alat-Alat Listrik Cahaya Baru  
**Related Documents:** [README.md](../README.md) | [PRD.md](PRD.md) | [ARCHITECTURE.md](ARCHITECTURE.md) | [DATABASE.md](DATABASE.md) | [DESIGN.md](DESIGN.md) | [ROADMAP.md](ROADMAP.md) | [AGENTS.md](../AGENTS.md)

---

## 1. Role Ownership Overview

Work is balanced evenly (~25% per member) along isolated vertical package boundaries to prevent merge conflicts and enable parallel execution after the Phase 1 foundation merges.

| Member | Primary Area | Use Cases Owned | Core Packages & Files |
| :--- | :--- | :--- | :--- |
| **Member 1** | Platform, Docker, Database Schema, Auth & Dashboard | `UC-01`, `UC-02`, Infra | `Dockerfile`, `docker-compose*.yml`, `.air.toml`, `cmd/server/`, `internal/config/`, `internal/db/` (migrations, migrate, seed), `internal/db/queries/dashboard.sql`, `internal/auth/`, `internal/service/dashboard_service.go`, `internal/handler/{auth,dashboard}_handler.go`, `internal/handler/router.go`, `internal/ui/layout/`, `internal/ui/pages/{login,password_modal,dashboard}.templ`, `web/src/input.css`, `web/static/js/` |
| **Member 2** | Core Inventory, Multi-Attribute Search, Quick Update & History | `UC-03` (Items), `UC-04`, `UC-07`, `UC-08`, `UC-09` | `internal/domain/status.go`, `internal/db/queries/{barang,riwayat}.sql`, `internal/service/item_service.go`, `internal/handler/item_handler.go`, `internal/ui/pages/items.templ`, Item Create/Edit modal, Quick Update modal, Stock & Price History drawer |
| **Member 3** | Categories & Suppliers Master + DSS Restock Engine & Plan Lifecycle | `UC-03` (Master), `UC-05`, `UC-10` | `internal/domain/format.go`, `internal/db/queries/{kategori,pemasok,restock}.sql`, `internal/service/{master,restock}_service.go`, `internal/handler/{master,restock}_handler.go`, `internal/ui/pages/{master,restock,restock_plans}.templ`, Receiving modal |
| **Member 4** | Shared UI Components, Reporting Hub, PDF/Excel Exports & QA | `UC-06`, UI/QA | `internal/db/queries/report.sql`, `internal/service/report_service.go`, `internal/handler/report_handler.go`, `internal/ui/components/`, `internal/ui/pages/reports.templ`, `internal/export/` (`maroto/v2`, `excelize/v2`) |

---

## 2. Parallel Execution Timeline and Sync Gates

```text
Phase 1 (Foundation)    : Member 1 builds Docker, DB migrations, Auth, Layout shell, seed
                          Member 2 writes domain/status.go + barang/riwayat SQL queries
                          Member 3 writes domain/format.go + kategori/pemasok/restock SQL queries
                          Member 4 builds shared UI components + PDF/Excel export templates
                          --> [Sync Gate A: Merge foundation to main]

Phases 2-4 (Parallel)   : Member 1 builds /dasbor (Screen 2), security/auth tests, router wiring
                          Member 2 builds /barang (Screen 3), pg_trgm search, Quick Update, History
                          Member 3 builds /master (Screen 7), /restock (Screen 4), plans & Receiving (Screen 5)
                          Member 4 builds /laporan (Screen 6) and wires Report 1 & Report 3 exports
                          --> [Sync Gate B: All core features merged and wired]

Phase 5 (Integration)   : Member 4 wires live saved Restock Plans to Report 2 PDF & verifies all 5 exports
                          Members 1-3 complete transactional integration tests and edge-case fixes
                          --> [Sync Gate C: Full feature freeze]

Phase 6 (Hardening/UAT) : Member 4 leads responsive/WCAG AA/keyboard/UAT audit across all 8 screens
                          Member 1 runs production Docker build and pg_dump/psql backup-restore check
                          Members 2-3 resolve any UAT findings in inventory, master, and restock flows
```

---

## 3. Detailed Task Breakdown per Member

### Member 1: Platform, Docker, Database Schema, Auth & Dashboard

#### Phase 1 (Blocker for Sync Gate A)
- [x] Initialize Go module (`go.mod`), `sqlc.yaml`, `.env.example`, and `.air.toml`.
- [x] Author multi-target `Dockerfile` (`dev` target with Go, `air`, `templ`, `sqlc`, Tailwind CLI; `prod` target on `alpine:3.21` with `tzdata` set to `Asia/Jakarta`).
- [x] Author Dokploy-compatible production `docker-compose.yml` (no `container_name`, `expose: ["8080"]`, internal-only `postgres:16-alpine`, named `pgdata` volume, healthchecks) and `docker-compose.dev.yml` (port `8080`, bind-mount, live reload). See [ARCHITECTURE.md](ARCHITECTURE.md#1-container-and-runtime-topology).
- [x] Create `internal/db/migrations/00001_init_schema.sql` matching [DATABASE.md](DATABASE.md#3-initial-sql-migration-blueprint) and embedded `goose` runner (`internal/db/migrate.go`).
- [x] Implement `internal/config/config.go` (`DATABASE_URL`, `INITIAL_OWNER_PASSWORD`, `SESSION_IDLE_HOURS`, `SESSION_LIFETIME_HOURS`, `COOKIE_SECURE`, `TRUST_PROXY`).
- [x] Implement `internal/auth/`:
  - `password.go`: `argon2id` PHC hashing (`64MB`, `3` iterations, `2` parallelism, `16B` salt, `32B` key) and constant-time verification.
  - `session.go`: `alexedwards/scs/v2` with `pgxstore` and cookie flags (`HttpOnly`, `SameSite=Lax`, configurable `Secure`).
  - `middleware.go`: `RequireAuth` (full redirect + `HX-Redirect`), CSRF origin protection, `chi` `RealIP` (when `TRUST_PROXY=true`), and `go-chi/httprate` on `POST /login` (5 attempts per 15 min per IP).
- [x] Implement `EnsureOwnerAccount` first-boot seeding, `--reset-password` CLI flag, and optional idempotent electrical sample dataset (`--seed`) per [DATABASE.md](DATABASE.md#6-seed-data-plan-optional-devdemo-fixture).
- [x] Vendor local `htmx.min.js` and `alpine.min.js` in `web/static/js/`, configure `web/src/input.css` with WCAG AA tokens, `cursor: pointer` base layer, and `:focus-visible` outlines from [DESIGN.md](DESIGN.md#2-color-system-wcag-aa-verified).
- [x] Build `internal/ui/layout/` (HTML shell, fixed desktop sidebar, mobile slide-over drawer with `Escape` close, toast container), Screen 1 (`/login`), Screen 8 (`/pengaturan/sandi` modal), `/logout`, and `/healthz`.

#### Phases 2 to 6 (`UC-02` & Hardening)
- [x] Write `internal/db/queries/dashboard.sql` and implement `internal/service/dashboard_service.go` (live KPI counts, latest `diperbarui_pada`, top 10 priority critical items sorted by urgency).
- [x] Build `internal/handler/dashboard_handler.go` and Screen 2 (`/dasbor`) using Member 4's KPI and DSS Alert Banner components, with inline `Ubah Stok` linking to Member 2's Quick Update modal.
- [x] Maintain `internal/handler/router.go` and security headers middleware (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `CSP`).
- [x] Write unit and HTTP tests for `argon2id`, session lifecycle, rate-limit `429` response, CSRF rejection, password change persistence, and dashboard KPI accuracy.
- [x] Verify production `docker compose build` + startup and test `pg_dump` / `psql` backup-restore cycle in Phase 6.

---

### Member 2: Core Inventory, Multi-Attribute Search, Quick Update & History

#### Phase 1 (Parallel Prep)
- [x] Implement `internal/domain/status.go`: pure dynamic status logic (`Habis`, `Menipis`, `Aman`) and threshold validation (`stok_terkini >= 0`, `stok_minimum >= 0`, `stok_target >= stok_minimum`) with unit tests covering all edge cases (`stok_minimum = 0`, `stok_terkini = 0`, boundary equality).
- [x] Draft `sqlc` queries in `internal/db/queries/barang.sql` (multi-attribute token search over `pg_trgm`, category/status filters, sorting, pagination, soft delete) and `internal/db/queries/riwayat.sql`.

#### Phase 2 (`UC-03` Items, `UC-07`, `UC-08`)
- [x] Implement `internal/service/item_service.go` (Item CRUD, multi-attribute search across `nama_barang`, `merek`, `spesifikasi_teknis`, and `nama_kategori`, soft delete, price margin warning flag when `harga_jual < harga_beli`).
- [x] Build `internal/handler/item_handler.go` and Screen 3 (`/barang`): live HTMX search toolbar (`250ms` debounce), category/status/sort controls, Create/Edit item modal (including mandatory `stok_minimum` and `stok_target`), desktop table, and mobile stacked card reflow.

#### Phase 3 (`UC-04`, `UC-09`)
- [x] Implement transactional `ItemService.QuickUpdate` (`SELECT ... FOR UPDATE` on `barang`, update `stok_terkini` and optional `harga_beli`, insert audit record into `riwayat_pembaruan_stok`, commit).
- [x] Build Quick Update modal (`GET/POST /barang/{id}/ubah-stok`) with 44x44px `-`/`+` step buttons, `jenis_pembaruan` selector (`Pengecekan Fisik`, `Penerimaan Restock`, `Koreksi Manual`), and optional `Harga Beli Terbaru (Rp)` field.
- [x] Build per-item Stock & Price History drawer (`GET /barang/{id}/riwayat`) displaying WIB timestamps, update type badge, `stok_sebelum -> stok_sesudah`, and historical purchase prices.
- [x] Write integration tests verifying atomic stock updates, audit log accuracy, soft-delete referential safety, and multi-attribute search performance/accuracy.

The PostgreSQL integration test creates a temporary database using the credentials in `TEST_DATABASE_URL`. Run it against a local development PostgreSQL instance with permission to create databases.

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml run --rm app sh -c 'TEST_DATABASE_URL="$DATABASE_URL" go test -race ./internal/service -run TestItemServicePostgres'
```

For a 10,000-item search benchmark, use the same Compose command with `go test ./internal/service -run "^$" -bench BenchmarkItemSearchPostgres -benchtime=30x` after setting `TEST_DATABASE_URL`.

---

### Member 3: Categories & Suppliers Master + DSS Restock Engine & Plan Lifecycle

#### Phase 1 (Parallel Prep)
- [x] Implement `internal/domain/format.go`: Indonesian Rupiah formatter (`Rp 24.000` using integer/exact decimal math, never `float64`), WIB (`Asia/Jakarta`) date formatting, and restock document number generator (`RST-YYYYMMDD-XX`), with unit tests.
- [x] Implement pure DSS calculation helpers in `internal/domain/` (`SuggestedOrderQty = MAX(stok_target - stok_terkini, 1)`, line subtotal, plan total, channel resolution `Campuran` vs. single channel) with unit tests.
- [x] Draft `sqlc` queries in `internal/db/queries/kategori.sql`, `pemasok.sql`, and `restock.sql`.

#### Phase 2 (`UC-03` Master Data)
- [x] Implement `internal/service/master_service.go` (Categories & Suppliers CRUD, unique category check, soft-delete guard rejecting deactivation of categories that still have active items).
- [x] Build `internal/handler/master_handler.go` and Screen 7 (`/master`: tabbed `Kategori` and `Pemasok` CRUD with modals, channel filter, and HTMX table swaps).

#### Phase 4 (`UC-05`, `UC-10`)
- [x] Implement `internal/service/restock_service.go`:
  - `ListRecommendations`: query active items where `stok_terkini <= stok_minimum`, sorted `Habis` first, then lowest stock ratio.
  - `CreatePlan`: transactional creation of `rencana_restock` + `detail_rencana_restock`; re-fetches authoritative `stok_terkini` and `harga_beli` from DB and computes `subtotal_estimasi` and `estimasi_total_biaya` server-side.
  - `TransitionToOrdered` & `DeleteDraft`: allow `Draf -> Dipesan` and deleting `Draf` plans only.
  - `ReceivePlan`: transactional receiving with `SELECT ... FOR UPDATE` on `rencana_restock` (blocks duplicate receiving if already `Selesai`), locks each `barang`, increments `stok_terkini`, updates `harga_beli` when modified, inserts `Penerimaan Restock` records in `riwayat_pembaruan_stok`, and marks plan `Selesai`.
- [x] Build `internal/handler/restock_handler.go` covering `/restock`, `/restock/rencana`, `/restock/rencana/{id}`, status transitions, and receiving endpoints.
- [x] Build Screen 4 (`/restock`): checklist table with select-all, editable `Jumlah Beli`, per-item supplier/channel selector, live subtotal/total preview (via HTMX OOB under strict CSP), `Simpan Draf`, `Simpan & Pesan`, and `Buat Daftar Belanja (PDF)` actions.
- [x] Build Screen 5 (`/restock/rencana` and `/restock/rencana/{id}`): status filter tabs (`Semua`, `Draf`, `Dipesan`, `Selesai`), plan detail view, and Receiving Confirmation modal (`GET/POST /restock/rencana/{id}/terima`).
- [x] Write integration tests covering category soft-delete guards, plan snapshots, double-receive prevention, stock increments, and `Penerimaan Restock` audit logging.

Run the Member 3 PostgreSQL integration tests inside Docker with:

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml run --rm app sh -c 'TEST_DATABASE_URL="$DATABASE_URL" go test -race ./internal/service -run TestMasterServicePostgres && TEST_DATABASE_URL="$DATABASE_URL" go test -race ./internal/service -run TestRestockServicePostgres'
```

---

### Member 4: Shared UI Components, Reporting Hub, PDF/Excel Exports & QA

#### Phase 1 (Parallel Prep)
- [ ] Build reusable `internal/ui/components/` matching [DESIGN.md](DESIGN.md#5-reusable-component-specifications):
  - Status badges (`Aman`, `Menipis`, `Habis`, `Draf`, `Dipesan`, `Selesai`, channel badges)
  - KPI stat card component (`tabular-nums`)
  - Conditional DSS Alert Banner
  - Standardized Empty, Loading (`hx-indicator`), and Error state components
  - Modal and slide-over Drawer wrapper components (`Escape` to close, focus return)
- [ ] Draft `sqlc` queries in `internal/db/queries/report.sql`.
- [ ] Build `internal/export/pdf_common.go` shared store header (`TOKO ALAT-ALAT LISTRIK CAHAYA BARU`), WIB print metadata, pagination footer, and `Mengetahui, Pemilik Toko` signature block.

#### Phases 3 to 5 (`UC-06`)
- [ ] Implement `internal/service/report_service.go` for all 3 datasets defined in [PRD.md](PRD.md#7-reporting-specifications).
- [ ] Build `internal/handler/report_handler.go` and Screen 6 (`/laporan`: 3 tabs for `Laporan Stok Terkini`, `Daftar Belanja Restock`, `Rekap Nilai per Kategori`, live preview tables, and download actions).
- [ ] Implement `internal/export/` PDF generators (`maroto/v2`):
  - `pdf_stock.go`: Report 1 (Current Stock List).
  - `pdf_restock.go`: Report 2 (DSS Restock Shopping List with document number, total box, and channel notes).
  - `pdf_recap.go`: Report 3 (Category Stock & Capital Valuation Recap).
- [ ] Implement `internal/export/excel.go` (`excelize/v2`) for Report 1 and Report 3 with native numeric cells, `"Rp "#,##0` formatting, frozen header rows, and working `SUM` formulas.
- [ ] Write export unit tests validating non-empty PDF signatures (`%PDF`) and readable `.xlsx` workbooks with verified cell values and totals.

#### Phase 6 (Cross-Team QA Lead)
- [ ] Lead browser audit across desktop (`1280px+`), tablet (`768px`), and mobile (`375px`) viewports for all 8 screens: zero horizontal overflow, 44x44px tap targets, keyboard Tab order, Escape modal/drawer close, WCAG AA contrast, and zero console errors.
- [ ] Verify empty, loading, and error states across every screen and run all 8 UAT Acceptance Criteria in [PRD.md](PRD.md#9-uat-acceptance-criteria).

---

## 4. Team Collaboration Rules

- **Branching:** Create short-lived feature branches from `main` (`feat/m1-auth`, `feat/m2-quick-update`, `feat/m3-restock-plan`, `feat/m4-pdf-export`) and merge via pull request.
- **Generated code sync:** Whenever modifying `.sql` queries, `.templ` files, or `web/src/input.css`, run the full Docker verification command in [AGENTS.md](../AGENTS.md#6-verification-commands) before opening a PR.
- **Shared contract changes:** Any change to `00001_init_schema.sql`, `internal/domain/`, or `internal/handler/router.go` must be coordinated across members and reflected in [DATABASE.md](DATABASE.md) or [ARCHITECTURE.md](ARCHITECTURE.md) in the same commit.
- **CRUD Notifications & Confirmations:** Mutating CRUD endpoints (`POST`/`PUT`/`DELETE` for items, Quick Update, categories, suppliers, restock plans) report the outcome via `handler.TriggerSuccess` or `handler.TriggerError`. Inventory validation errors (HTTP 422) appear inline and receive focus. Destructive actions (soft delete, draft delete, sign out, password change) must use an accessible confirmation dialog.
- **Privacy check:** Before every PR merge, confirm zero personal names, personal addresses, phone numbers, or identification numbers exist in code, seed fixtures, tests, or PDF/Excel templates.
