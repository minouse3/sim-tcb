# System Architecture

**Product:** Sistem Informasi Manajemen (MIS) & Decision Support System (DSS) Pendataan Stok Barang  
**Organization:** Toko Alat-Alat Listrik Cahaya Baru  
**Related Documents:** [README.md](../README.md) | [PRD.md](PRD.md) | [DATABASE.md](DATABASE.md) | [DESIGN.md](DESIGN.md) | [ROADMAP.md](ROADMAP.md) | [TASKS.md](TASKS.md) | [AGENTS.md](../AGENTS.md)

---

## 1. Container and Runtime Topology

The system runs as a 2-container Docker Compose stack with no separate frontend server, message broker, or headless browser dependency.

```text
+-------------------------------------------------------------------+
|  Browser (Desktop Counter PC / Mobile Phone on Store Wi-Fi)       |
+---------------------------------+---------------------------------+
                                  | HTTP / HTTPS (HTML + HTMX)
                                  v
+-------------------------------------------------------------------+
|  Container 1: app (Alpine / Distroless, ~25-35 MB)                |
|  Single compiled Go binary (`cmd/server`)                         |
|  - Embedded static assets (`web/static`: Tailwind CSS, HTMX,      |
|    Alpine.js) via `//go:embed`                                    |
|  - Embedded `goose` SQL migrations                                |
|  - `chi` router + middleware (SCS session, CSRF, rate limiter)    |
|  - `templ` server-rendered views & HTMX partials                  |
|  - `maroto/v2` PDF generator & `excelize/v2` Excel generator      |
+---------------------------------+---------------------------------+
                                  | TCP 5432 (`pgxpool` over internal
                                  | Docker network)
                                  v
+-------------------------------------------------------------------+
|  Container 2: db (`postgres:16-alpine`)                           |
|  - Extensions: `pg_trgm`                                          |
|  - 7 domain tables + `sessions` table                             |
|  - Named persistent volume (`pgdata`)                             |
+-------------------------------------------------------------------+
```

### Dokploy-Compatible Production Compose (`docker-compose.yml`)
`docker-compose.yml` is structured for direct deployment on self-hosted **Dokploy** (as well as standalone Docker hosts):

- **No hardcoded `container_name`:** Allows Dokploy to manage container naming and zero-conflict redeployments across projects and isolated networks.
- **No host `ports:` bindings in production:** `app` uses `expose: ["8080"]` and `db` remains private on the internal Compose network. Dokploy's **Domains** UI automatically attaches Traefik routing labels and HTTPS (Let's Encrypt) to `app` on port `8080` (compatible with Dokploy's default Isolated Deployments, or manual `dokploy-network` attachment when preferred).
- **Environment-driven configuration:** All credentials and runtime settings use `${VAR}` interpolation populated from Dokploy's **Environment** tab (no committed `.env` file required).
- **Named persistent volume:** PostgreSQL stores data in a named volume (`pgdata`) rather than relative host bind mounts.
- **Healthchecks and restart policy:** Both `db` (`pg_isready`) and `app` (`GET /healthz`) define Docker healthchecks with `restart: unless-stopped` and `depends_on: db: condition: service_healthy`.
- **Reverse-proxy awareness (`TRUST_PROXY=true`):** Enables `chi`'s `RealIP` middleware so `POST /login` rate limiting and access logs use the real client IP forwarded by Dokploy's Traefik proxy, paired with `COOKIE_SECURE=true` behind HTTPS.

For local Docker development, `docker-compose.dev.yml` layers on top of `docker-compose.yml` to publish `${APP_PORT:-8080}:8080`, bind-mount the workspace, switch `Dockerfile` to `target: dev`, and default `COOKIE_SECURE=false` and `TRUST_PROXY=false`.

### Multi-Target Dockerfile Pipeline (Development and Production)
Both development and production run inside Docker via a single multi-stage `Dockerfile`:

1. **Stage 1 (`dev` target):** Based on `golang:1.23-alpine` with `templ`, `sqlc`, `air`, and standalone Tailwind CSS CLI installed. Used by `docker-compose.dev.yml` with the project workspace bind-mounted at `/workspace` for live reload, code generation, and running `go test -race ./...` without requiring any host toolchain.
2. **Stage 2 (`assets`):** Compiles `web/src/input.css` into minified `web/static/css/app.css` (scanning `internal/ui/**/*.templ`). Local vendored copies of `htmx.min.js` and `alpine.min.js` live in `web/static/js/` so the app works reliably even on an offline store LAN without external CDN dependencies.
3. **Stage 3 (`builder`):** Runs `templ generate`, verifies compilation, and builds a statically linked Go binary (`CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/server ./cmd/server`).
4. **Stage 4 (`prod` target, default):** Minimal `alpine:3.21` (with `ca-certificates` and `tzdata` set to `Asia/Jakarta` for accurate WIB timestamps on reports and audit logs) copying only `/out/server` and running as a non-root user. Used by `docker-compose.yml`.

---

## 2. Go Application Layout

```text
sim-tcb/
├── cmd/
│   └── server/
│       └── main.go                  # Config loading, DB pool, migrations, bootstrap, graceful HTTP shutdown
├── internal/
│   ├── config/
│   │   └── config.go                # Typed environment config with safe defaults
│   ├── auth/
│   │   ├── password.go              # argon2id hashing and constant-time verification
│   │   ├── session.go               # alexedwards/scs/v2 + pgxstore setup
│   │   └── middleware.go            # RequireAuth, login rate limit, CSRF protection
│   ├── db/
│   │   ├── migrations/              # Embedded goose SQL migrations (see DATABASE.md)
│   │   ├── queries/                 # Hand-written SQL files for sqlc
│   │   ├── sqlc/                    # Generated type-safe query package (do not hand-edit)
│   │   ├── migrate.go               # Embedded migration runner
│   │   └── seed.go                  # First-boot owner bootstrap + optional electrical demo seed
│   ├── domain/
│   │   ├── status.go                # Dynamic DSS status (Habis, Menipis, Aman)
│   │   ├── dss.go                   # Suggested qty formula, exact subtotals/totals, channel resolution
│   │   └── format.go                # Rupiah formatting (`Rp 24.000`), WIB date helpers, doc numbers
│   ├── service/
│   │   ├── auth_service.go          # Login verification, change password
│   │   ├── dashboard_service.go     # KPI aggregation and critical priority list
│   │   ├── item_service.go          # Master CRUD, multi-attribute search, atomic Quick Update + audit log
│   │   ├── master_service.go        # Category and Supplier CRUD + soft-delete guards
│   │   ├── restock_service.go       # DSS recommendations, plan creation, lifecycle, atomic receiving
│   │   └── report_service.go        # Current Stock, Restock List, and Category Valuation datasets
│   ├── export/
│   │   ├── pdf_stock.go             # maroto/v2: Laporan Daftar Stok Barang Terkini
│   │   ├── pdf_restock.go           # maroto/v2: Laporan Rekomendasi Belanja Ulang (DSS)
│   │   ├── pdf_recap.go             # maroto/v2: Laporan Rekapitulasi & Nilai Inventaris per Kategori
│   │   └── excel.go                 # excelize/v2: Current Stock & Category Valuation .xlsx exports
│   ├── handler/
│   │   ├── router.go                # chi route registration and middleware chain
│   │   ├── auth_handler.go          # /login, /logout, /pengaturan/sandi
│   │   ├── dashboard_handler.go     # /dasbor
│   │   ├── item_handler.go          # /barang, quick-update modal, history drawer
│   │   ├── restock_handler.go       # /restock, /restock/rencana, receiving workflow
│   │   ├── report_handler.go        # /laporan, PDF/Excel download endpoints
│   │   ├── master_handler.go        # /master (Kategori & Pemasok CRUD)
│   │   └── response.go              # HTMX helpers (HX-Trigger toast, HX-Redirect, error rendering)
│   └── ui/
│       ├── layout/                  # Base HTML shell, sidebar, mobile drawer, toast container
│       ├── components/              # Reusable Phosphor icons (icons.templ), badges, KPI cards, modals, states
│       └── pages/                   # templ pages for all 8 screens (see DESIGN.md)
├── web/
│   ├── src/input.css                # Tailwind CSS source + base focus/cursor accessibility rules
│   ├── static/                      # Embedded static assets (compiled app.css, htmx.min.js, alpine.min.js)
│   └── embed.go                     # `//go:embed static/*`
├── docs/                            # Project documentation suite
├── Dockerfile                       # Multi-target Docker build (`dev` and `prod`)
├── docker-compose.yml               # Production stack (`app` prod target + `postgres:16-alpine`)
├── docker-compose.dev.yml           # Development override (`app` dev target, bind mount, live reload)
├── .air.toml                        # Live-reload config inside Docker dev container
├── sqlc.yaml
├── .env.example
└── go.mod
```

### Architectural Boundaries
- **Handlers** never execute raw SQL or business calculations; they parse HTTP parameters, invoke `internal/service`, and render `templ` components or stream PDF/Excel bytes.
- **Services** own validation, dynamic DSS computation (`internal/domain`), and PostgreSQL transactions (`pgx.Tx`).
- **Domain** holds pure, unit-testable functions with zero database or HTTP dependencies.
- **UI (`templ`)** receives typed view models from handlers and contains no business queries.

---

## 3. Authentication and Security Architecture

The system implements **password-only single-account authentication** (`UC-01`) while preserving full foreign-key compatibility with the `pengguna` table in [DATABASE.md](DATABASE.md#21-pengguna).

### 3.1 Single-Owner Bootstrap and Credential Storage
1. On server startup, after migrations succeed, `db.EnsureOwnerAccount` checks `SELECT COUNT(*) FROM pengguna`.
2. If zero rows exist, it hashes `INITIAL_OWNER_PASSWORD` (minimum 8 characters required) using **`argon2id`** (`memory=64MB, iterations=3, parallelism=2, salt=16 bytes, keyLen=32 bytes`, encoded in standard PHC string format) and inserts the single owner record (`username = 'owner'`, `nama_lengkap = 'Pemilik Toko'`, `peran = 'Pemilik Toko'`).
3. On subsequent boots, `INITIAL_OWNER_PASSWORD` is ignored so password updates performed inside the app persist across container restarts.
4. For password recovery if locked out, a dedicated CLI flag (`docker compose exec app /app/server --reset-password`) updates the owner hash interactively or from an explicit operator command.

### 3.2 Login and Session Flow
- `GET /login` renders a clean password-only form (no username field).
- `POST /login` fetches the single active row in `pengguna` and performs constant-time `argon2id` verification.
- On success, `scs.RenewToken(ctx)` rotates the session ID to prevent session fixation, stores `owner_id` in the PostgreSQL-backed `sessions` table, and redirects to `/dasbor`.
- Session cookie attributes: `HttpOnly = true`, `SameSite = Lax`, `Path = /`, `Secure = config.CookieSecure`.
- Default session timeouts: `IdleTimeout = 12h`, `Lifetime = 24h` (configurable via env).

### 3.3 Security Guardrails
| Control | Implementation |
| :--- | :--- |
| **Brute-Force Protection** | `go-chi/httprate` on `POST /login`: max 5 requests per 15 minutes per client IP (respecting `X-Forwarded-For` / `X-Real-IP` via `chi` `RealIP` when `TRUST_PROXY=true` behind Dokploy Traefik), returning HTTP 429 with clear Bahasa Indonesia cooldown message (`Terlalu banyak percobaan masuk. Coba lagi dalam beberapa menit.`). |
| **CSRF Protection** | Standard origin/fetch-metadata verification (`http.CrossOriginProtection` or matching `Origin`/`Sec-Fetch-Site` check) on all non-GET/HEAD/OPTIONS routes. |
| **SQL Injection Prevention** | 100% parameterized queries generated by `sqlc` over `pgx/v5`. |
| **XSS Prevention** | `templ` auto-escapes all interpolated HTML and attribute values by default; strict `Content-Security-Policy` header permitting only `'self'` scripts/styles (with Alpine CSP build or explicit safe policy). |
| **Security Headers** | `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: same-origin` via router middleware. |
| **In-App Password Change** | `POST /pengaturan/sandi` requires the current password, verifies it, validates new password length (>= 8 chars) and confirmation match, updates `pengguna.password_hash`, and renews the session token. |

---

## 4. HTTP and HTMX Route Contracts

All routes except `/login`, `/static/*`, and `/healthz` are protected by `RequireAuth` middleware (unauthenticated full requests redirect `302` to `/login`; unauthenticated HTMX requests return `HX-Redirect: /login`).

### 4.1 System and Authentication Routes (`UC-01`)
| Method | Path | Mode | Purpose |
| :--- | :--- | :--- | :--- |
| `GET` | `/healthz` | JSON/Text | Docker healthcheck (`200 OK` after DB ping) |
| `GET` | `/static/*` | Asset | Embedded CSS/JS served with cache headers |
| `GET` | `/` | Redirect | Redirects to `/dasbor` (or `/login` if unauthenticated) |
| `GET` | `/login` | Full Page | Password-only login screen |
| `POST` | `/login` | Form / HTMX | Verifies password, starts session, redirects to `/dasbor` |
| `POST` | `/logout` | Form | Destroys session and redirects to `/login` |
| `GET` | `/pengaturan/sandi` | Modal / Page | Change password dialog |
| `POST` | `/pengaturan/sandi` | HTMX / Form | Validates current password and updates owner hash |

### 4.2 Dashboard Routes (`UC-02`)
| Method | Path | Mode | Purpose |
| :--- | :--- | :--- | :--- |
| `GET` | `/dasbor` | Full Page | KPI cards, DSS warning banner (if critical > 0), and top critical items table |

### 4.3 Stock Data, Search, Quick Update, and History Routes (`UC-03`, `UC-04`, `UC-07`, `UC-08`, `UC-09`)
| Method | Path | Mode | Purpose |
| :--- | :--- | :--- | :--- |
| `GET` | `/barang` | Full / HTMX | Multi-attribute search (`q`), filters (`kategori`, `status`), sort (`sort=stok_asc\|nama_asc\|terbaru`), pagination (`page`). Returns the results fragment when `HX-Target: barang-table-container` is present. Full-page history restores load the whole page. |
| `GET` | `/barang/tambah` | HTMX Modal / Page | Renders the create-item form |
| `POST` | `/barang` | HTMX / Form | Creates an item with `stok_minimum` and `stok_target`, refreshes the list, and triggers a toast |
| `GET` | `/barang/{id}/ubah` | HTMX Modal / Page | Renders the edit-item form |
| `PUT` | `/barang/{id}` | HTMX | Updates item attributes and refreshes the results. Edits to stock or purchase price also create a `Koreksi Manual` history entry. |
| `POST` | `/barang/{id}/ubah` | Form | Native form equivalent of `PUT /barang/{id}` |
| `GET` | `/barang/{id}/nonaktifkan` | HTMX Modal / Page | Opens the deactivation confirmation |
| `DELETE` | `/barang/{id}` | HTMX | Soft-deletes the item (`is_active = false`) and refreshes the results |
| `POST` | `/barang/{id}/nonaktifkan` | Form | Native form equivalent of `DELETE /barang/{id}` |
| `GET` | `/barang/{id}/ubah-stok` | HTMX Modal / Page | Renders the Quick Update form with the current stock, update type, and optional purchase price |
| `POST` | `/barang/{id}/ubah-stok` | HTMX / Form | Updates stock and writes history atomically, then refreshes the inventory results or returns to the dashboard |
| `GET` | `/barang/{id}/riwayat` | HTMX Drawer / Page | Shows stock and purchase price history newest first, including for inactive items |

Item actions accept a `kembali` return URL for `/barang` with its list filters or `/dasbor`. Native submissions redirect after success. Inventory HTMX submissions refresh the results in place, and a Quick Update opened from the dashboard reloads `/dasbor` so its KPIs reflect the write. Item price fields accept Indonesian thousands grouping and a decimal comma. Inventory validation errors (HTTP 422) are shown inline with focus on the error message.

### 4.4 DSS Restock Recommendations and Plan Lifecycle Routes (`UC-05`, `UC-10`)
| Method | Path | Mode | Purpose |
| :--- | :--- | :--- | :--- |
| `GET` | `/restock` | Full / HTMX | Live DSS recommendation list (`stok_terkini <= stok_minimum`) with channel filter |
| `POST` | `/restock/pratinjau` | HTMX OOB | Recomputes selected line subtotals, total cost, and resolved channel live |
| `POST` | `/restock/pilih-semua` | HTMX | Toggles select-all / clear-all checkboxes while keeping edited quantities and suppliers |
| `POST` | `/restock/rencana` | Form / HTMX | Creates `rencana_restock` + `detail_rencana_restock` with server-recomputed subtotals and total; supports `action=simpan_draf`, `action=simpan_dipesan`, or `action=simpan_dan_pdf` |
| `GET` | `/restock/rencana` | Full / HTMX | Lists saved restock plans filtered by status (`Semua`, `Draf`, `Dipesan`, `Selesai`) |
| `GET` | `/restock/rencana/{id}` | Full Page | Restock plan detail view with status actions and PDF download |
| `POST` | `/restock/rencana/{id}/status` | HTMX / Form | Transitions `Draf -> Dipesan` (`action=tandai_dipesan`) or deletes a `Draf` (`action=hapus_draf`) |
| `GET` | `/restock/rencana/{id}/hapus` | HTMX Modal / Page | Opens confirmation dialog before deleting a `Draf` restock plan |
| `DELETE` | `/restock/rencana/{id}` | HTMX | Deletes a `Draf` restock plan and redirects to `/restock/rencana` |
| `GET` | `/restock/rencana/{id}/terima` | HTMX Modal / Page | Opens Restock Receiving confirmation form (editable received qty & updated `harga_beli` per item) |
| `POST` | `/restock/rencana/{id}/terima` | HTMX / Form | Atomically receives goods: updates `barang.stok_terkini` & `harga_beli`, logs `Penerimaan Restock` in `riwayat_pembaruan_stok`, sets plan status `Selesai` |

### 4.5 Reporting and Export Routes (`UC-06`)
| Method | Path | Mode | Purpose |
| :--- | :--- | :--- | :--- |
| `GET` | `/laporan` | Full / HTMX | Tabbed reports hub (`tab=stok\|restock\|rekap`) with filters matching [PRD.md](PRD.md#7-reporting-specifications) |
| `GET` | `/laporan/stok/pdf` | File (`application/pdf`) | Downloads Report 1: Laporan Daftar Stok Barang Terkini |
| `GET` | `/laporan/stok/excel` | File (`.xlsx`) | Downloads Report 1 in Excel format |
| `GET` | `/laporan/restock/{id}/pdf` | File (`application/pdf`) | Downloads Report 2: Laporan Rekomendasi Belanja Ulang (DSS) for a saved plan (or `?live=1` for current critical snapshot) |
| `GET` | `/laporan/rekap/pdf` | File (`application/pdf`) | Downloads Report 3: Laporan Rekapitulasi & Estimasi Nilai Inventaris per Kategori |
| `GET` | `/laporan/rekap/excel` | File (`.xlsx`) | Downloads Report 3 in Excel format |

### 4.6 Categories and Suppliers Management Routes (`UC-03`)
| Method | Path | Mode | Purpose |
| :--- | :--- | :--- | :--- |
| `GET` | `/master` | Full / HTMX | Tabbed management page for `Kategori` and `Pemasok` |
| `GET` | `/master/kategori/tambah` | HTMX Modal / Page | Renders create-category form |
| `POST` | `/master/kategori` | HTMX / Form | Creates category (unique name check) |
| `GET` | `/master/kategori/{id}/ubah` | HTMX Modal / Page | Renders edit-category form |
| `PUT` | `/master/kategori/{id}` | HTMX | Updates category |
| `POST` | `/master/kategori/{id}/ubah` | Form | Native form equivalent of `PUT /master/kategori/{id}` |
| `GET` | `/master/kategori/{id}/nonaktifkan` | HTMX Modal / Page | Opens category deactivation confirmation |
| `DELETE` | `/master/kategori/{id}` | HTMX | Soft-deletes category (blocked with clear error if active items still reference it) |
| `POST` | `/master/kategori/{id}/nonaktifkan` | Form | Native form equivalent of `DELETE /master/kategori/{id}` |
| `GET` | `/master/pemasok/tambah` | HTMX Modal / Page | Renders create-supplier form |
| `POST` | `/master/pemasok` | HTMX / Form | Creates supplier (`nama_pemasok`, `jenis_jalur`, `kontak`, `alamat_tautan`) |
| `GET` | `/master/pemasok/{id}/ubah` | HTMX Modal / Page | Renders edit-supplier form |
| `PUT` | `/master/pemasok/{id}` | HTMX | Updates supplier |
| `POST` | `/master/pemasok/{id}/ubah` | Form | Native form equivalent of `PUT /master/pemasok/{id}` |
| `GET` | `/master/pemasok/{id}/nonaktifkan` | HTMX Modal / Page | Opens supplier deactivation confirmation |
| `DELETE` | `/master/pemasok/{id}` | HTMX | Soft-deletes supplier (`is_active = false`) |
| `POST` | `/master/pemasok/{id}/nonaktifkan` | Form | Native form equivalent of `DELETE /master/pemasok/{id}` |

---

## 5. Export Pipelines

### 5.1 PDF Generation (`maroto/v2`)
- **Paper & Margins:** A4 portrait (`210mm x 297mm`), 12mm left/right/top/bottom margins.
- **Shared Header Component (`internal/export/pdf_common.go`):**
  - Store Name: `TOKO ALAT-ALAT LISTRIK CAHAYA BARU` (bold 14pt navy `#162436`)
  - Report Title (bold 11pt)
  - Two-column metadata bar: Print Date (`DD MMM YYYY HH:mm WIB`), Active Filter, Printed By (`Pemilik Toko`), and Document Number (`RST-YYYYMMDD-XX` for restock lists).
- **Body & Totals:** Striped table rows, right-aligned tabular numeric columns (`Rp` formatted with Indonesian dot thousands separator), bold total highlight bar.
- **Footer:** Channel summary notes (for Report 2), page numbering (`Halaman X dari Y`), and right-aligned approval block (`Mengetahui, Pemilik Toko`).
- **Streaming:** Generated into an in-memory `bytes.Buffer` and written with `Content-Disposition: attachment; filename="..."` (or `inline` when `?preview=1`).

### 5.2 Excel Generation (`excelize/v2`)
- Creates structured `.xlsx` workbooks with:
  - Title rows (`Toko Alat-Alat Listrik Cahaya Baru`, report name, generation timestamp in WIB).
  - Styled header row (navy fill `#162436`, white bold text, frozen top header panes).
  - Native Excel numeric cells (never text strings for prices/stocks) using Indonesian Rupiah number format (`"Rp "#,##0`) so the Store Owner can run Excel formulas directly.
  - Auto-calculated column widths and `SUM` formula row at the bottom.

---

## 6. Transactional Integrity and Concurrency

All multi-step database writes execute inside `pgxpool.BeginTx` with `defer tx.Rollback(ctx)`:

1. **Quick Update (`ItemService.QuickUpdate`):**
   - `SELECT ... FOR UPDATE` on `barang` to capture exact `stok_sebelum`.
   - `UPDATE barang SET stok_terkini = $1, harga_beli = COALESCE($2, harga_beli), diperbarui_pada = clock_timestamp()`.
   - `INSERT INTO riwayat_pembaruan_stok` with `stok_sebelum`, `stok_sesudah`, `jenis_pembaruan`, `harga_beli_terbaru`, `id_pengguna`.
   - Commit.
   - Item-form edits to stock or purchase price also write a `Koreksi Manual` entry in the same transaction. The history entry records the effective purchase price, including when Quick Update leaves it unchanged.
2. **Create Restock Plan (`RestockService.CreatePlan`):**
   - Re-fetch every selected `barang` from DB to read authoritative `stok_terkini` and `harga_beli` (preventing stale client prices).
   - Compute `subtotal_estimasi` per line and `estimasi_total_biaya` server-side.
   - Insert `rencana_restock` header and all `detail_rencana_restock` rows inside one transaction.
3. **Receive Restock Plan (`RestockService.ReceivePlan`):**
   - Lock `rencana_restock` (`SELECT ... FOR UPDATE`) and verify `status_rencana != 'Selesai'` to prevent double-receiving.
   - For each received item with `qty_diterima > 0`: lock `barang`, increment `stok_terkini += qty_diterima`, update `harga_beli` if supplied, and insert `Penerimaan Restock` row in `riwayat_pembaruan_stok`.
   - Update `rencana_restock.status_rencana = 'Selesai'`.
   - Commit.

---

## 7. Observability and Error Handling

- **Structured Logging:** Standard library `log/slog` writing JSON logs to stdout (request method, path, status, latency, error details without sensitive fields).
- **Graceful Shutdown:** Handles `SIGINT`/`SIGTERM`, drains active HTTP requests (10s timeout), and closes `pgxpool` cleanly.
- **User-Facing Errors & CRUD Notifications:** Domain errors map to clear Bahasa Indonesia messages rendered inline on forms (with HTMX `htmx:beforeSwap` configured to swap `422`/`400` validation responses) or via popup toast notifications (`HX-Trigger-After-Settle: {"showToast": ...}` via `handler.TriggerSuccess` / `handler.TriggerError`), never exposing raw SQL or Go stack traces to the browser. Mutating actions (password change, item/category/supplier CRUD, Quick Update, restock plan creation/receiving) emit a success or error toast, with inline feedback for inventory validation responses.
