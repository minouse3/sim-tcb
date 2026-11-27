# Repository Guidelines and Conventions

**Project:** MIS & DSS Pendataan Stok Barang, **Toko Alat-Alat Listrik Cahaya Baru**

Related documents: [README.md](README.md) | [docs/PRD.md](docs/PRD.md) | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | [docs/DATABASE.md](docs/DATABASE.md) | [docs/DESIGN.md](docs/DESIGN.md) | [docs/ROADMAP.md](docs/ROADMAP.md) | [docs/TASKS.md](docs/TASKS.md)

---

## 1. Authoritative Document Hierarchy

When implementing features or resolving ambiguity, follow this source-of-truth order:

1. [docs/PRD.md](docs/PRD.md) defines scope, non-goals, use cases (`UC-01` to `UC-10`), DSS formulas, and report fields.
2. [docs/DATABASE.md](docs/DATABASE.md) defines table schemas, constraints, indexes, and transactional data rules.
3. [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) defines Go package boundaries, auth/session middleware, HTTP/HTMX routes, and export pipelines.
4. [docs/DESIGN.md](docs/DESIGN.md) defines visual tokens, typography, layout structure, accessibility rules, and UI copy standards.
5. [docs/ROADMAP.md](docs/ROADMAP.md) defines implementation order and phase verification gates.

Update the relevant document in the same commit whenever a schema column, route contract, or business rule changes.

---

## 2. Language and Privacy Policy

### Data and Privacy Policy
- Use only the company name **Toko Alat-Alat Listrik Cahaya Baru** and generic role labels (`Pemilik Toko` in UI/DB/exports, `Store Owner` in English docs).
- Do not commit personal names, personal addresses, personal phone numbers, or identification numbers in source code, migrations, seed fixtures, documentation, or generated PDF/Excel templates.
- Supplier records in seed fixtures must use generic business placeholders (e.g., `Distributor Listrik Utama`, `Toko Grosir Elektronik Jaya`, `Official Store Lampu`), never real personal contact information.

### Language Split
- **English:** Repository documentation (`README.md`, `AGENTS.md`, `docs/*.md`), Go identifiers, comments, error logs, and test names.
- **Bahasa Indonesia:** All end-user Web UI text, validation messages, flash notifications, database table/column/ENUM names (matching [docs/DATABASE.md](docs/DATABASE.md)), and PDF/Excel report headers and labels.

---

## 3. UI and Copywriting Discipline

Follow [docs/DESIGN.md](docs/DESIGN.md) strictly on every screen:

- **Direct, uncluttered interface:** Every heading, field label, column header, and button must be immediately clear to users of any age or technical background. Do not place explanatory paragraphs, tutorial boxes, helper banners, or marketing copy on application screens.
- **No decorative clutter:** Do not add decorative icons, emojis, eyebrow pills, glow effects, or non-functional buttons. Every element on screen must serve an operational task.
- **Verified contrast and keyboard access:** Use only the verified WCAG AA color tokens in [docs/DESIGN.md](docs/DESIGN.md#2-color-system-wcag-aa-verified). Keep native `<button>` and `<a href>` semantics, visible `:focus-visible` rings, `cursor: pointer` on enabled controls, Escape-to-close modals, and minimum 44x44px touch targets on mobile.
- **Honest states:** Every data view must render explicit empty, loading, and error states that state the condition and next action clearly. Never render fabricated numbers or filler rows.

---

## 4. Skill Routing

Load the relevant workspace skills in `.agents/skills/` based on the task:

| Task Type | Skills to Load |
| :--- | :--- |
| UI pages, components, and responsive layouts | Read [docs/DESIGN.md](docs/DESIGN.md) first, then `antislop`, `antislop-ui`, `antislop-human`, `antislop-layoutmobile`, `minimalist-ui` |
| UI copy and documentation prose | `antislop-copywriting`, `humanizer` |
| Business logic, DSS formulas, and bug fixes | `test-driven-development` |
| Auth, sessions, CSRF, and SQL queries | `security-audit` |
| Library integration (`pgx/v5`, `sqlc`, `templ`, `maroto/v2`, `excelize/v2`) | `source-driven-development` |
| Test failures or runtime errors | `debugging-and-error-recovery` |
| Refactoring and comment cleanup | `code-simplification`, `antislop-code` |
| Full file or module generation | `full-output-enforcement` |

---

## 5. Engineering Conventions

### Docker-First Environment
- Both development and production run exclusively inside Docker containers (`Dockerfile` multi-target `dev` and `prod` stages, `docker-compose.yml` for Dokploy-compatible production, `docker-compose.dev.yml` for development).
- Keep `docker-compose.yml` strictly compatible with self-hosted Dokploy: never add `container_name`, never bind host `ports:` in production (use `expose: ["8080"]` on `app` and keep `db` internal-only), use `${VAR}` environment variables, and use named volumes only (`pgdata`).
- Do not assume Go, `templ`, `sqlc`, or Tailwind CLI are installed on the host machine; execute generation, builds, and tests through the `dev` Docker container.

### Go Backend
- Keep handlers thin (`internal/handler`): parse input, validate, call `internal/service`, render `templ` component or write export stream.
- Keep business logic and database transactions inside `internal/service` (atomic Quick Update + audit log, DSS status and suggested quantity calculation, atomic Restock Plan creation and receiving).
- Never construct SQL strings by concatenation; all queries live in `internal/db/queries/*.sql` and are compiled via `sqlc`.
- Never store derived stock status (`Aman`, `Menipis`, `Habis`) in `barang`; compute it dynamically from `stok_terkini` and `stok_minimum`.
- Always store monetary calculations using integer Rupiah or exact `DECIMAL`/`NUMERIC` types (never `float64`) to prevent rounding drift.
- Never log plaintext passwords, session tokens, or `password_hash`.

### Database Migrations
- Migrations live in `internal/db/migrations/` using sequential `goose` SQL files (`00001_init_schema.sql`, etc.) with both `-- +goose Up` and `-- +goose Down`.
- Never edit an already-applied migration once merged; add a new numbered migration instead.
- Enforce `CHECK` constraints and `ON DELETE RESTRICT` on foreign keys referencing transactional history; use soft delete (`is_active = false`) for `barang`, `kategori`, and `pemasok`.

### Frontend (`templ` + HTMX + Alpine.js + Tailwind)
- Keep HTMX fragments clean: return partial table rows/bodies when `HX-Request: true` is present, and full page layouts on direct navigation.
- Use Alpine.js strictly for local ephemeral UI state (modal open/close, mobile drawer toggle, live subtotal preview in the Restock table before submission). Server responses remain the source of truth for all persisted data.
- Never patch compiled CSS or generated `*_templ.go` / `sqlc` files by hand. Always regenerate inside the Docker `dev` container via `templ generate`, `sqlc generate`, and Tailwind CLI.

---

## 6. Verification Commands

Run all checks inside Docker before marking any milestone in [docs/ROADMAP.md](docs/ROADMAP.md) complete:

```bash
# Regenerate code, build, vet, and run tests in the Docker dev container
docker compose -f docker-compose.yml -f docker-compose.dev.yml run --rm app sh -c "templ generate && sqlc generate && tailwindcss -i web/src/input.css -o web/static/css/app.css --minify && go build ./... && go vet ./... && go test -race ./..."

# Verify production Docker image builds and starts cleanly
docker compose build
docker compose up -d
```

For UI changes, verify in a browser across desktop (1280px+), tablet (768px), and mobile (375px) viewports: zero horizontal overflow, working keyboard tab order, Escape closes all modals/drawers, and zero console errors.
