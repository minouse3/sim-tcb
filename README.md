# Sistem Informasi Manajemen (MIS) & Decision Support System (DSS) Pendataan Stok Barang

**Toko Alat-Alat Listrik Cahaya Baru**

A web-based Management Information System (MIS) and Decision Support System (DSS) for retail electrical and electronics inventory tracking, multi-attribute search without mandatory SKU codes, quick stock updates, and automated restock recommendations.

---

## Documentation Index

| Document | Scope |
| :--- | :--- |
| [docs/PRD.md](docs/PRD.md) | Business context, PIECES problem mapping, scope boundaries, use cases (`UC-01` to `UC-10`), DSS rules, report specifications, and acceptance criteria |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | 2-container Docker topology, Go package layout, password-only single-account auth, HTTP/HTMX route contracts, and PDF/Excel export pipelines |
| [docs/DATABASE.md](docs/DATABASE.md) | Authoritative PostgreSQL 3NF schema (7 core tables + `sessions`), integrity constraints, `pg_trgm` search indexes, and electrical seed data |
| [docs/DESIGN.md](docs/DESIGN.md) | Visual system, verified WCAG AA color palette, typography, responsive layout, component patterns, and specifications for all 8 screens and print outputs |
| [docs/ROADMAP.md](docs/ROADMAP.md) | Phased implementation milestones and per-phase verification checklist |
| [docs/TASKS.md](docs/TASKS.md) | 4-member team task breakdown, package ownership, and parallel sync gates |
| [AGENTS.md](AGENTS.md) | Repository conventions, privacy policy, and verification commands |

---

## Core System Characteristics

- **Single-actor workflow:** Built for one Store Owner (`Pemilik Toko`) who handles both daily operations and purchasing decisions. See [docs/PRD.md](docs/PRD.md#2-business-context-and-actor).
- **No mandatory SKU codes:** Multi-attribute search across item name, category, brand, and technical specifications (wattage, voltage, cable dimensions, MCB amperage). See [docs/DATABASE.md](docs/DATABASE.md#4-indexing-and-search-strategy).
- **No daily POS/cashier module:** Inventory counts and latest purchase prices are updated directly through a Quick Update modal during physical shelf checks or restock receiving, with automatic audit logging. See [docs/PRD.md](docs/PRD.md#4-scope-and-explicit-non-goals).
- **Rule-based DSS restock engine:** Dynamic status classification (`Habis`, `Menipis`, `Aman`) and suggested purchase quantities (`MAX(stok_target - stok_terkini, 1)`) mapped to three procurement channels (`Sales Pemasok`, `Grosir/Distributor`, `Marketplace`). See [docs/PRD.md](docs/PRD.md#6-dss-business-rules).
- **Structured reporting:** Exportable Current Stock List (PDF/Excel), DSS Restock Shopping List (PDF), and Category Stock & Capital Valuation Recap (PDF/Excel). See [docs/PRD.md](docs/PRD.md#7-reporting-specifications).

---

## Technology Stack

| Layer | Technology | Reference |
| :--- | :--- | :--- |
| Runtime & Backend | Go (1.23+), `go-chi/chi/v5` | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md#2-go-application-layout) |
| Containers | Docker & Docker Compose (`app` + `db`) | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md#1-container-and-runtime-topology) |
| Database | PostgreSQL 16 (`postgres:16-alpine`), `pgx/v5`, `sqlc`, `goose` | [docs/DATABASE.md](docs/DATABASE.md) |
| UI Rendering | `templ`, HTMX, Alpine.js, Tailwind CSS, Phosphor Icons (MIT) | [docs/DESIGN.md](docs/DESIGN.md) |
| Auth & Sessions | Password-only login, `argon2id`, `alexedwards/scs/v2` (`pgxstore`), `httprate` | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md#3-authentication-and-security-architecture) |
| Exports | `maroto/v2` (PDF), `excelize/v2` (Excel `.xlsx`) | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md#5-export-pipelines) |

---

## Docker-Only Workflow (Production and Development)

Docker and Docker Compose are the only required prerequisites on the host machine. No local installation of Go, `templ`, `sqlc`, or Tailwind CSS is needed.

### 1. Configure Environment

Create a `.env` file from `.env.example` for local Docker runs, or paste the same variables into Dokploy's **Environment** tab for production:

```env
APP_PORT=8080
APP_ENV=production
POSTGRES_DB=sim_tcb
POSTGRES_USER=sim_tcb
POSTGRES_PASSWORD=change_this_database_password
DATABASE_URL=postgres://sim_tcb:change_this_database_password@db:5432/sim_tcb?sslmode=disable
INITIAL_OWNER_PASSWORD=change_this_owner_password
SESSION_IDLE_HOURS=12
SESSION_LIFETIME_HOURS=24
COOKIE_SECURE=true
TRUST_PROXY=true
```

For local HTTP testing without HTTPS/Traefik, override `COOKIE_SECURE=false` and `TRUST_PROXY=false` (handled automatically in `docker-compose.dev.yml`). `INITIAL_OWNER_PASSWORD` is only used on first boot when the `pengguna` table has no rows; subsequent password changes happen inside the web app.

### 2. Production Deployment on Self-Hosted Dokploy (`docker-compose.yml`)

`docker-compose.yml` is Dokploy-ready out of the box (no `container_name`, no conflicting host port bindings, internal-only PostgreSQL, named `pgdata` volume, and `/healthz` healthcheck):

1. In Dokploy, create a new **Compose** service pointing to this repository (`docker-compose.yml`).
2. Add the environment variables above in the **Environment** tab (keeping `COOKIE_SECURE=true` and `TRUST_PROXY=true`).
3. Under the **Domains** tab, add your domain pointing to service `app` on container port `8080` and enable HTTPS. Dokploy's Traefik proxy handles TLS and network routing automatically.
4. Click **Deploy**. Embedded `goose` migrations run automatically on startup.
5. Optional: load sample electrical items via the Dokploy terminal or SSH:

```bash
docker compose exec app /app/server --seed
```

To run the production build locally without Dokploy/Traefik, use `docker-compose.dev.yml` or expose port `8080` via a local override file.

### 3. Development Mode (`docker-compose.dev.yml`)

Uses the `dev` target in `Dockerfile` (with Go, `air`, `templ`, `sqlc`, and Tailwind CSS CLI pre-installed), maps `http://localhost:8080`, and bind-mounts the workspace for live reload:

```bash
# Start development stack with live reload
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build

# Regenerate templ templates, sqlc queries, and Tailwind CSS inside Docker
docker compose -f docker-compose.yml -f docker-compose.dev.yml exec app sh -c "templ generate && sqlc generate && tailwindcss -i web/src/input.css -o web/static/css/app.css"

# Run full test suite inside Docker
docker compose -f docker-compose.yml -f docker-compose.dev.yml run --rm app go test -race ./...
```

---

## Database Backup and Restore

Regular backups protect inventory and purchase-price records from hardware failure:

```bash
# Create a timestamped SQL dump
docker compose exec -T db pg_dump -U sim_tcb -d sim_tcb > backup_$(date +%Y%m%d_%H%M%S).sql

# Restore from a SQL dump
docker compose exec -T db psql -U sim_tcb -d sim_tcb < backup_file.sql
```
