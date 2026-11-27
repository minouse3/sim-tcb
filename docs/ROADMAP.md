# Implementation Roadmap

**Product:** Sistem Informasi Manajemen (MIS) & Decision Support System (DSS) Pendataan Stok Barang  
**Organization:** Toko Alat-Alat Listrik Cahaya Baru  
**Related Documents:** [README.md](../README.md) | [PRD.md](PRD.md) | [ARCHITECTURE.md](ARCHITECTURE.md) | [DATABASE.md](DATABASE.md) | [DESIGN.md](DESIGN.md) | [TASKS.md](TASKS.md) | [AGENTS.md](../AGENTS.md)

---

## Overview

Implementation is structured into 6 sequential phases. Each phase produces a runnable, verified slice of the system before moving to the next phase.

| Phase | Milestone | Primary Coverage |
| :--- | :--- | :--- |
| **Phase 1** | Project Scaffold, Docker, Migrations, and Password-Only Auth | Infrastructure, `UC-01` |
| **Phase 2** | Categories, Suppliers, Item Master, and Multi-Attribute Search | `UC-03`, `UC-07`, `UC-08` |
| **Phase 3** | Quick Update, Audit History Drawer, and Summary Dashboard | `UC-02`, `UC-04`, `UC-09` |
| **Phase 4** | DSS Restock Recommendations and Plan Lifecycle (including Receiving) | `UC-05`, `UC-10` |
| **Phase 5** | Reporting Hub, PDF (`maroto/v2`), and Excel (`excelize/v2`) Exports | `UC-06` |
| **Phase 6** | Security Hardening, Responsive/Accessibility Audit, and UAT Sign-Off | All NFRs & UAT Criteria |

---

## Phase 1: Project Scaffold, Docker, Migrations, and Auth

### Deliverables
- Initialize `go.mod`, `sqlc.yaml`, `.env.example`, `.air.toml`, multi-target `Dockerfile` (`dev` + `prod`), Dokploy-compatible `docker-compose.yml` (no `container_name`, no host port bindings, `expose: ["8080"]`, `TRUST_PROXY`/`COOKIE_SECURE` support, healthchecks, named `pgdata` volume), and `docker-compose.dev.yml` (development port mapping, bind-mount, live reload, codegen tools).
- Create `internal/db/migrations/00001_init_schema.sql` matching [DATABASE.md](DATABASE.md#3-initial-sql-migration-blueprint) and embedded `goose` runner.
- Implement `internal/auth`: `argon2id` password hashing, `EnsureOwnerAccount` first-boot seeding, `alexedwards/scs/v2` (`pgxstore`), `RequireAuth`, CSRF protection, and `POST /login` rate limiting ([ARCHITECTURE.md](ARCHITECTURE.md#3-authentication-and-security-architecture)).
- Vendor local `htmx.min.js` and `alpine.min.js` in `web/static/js/`, configure Tailwind CSS with verified tokens from [DESIGN.md](DESIGN.md#2-color-system-wcag-aa-verified).
- Build base responsive layout shell (desktop sidebar + mobile drawer + toast container), `/login` screen, `/logout`, `/pengaturan/sandi` modal, and `/healthz`.

### Verification Gate
- `docker compose up -d --build` starts both containers with zero errors and passes `/healthz`.
- Unauthenticated visit to `/dasbor` redirects to `/login`.
- Valid password signs in; invalid password displays error; 6th failed attempt within 15 minutes returns HTTP 429.
- Changing password via `/pengaturan/sandi` persists across `docker compose restart app`.

---

## Phase 2: Categories, Suppliers, Item Master, and No-SKU Search

### Deliverables
- Write `sqlc` queries for `kategori`, `pemasok`, and `barang` (including multi-attribute `ILIKE` token search over `pg_trgm` index, category/status filters, and sorting).
- Implement `MasterService` and `ItemService` with validation (`stok_terkini >= 0`, `stok_minimum >= 0`, `stok_target >= stok_minimum`, non-negative prices, soft-delete protection for categories with active items).
- Build Screen 7 (`/master`: tabbed Categories & Suppliers CRUD) and Screen 3 (`/barang`: multi-attribute search toolbar, responsive table/cards, Create/Edit item modal, soft-delete action).
- Implement optional idempotent seed command (`--seed`) with realistic electrical categories, generic suppliers, and sample items ([DATABASE.md](DATABASE.md#6-seed-data-plan-optional-devdemo-fixture)).

### Verification Gate
- Unit tests verify dynamic status calculation (`Habis`, `Menipis`, `Aman`) and threshold validation edge cases.
- Creating, editing, and soft-deleting categories, suppliers, and items persist cleanly.
- Deactivating a category with active items is blocked with a clear Bahasa Indonesia message.
- Searching by partial name, brand, wattage, cable dimension, or amperage filters live via HTMX with zero full-page reload.

---

## Phase 3: Quick Update, Audit History, and Summary Dashboard

### Deliverables
- Implement transactional `ItemService.QuickUpdate` (`SELECT ... FOR UPDATE` + update `barang` + insert `riwayat_pembaruan_stok`).
- Build Quick Update modal (`GET/POST /barang/{id}/ubah-stok`) with 44px `-`/`+` step buttons, update type selector, and optional latest purchase price input.
- Build per-item Stock & Price History drawer (`GET /barang/{id}/riwayat`).
- Implement `DashboardService` and Screen 2 (`/dasbor`): live KPI cards, conditional DSS Alert Banner, and top-priority critical items table with inline `Ubah Stok`.

### Verification Gate
- Updating stock via Quick Update atomically updates `barang.stok_terkini`, `barang.diperbarui_pada`, optional `barang.harga_beli`, and appends an accurate `stok_sebelum -> stok_sesudah` entry in `riwayat_pembaruan_stok`.
- Dashboard KPI counts and critical alert banner update accurately immediately after stock crosses above or below `stok_minimum` or hits `0`.
- History drawer displays accurate WIB timestamps and recorded purchase prices.

---

## Phase 4: DSS Restock Recommendations and Plan Lifecycle

### Deliverables
- Implement `RestockService` covering:
  - Dynamic DSS candidate query (`is_active = TRUE AND stok_terkini <= stok_minimum`, ordered `Habis` first, then lowest ratio).
  - Suggested order calculation `MAX(stok_target - stok_terkini, 1)`.
  - Transactional plan creation (`rencana_restock` + `detail_rencana_restock`) with unique daily document numbering (`RST-YYYYMMDD-XX`) and server-recomputed totals.
  - Status transitions (`Draf -> Dipesan`, delete `Draf`).
  - Transactional Restock Receiving (`Dipesan -> Selesai`) with row locking, stock increments, optional price updates, and `Penerimaan Restock` audit log entries.
- Build Screen 4 (`/restock`) with Alpine.js live subtotal/total updates, item checkboxes, editable quantities, and per-item supplier/channel pickers.
- Build Screen 5 (`/restock/rencana` and `/restock/rencana/{id}`) including the Receiving Confirmation modal.

### Verification Gate
- Unit tests verify `MAX(stok_target - stok_terkini, 1)`, subtotal/total math, and channel resolution (`Campuran` vs. single channel).
- Selecting items, adjusting quantities, and saving creates accurate snapshots in `rencana_restock` and `detail_rencana_restock`.
- Receiving a plan increments `barang.stok_terkini`, updates `harga_beli` when modified, logs `Penerimaan Restock`, transitions plan to `Selesai`, and prevents duplicate receiving on resubmit.

---

## Phase 5: Reporting Hub, PDF, and Excel Exports

### Deliverables
- Implement `ReportService` for the 3 datasets defined in [PRD.md](PRD.md#7-reporting-specifications).
- Build Screen 6 (`/laporan`) with 3 tabs (`Laporan Stok Terkini`, `Daftar Belanja Restock`, `Rekap Nilai per Kategori`) and live preview tables.
- Implement `internal/export` PDF generators (`maroto/v2`):
  - `pdf_stock.go`: Laporan Daftar Stok Barang Terkini
  - `pdf_restock.go`: Laporan Rekomendasi Belanja Ulang (DSS) with document number, total bar, channel summary, and `Pemilik Toko` signature block
  - `pdf_recap.go`: Laporan Rekapitulasi & Estimasi Nilai Inventaris per Kategori
- Implement `internal/export/excel.go` (`excelize/v2`) for Current Stock and Category Valuation `.xlsx` exports with native numeric cells and `Rp` formatting.

### Verification Gate
- All 3 PDF reports open cleanly in PDF viewers, paginate cleanly on multi-page datasets, match on-screen totals, and contain zero personal names or identification numbers.
- Both `.xlsx` exports open cleanly in Excel/LibreOffice with valid numeric cells and working `SUM` formulas.

---

## Phase 6: Hardening, Accessibility Audit, and UAT Sign-Off

### Deliverables
- Run full test suite (`go test -race ./...`) and `go vet ./...` inside the Docker `dev` container, and verify clean build and startup of the production `docker-compose.yml` stack.
- Verify all 8 screens across desktop (`1280px`), tablet (`768px`), and mobile (`375px`) viewports: zero horizontal overflow, 44x44px touch targets, Escape-to-close modals/drawers, logical Tab order, visible focus rings, and zero console errors.
- Verify empty, loading, and error states on every data screen (empty DB run + filtered zero-match run).
- Test backup (`pg_dump`) and restore (`psql`) cycle against Docker volume.
- Complete all 8 UAT Acceptance Criteria in [PRD.md](PRD.md#9-uat-acceptance-criteria).
