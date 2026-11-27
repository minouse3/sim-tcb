# Product Requirements Document (PRD)

**Product:** Sistem Informasi Manajemen (MIS) & Decision Support System (DSS) Pendataan Stok Barang  
**Organization:** Toko Alat-Alat Listrik Cahaya Baru  
**Related Documents:** [README.md](../README.md) | [ARCHITECTURE.md](ARCHITECTURE.md) | [DATABASE.md](DATABASE.md) | [DESIGN.md](DESIGN.md) | [ROADMAP.md](ROADMAP.md) | [TASKS.md](TASKS.md) | [AGENTS.md](../AGENTS.md)

---

## 1. Executive Summary

Toko Alat-Alat Listrik Cahaya Baru operates as a retail electrical and electronics supply store carrying hundreds of technical product variants, including LED lamps (5W to 18W), electrical cables (2x1.5 mm to 3x2.5 mm), switches and outlets, Miniature Circuit Breakers (2A to 10A) and panels, conduit pipes, electrical tape, and basic hand tools.

Inventory tracking previously relied on paper notebooks and manual shelf inspection. This web application integrates a Management Information System (MIS) for structured inventory tracking and reporting with a Decision Support System (DSS) that flags critical stock and calculates reorder recommendations automatically.

---

## 2. Business Context and Actor

| Attribute | Specification |
| :--- | :--- |
| **Business Name** | Toko Alat-Alat Listrik Cahaya Baru |
| **Business Type** | Retail electrical components and household/technical electronics |
| **Operating Hours** | Monday to Sunday, 09:30 to 21:00 WIB |
| **Organizational Structure** | Single-actor operation |
| **Primary User (`Pemilik Toko`)** | Combines operational duties (shelf checks, stock updates, price lookup, receiving supplier deliveries) and management duties (setting purchase/selling prices, defining minimum and target stock thresholds, evaluating inventory capital, approving restock orders) |

---

## 3. Operational Problems Solved (PIECES Mapping)

| PIECES Dimension | Current Manual Bottleneck | System Solution |
| :--- | :--- | :--- |
| **Performance** | Slow shelf-by-shelf inspection and paper lookup across similar electrical specs | Instant multi-attribute search (`nama_barang`, `kategori`, `merek`, `spesifikasi_teknis`) and centralized KPI dashboard |
| **Information** | Unstructured item records, forgotten latest purchase prices, no clear safe vs. critical indicator | Centralized 3NF relational database, automated price history log (`riwayat_pembaruan_stok`), and dynamic status classification |
| **Economy** | Restock timing and order sizes based on guesswork, causing stockouts of fast-moving items or capital lockup from overstock | Automated Reorder Point evaluation (`stok_terkini <= stok_minimum`) and target-based order quantity recommendations with capital estimates |
| **Control** | Reactive restocking (discovered only after stock runs out) and fragile paper notebooks with no backup | Early-warning dashboard alerts, persistent audit log of all stock changes, and digital PDF/Excel exports plus database backup support |
| **Efficiency** | Solo Store Owner spends repetitive effort counting shelves instead of serving retail buyers | Single-screen summary dashboard and inline Quick Update modal without daily POS data-entry overhead |
| **Service** | Customer wait times during shelf checks and missed sales from unexpected stockouts | Fast stock and retail price lookup on desktop or mobile, plus proactive restock lists before stock hits zero |

---

## 4. Scope and Explicit Non-Goals

### In Scope
1. Single-account password-only authentication protecting wholesale purchase prices (`harga_beli`) and stock records.
2. Structured master data management for Categories (`kategori`), Suppliers (`pemasok`), and Items (`barang`) without mandatory SKU codes.
3. Multi-attribute search, category/status filtering, and lowest-stock sorting.
4. Direct Quick Update workflow for recording physical stock count changes, restock arrivals, manual corrections, and latest purchase price updates, with automatic history logging.
5. Automated DSS restock recommendation view with item selection, editable order quantities, procurement channel assignment (`Sales Pemasok`, `Grosir/Distributor`, `Marketplace`), and real-time cost estimation.
6. Restock plan lifecycle tracking (`Draf`, `Dipesan`, `Selesai`) including receiving an ordered plan to update inventory and audit logs atomically.
7. Three standardized outputs: Current Stock Report (PDF/Excel), DSS Restock Shopping List (PDF), and Category Stock & Capital Valuation Recap (PDF/Excel).

### Explicit Non-Goals
- **No Daily POS / Cashier Transaction Module:** Retail sales per customer receipt are intentionally excluded. Recording every low-value retail sale would slow down solo counter service. Inventory stays current through Quick Update during periodic shelf checks and restock receiving.
- **No Mandatory SKU / Barcode Scanning:** Electrical items are identified and searched by natural product attributes (name, category, brand, wattage, voltage, cable dimension, amperage).
- **No Automated Best-Seller Forecasting:** Because daily retail sales are not recorded, item velocity (`fast-moving` vs. `slow-moving`) is governed directly by the Store Owner's `stok_minimum` and `stok_target` settings.
- **No Multi-User Roles or Permissions:** Only one operational role (`Pemilik Toko`) exists.
- **No Wholesale-to-Retail Unit Conversion Engine:** Each item is tracked in one consistent storage/sales unit (`pcs`, `meter`, `roll`, `pack`, `batang`) using integer quantities (`INT`).
- **No Accounting / Tax / General Ledger Module:** Financial figures are limited to purchase prices, retail prices, restock cost estimates, and current inventory capital valuation.

---

## 5. Functional Requirements and Use Cases (`UC-01` to `UC-10`)

Every use case below maps to routes in [ARCHITECTURE.md](ARCHITECTURE.md#4-http-and-htmx-route-contracts), tables in [DATABASE.md](DATABASE.md), and screens in [DESIGN.md](DESIGN.md#6-screen-specifications-all-8-views).

| ID | Use Case | Module | Functional Requirement |
| :--- | :--- | :--- | :--- |
| **UC-01** | Login dan Autentikasi | Security / MIS | Single-account password-only sign-in verifying against `pengguna.password_hash`, with session persistence, brute-force rate limiting, logout, and in-app password change. |
| **UC-02** | Melihat Dasbor Ringkasan Stok | MIS | Display live KPI counts (Total Active Items, Safe, Low/Critical, Out of Stock), DSS warning banner when critical items > 0, and top-priority critical items sorted by urgency (`Habis` first, then lowest ratio to minimum). |
| **UC-03** | Mengelola Data Master Barang, Kategori, dan Pemasok | MIS | Create, edit, and deactivate (soft delete) items, categories, and suppliers. Item records capture name, category, optional primary supplier, brand, technical specs, unit, purchase price, retail price, current stock, minimum stock, and target stock. |
| **UC-04** | Memperbarui Stok Cepat (Quick Update) | MIS | Inline modal on each item row allowing direct update of `stok_terkini`, `jenis_pembaruan` (`Pengecekan Fisik`, `Penerimaan Restock`, `Koreksi Manual`), and optional updated `harga_beli` without leaving the stock list. |
| **UC-05** | Melihat Rekomendasi Restock Otomatis | DSS | Automatically list all active items where `stok_terkini <= stok_minimum`, ordered by severity (`Habis` before `Menipis`), showing current/min stock, suggested quantity, latest purchase price, estimated subtotal, and default supplier/channel. |
| **UC-06** | Mencetak dan Ekspor Laporan Stok / Belanja | MIS & DSS | Generate downloadable PDF and Excel (`.xlsx`) reports matching Section 7 formats. |
| **UC-07** | Pencarian Multi-Atribut | MIS | Extends `UC-03`: live search across `nama_barang`, `merek`, `spesifikasi_teknis`, and `nama_kategori` without SKU, combined with category filter, computed status filter (`Semua`, `Habis`, `Menipis`, `Aman`), and sorting (lowest stock, name, last updated). |
| **UC-08** | Mengatur Batas Minimum & Target Stok | DSS | Mandatory part of `UC-03`: every item defines `stok_minimum` (Reorder Point) and `stok_target` (`stok_target >= stok_minimum`) to drive automated status and order recommendations. |
| **UC-09** | Mencatat Riwayat Pembaruan Stok & Harga Beli | MIS | Automatic part of `UC-04` and restock receiving: atomically insert an audit record into `riwayat_pembaruan_stok` capturing `stok_sebelum`, `stok_sesudah`, `jenis_pembaruan`, `harga_beli_terbaru`, and timestamp. Viewable per item so past supplier prices are never lost. |
| **UC-10** | Menyusun Rencana & Jalur Belanja | DSS | Extends `UC-05`: select critical items via checkboxes, adjust purchase quantities, pick supplier/channel per item (`Sales Pemasok`, `Grosir/Distributor`, `Marketplace`), preview total estimated cost, save as a `rencana_restock` (`Draf` or `Dipesan`), export to PDF, and mark as `Selesai` (receiving goods into stock). |

---

## 6. DSS Business Rules

All status classifications and order suggestions are computed dynamically by `internal/service` (never stored as redundant columns on `barang`). See [DATABASE.md](DATABASE.md#5-integrity-constraints-and-business-rules) for storage constraints.

### 6.1 Stock Status Classification
For every active item (`is_active = true`):

| Priority | Status Label | Condition | Visual Signal |
| :--- | :--- | :--- | :--- |
| 1 (Highest) | **Habis** | `stok_terkini = 0` | Red badge + text `Habis` |
| 2 | **Menipis** | `0 < stok_terkini <= stok_minimum` | Amber badge + text `Menipis` |
| 3 | **Aman** | `stok_terkini > stok_minimum` | Green badge + text `Aman` |

*Edge case:* If an item has `stok_minimum = 0` and `stok_terkini = 0`, rule 1 takes precedence and the item is classified as `Habis`.

### 6.2 Suggested Restock Quantity
For every item in status `Habis` or `Menipis`:

```text
jumlah_disarankan = MAX(stok_target - stok_terkini, 1)
```

The Store Owner may edit `jumlah_disarankan` manually on the Restock Recommendations screen to align with wholesale packaging multiples or available capital.

### 6.3 Cost Estimation and Valuation Formulas
- **Restock Line Subtotal:** `subtotal_estimasi = jumlah_disarankan * harga_beli_acuan`
- **Restock Plan Total:** `estimasi_total_biaya = SUM(subtotal_estimasi)` across all line items in the plan
- **Category Capital Valuation:** `nilai_modal_kategori = SUM(stok_terkini * harga_beli)` for all active items in that category
- **Plan Procurement Channel (`rencana_restock.jalur_belanja`):** Automatically set to the common channel if all selected line items share one channel (`Sales Pemasok`, `Grosir/Distributor`, or `Marketplace`), or `Campuran` if items span multiple channels (overrideable by the Store Owner).

### 6.4 Restock Plan Lifecycle
1. **Draf:** Plan saved for review; editable and exportable to PDF.
2. **Dipesan:** Order placed with supplier/wholesaler/marketplace; locked from line-item deletion, ready for delivery receiving.
3. **Selesai:** Goods received. Completing a plan opens a receiving confirmation where the Store Owner confirms received quantities and any updated `harga_beli` per item; submitting atomically increments `barang.stok_terkini`, updates `barang.harga_beli` (if changed), writes `Penerimaan Restock` entries to `riwayat_pembaruan_stok`, and marks the plan `Selesai`.

---

## 7. Reporting Specifications

All printed/PDF reports display the store header **TOKO ALAT-ALAT LISTRIK CAHAYA BARU**, report title, print date, active filter summary, document number (for restock lists), itemized table, summary totals row, and role signature block (`Mengetahui, Pemilik Toko`). No personal names or identification numbers appear on any report.

| No | Report Name | Module | Formats | Columns / Content |
| :--- | :--- | :--- | :--- | :--- |
| 1 | **Laporan Daftar Stok Barang Terkini** | MIS (Operational) | PDF, Excel (`.xlsx`) | No, Nama Barang & Spesifikasi, Kategori, Merek, Satuan, Harga Beli, Harga Jual, Stok Terkini, Batas Minimum, Status Stok; supports active category/status filters |
| 2 | **Laporan Rekomendasi Belanja Ulang (Restock) - DSS** | DSS (Decision) | PDF (Print-ready) | Document No (`RST-YYYYMMDD-XX`), No, Nama Barang & Spesifikasi, Merek, Stok, Min, Saran Beli, Harga Beli Acuan, Estimasi Subtotal, Total Estimasi Belanja Restock, Catatan Jalur Belanja, Approval Block (`Pemilik Toko`) |
| 3 | **Laporan Rekapitulasi Stok dan Estimasi Nilai Inventaris per Kategori** | MIS (Management) | PDF, Excel (`.xlsx`) | Kategori Barang, Jumlah Item, Item Aman, Item Kritis (`Menipis` + `Habis`), Estimasi Nilai Modal (`SUM(stok_terkini * harga_beli)`), Grand Total Row |

---

## 8. Non-Functional Requirements

- **Usability:** Straightforward, self-explanatory interface usable by store operators of any age or technical proficiency without onboarding instructions or explanatory text blocks. See [DESIGN.md](DESIGN.md#1-design-principles-and-dials).
- **Responsiveness:** Full usability across desktop (counter PC), tablet, and smartphone (shelf checks) with zero horizontal overflow and minimum 44x44px touch targets. See [DESIGN.md](DESIGN.md#4-layout-shell-and-responsive-behavior).
- **Accessibility:** WCAG 2.1 AA contrast compliance across all text and controls, keyboard navigation, visible focus states, and non-color-only status indicators. See [DESIGN.md](DESIGN.md#7-accessibility-and-interaction-standards).
- **Data Integrity:** All multi-table writes (Quick Update + audit log, Restock Plan save, Restock Receiving) execute inside PostgreSQL transactions.
- **Security:** `argon2id` password hashing, rate-limited password-only login, server-side `HttpOnly` sessions, CSRF protection, and parameterized SQL queries via `sqlc`. See [ARCHITECTURE.md](ARCHITECTURE.md#3-authentication-and-security-architecture).
- **Deployment Portability:** Runs via a single `docker compose up -d` command with persistent PostgreSQL storage and straightforward SQL backup/restore.

---

## 9. UAT Acceptance Criteria

The release is accepted when all of the following pass end-to-end:

1. Unauthenticated requests to any app route redirect to `/login`; valid password grants access; invalid password returns an error and triggers rate limiting after repeated failures.
2. Dashboard KPI counts match database totals exactly and update immediately after any stock change.
3. Multi-attribute search returns matching items by partial name, brand, category, or technical specification (e.g., `12W`, `2x2.5`, `Schneider`) in under 200ms without SKU input.
4. Quick Update updates `barang.stok_terkini` (and optionally `harga_beli`), appends an exact before/after record to `riwayat_pembaruan_stok`, and refreshes status dynamically.
5. Every active item with `stok_terkini <= stok_minimum` appears on `/restock` with accurate `MAX(stok_target - stok_terkini, 1)` suggestions and live total calculation when quantities or selections change.
6. Saving a restock plan persists `rencana_restock` and `detail_rencana_restock` with server-verified totals, generates a valid print-ready PDF matching Report 2, and receiving the plan (`Selesai`) increments stock and logs `Penerimaan Restock`.
7. All 3 reports export cleanly as valid PDF and `.xlsx` files with accurate Indonesian Rupiah formatting and totals matching screen data.
8. Soft-deleting an item or category preserves all historical rows in `riwayat_pembaruan_stok` and `detail_rencana_restock`.
