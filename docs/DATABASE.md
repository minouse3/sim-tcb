# Database Design and Schema Contract

**Product:** Sistem Informasi Manajemen (MIS) & Decision Support System (DSS) Pendataan Stok Barang  
**Organization:** Toko Alat-Alat Listrik Cahaya Baru  
**Database Engine:** PostgreSQL 16 (`postgres:16-alpine`)  
**Related Documents:** [README.md](../README.md) | [PRD.md](PRD.md) | [ARCHITECTURE.md](ARCHITECTURE.md) | [DESIGN.md](DESIGN.md) | [ROADMAP.md](ROADMAP.md) | [TASKS.md](TASKS.md) | [AGENTS.md](../AGENTS.md)

---

## 1. Schema Overview and Normalization

The relational schema satisfies Third Normal Form (3NF) across 7 core domain tables plus 1 operational `sessions` table for server-side authentication (`alexedwards/scs/v2`).

### Entity Relationships
1. `kategori (1)` -> `barang (N)` (mandatory FK, `ON DELETE RESTRICT`)
2. `pemasok (0..1)` -> `barang (N)` (optional primary supplier FK, `ON DELETE SET NULL`)
3. `barang (1)` -> `riwayat_pembaruan_stok (N)` (mandatory FK, `ON DELETE RESTRICT`)
4. `pengguna (1)` -> `riwayat_pembaruan_stok (N)` (mandatory FK, `ON DELETE RESTRICT`)
5. `pengguna (1)` -> `rencana_restock (N)` (mandatory FK, `ON DELETE RESTRICT`)
6. `rencana_restock (1)` -> `detail_rencana_restock (N)` (mandatory FK, `ON DELETE CASCADE` for deleting unpublished drafts)
7. `barang (1)` -> `detail_rencana_restock (N)` (mandatory FK, `ON DELETE RESTRICT`)
8. `pemasok (0..1)` -> `detail_rencana_restock (N)` (optional item-specific supplier FK, `ON DELETE SET NULL`)

### Refinements Over Initial Conceptual ERD
- **Soft deletes (`is_active BOOLEAN NOT NULL DEFAULT TRUE`):** Added to `kategori`, `pemasok`, and `barang` so deactivating discontinued items or suppliers never breaks foreign keys in `riwayat_pembaruan_stok` or `detail_rencana_restock`.
- **Database-level `CHECK` constraints:** Enforces non-negative stock and prices, `stok_target >= stok_minimum`, and positive restock quantities directly inside PostgreSQL.
- **Document number (`nomor_dokumen`) on `rencana_restock`:** Persists unique formatted numbers (`RST-YYYYMMDD-XX`) used on printed PDF shopping lists (Report 2 in [PRD.md](PRD.md#7-reporting-specifications)).
- **Timezone-aware timestamps (`TIMESTAMPTZ`):** Stored in UTC internally and formatted to `Asia/Jakarta` (WIB) in the UI and reports.
- **Whole-integer quantities (`INT`):** All stock and restock quantities use `INT` across all units (`pcs`, `meter`, `roll`, `pack`, `batang`).

---

## 2. Authoritative Table Specifications

### 2.1 `pengguna`
Stores the single Store Owner account for password-only authentication ([ARCHITECTURE.md](ARCHITECTURE.md#3-authentication-and-security-architecture)).

| Column | Type | Constraints | Description |
| :--- | :--- | :--- | :--- |
| `id_pengguna` | `INT` | `PRIMARY KEY GENERATED ALWAYS AS IDENTITY` | Unique account identifier |
| `nama_lengkap` | `VARCHAR(100)` | `NOT NULL` | Display role label (`Pemilik Toko`) |
| `username` | `VARCHAR(50)` | `NOT NULL UNIQUE` | Internal account key (`owner`) |
| `password_hash` | `VARCHAR(255)` | `NOT NULL` | `argon2id` PHC-encoded hash |
| `peran` | `VARCHAR(30)` | `NOT NULL DEFAULT 'Pemilik Toko'` | Account role |
| `dibuat_pada` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` | Account creation timestamp |
| `diperbarui_pada` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` | Last password/profile update |

### 2.2 `kategori`
Groups electrical items by product family.

| Column | Type | Constraints | Description |
| :--- | :--- | :--- | :--- |
| `id_kategori` | `INT` | `PRIMARY KEY GENERATED ALWAYS AS IDENTITY` | Unique category identifier |
| `nama_kategori` | `VARCHAR(60)` | `NOT NULL UNIQUE` | Category name (e.g., `Lampu`, `Kabel`, `Saklar & Stop Kontak`, `MCB & Panel`, `Pipa`, `Isolasi`, `Perkakas`) |
| `deskripsi` | `TEXT` | `NULL` | Optional scope notes |
| `is_active` | `BOOLEAN` | `NOT NULL DEFAULT TRUE` | Soft-delete flag |

### 2.3 `pemasok`
Stores supplier references across all three procurement channels.

| Column | Type | Constraints | Description |
| :--- | :--- | :--- | :--- |
| `id_pemasok` | `INT` | `PRIMARY KEY GENERATED ALWAYS AS IDENTITY` | Unique supplier identifier |
| `nama_pemasok` | `VARCHAR(100)` | `NOT NULL` | Wholesaler, supplier sales agency, or marketplace store name |
| `jenis_jalur` | `jenis_jalur_pemasok` | `NOT NULL` | ENUM: `'Sales Pemasok'`, `'Grosir/Distributor'`, `'Marketplace'` |
| `kontak` | `VARCHAR(50)` | `NULL` | Business contact number or sales desk |
| `alamat_tautan` | `TEXT` | `NULL` | Wholesaler market location or marketplace store URL |
| `is_active` | `BOOLEAN` | `NOT NULL DEFAULT TRUE` | Soft-delete flag |

### 2.4 `barang`
Core master inventory table without mandatory SKU codes. Status (`Habis`, `Menipis`, `Aman`) is computed dynamically and never stored.

| Column | Type | Constraints | Description |
| :--- | :--- | :--- | :--- |
| `id_barang` | `INT` | `PRIMARY KEY GENERATED ALWAYS AS IDENTITY` | Internal unique item identifier |
| `id_kategori` | `INT` | `NOT NULL REFERENCES kategori(id_kategori) ON DELETE RESTRICT` | Category reference |
| `id_pemasok_utama` | `INT` | `NULL REFERENCES pemasok(id_pemasok) ON DELETE SET NULL` | Optional default supplier |
| `nama_barang` | `VARCHAR(120)` | `NOT NULL` | Electrical/electronic item name |
| `merek` | `VARCHAR(60)` | `NOT NULL` | Product brand (e.g., `Philips`, `Eterna`, `Schneider`, `Broco`) |
| `spesifikasi_teknis` | `VARCHAR(120)` | `NOT NULL` | Technical variant (wattage, voltage, cable size, MCB amperage) |
| `satuan` | `satuan_barang` | `NOT NULL` | ENUM: `'pcs'`, `'meter'`, `'roll'`, `'pack'`, `'batang'` |
| `harga_beli` | `NUMERIC(12,2)` | `NOT NULL CHECK (harga_beli >= 0)` | Latest purchase price in Rupiah |
| `harga_jual` | `NUMERIC(12,2)` | `NOT NULL CHECK (harga_jual >= 0)` | Retail selling price in Rupiah |
| `stok_terkini` | `INT` | `NOT NULL DEFAULT 0 CHECK (stok_terkini >= 0)` | Current physical stock count |
| `stok_minimum` | `INT` | `NOT NULL DEFAULT 0 CHECK (stok_minimum >= 0)` | Owner-defined Reorder Point |
| `stok_target` | `INT` | `NOT NULL DEFAULT 1 CHECK (stok_target >= stok_minimum)` | Target stock after restock |
| `is_active` | `BOOLEAN` | `NOT NULL DEFAULT TRUE` | Soft-delete flag |
| `diperbarui_pada` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` | Last item or stock update timestamp |

### 2.5 `riwayat_pembaruan_stok`
Immutable audit trail of physical shelf checks, restock receiving, manual corrections, and purchase price changes (`UC-09`).

| Column | Type | Constraints | Description |
| :--- | :--- | :--- | :--- |
| `id_riwayat` | `INT` | `PRIMARY KEY GENERATED ALWAYS AS IDENTITY` | Unique audit entry ID |
| `id_barang` | `INT` | `NOT NULL REFERENCES barang(id_barang) ON DELETE RESTRICT` | Updated item |
| `id_pengguna` | `INT` | `NOT NULL REFERENCES pengguna(id_pengguna) ON DELETE RESTRICT` | Acting owner account |
| `stok_sebelum` | `INT` | `NOT NULL CHECK (stok_sebelum >= 0)` | Stock count before update |
| `stok_sesudah` | `INT` | `NOT NULL CHECK (stok_sesudah >= 0)` | Stock count after update |
| `jenis_pembaruan` | `jenis_pembaruan_stok` | `NOT NULL` | ENUM: `'Pengecekan Fisik'`, `'Penerimaan Restock'`, `'Koreksi Manual'` |
| `harga_beli_terbaru` | `NUMERIC(12,2)` | `NULL CHECK (harga_beli_terbaru IS NULL OR harga_beli_terbaru >= 0)` | Purchase price recorded at update time |
| `catatan` | `TEXT` | `NULL` | Optional brief note (e.g., restock doc number) |
| `waktu_pembaruan` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` | Update timestamp |

### 2.6 `rencana_restock`
Header record for each DSS restock shopping plan (`UC-10`).

| Column | Type | Constraints | Description |
| :--- | :--- | :--- | :--- |
| `id_rencana` | `INT` | `PRIMARY KEY GENERATED ALWAYS AS IDENTITY` | Unique restock plan ID |
| `nomor_dokumen` | `VARCHAR(30)` | `NOT NULL UNIQUE` | Printable document ID (e.g., `RST-20261128-01`) |
| `id_pengguna` | `INT` | `NOT NULL REFERENCES pengguna(id_pengguna) ON DELETE RESTRICT` | Acting owner account |
| `tanggal_dibuat` | `TIMESTAMPTZ` | `NOT NULL DEFAULT NOW()` | Plan creation timestamp |
| `jalur_belanja` | `jalur_belanja_rencana` | `NOT NULL` | ENUM: `'Sales Pemasok'`, `'Grosir/Distributor'`, `'Marketplace'`, `'Campuran'` |
| `status_rencana` | `status_rencana_restock` | `NOT NULL DEFAULT 'Draf'` | ENUM: `'Draf'`, `'Dipesan'`, `'Selesai'` |
| `estimasi_total_biaya` | `NUMERIC(14,2)` | `NOT NULL DEFAULT 0 CHECK (estimasi_total_biaya >= 0)` | Server-computed sum of `detail_rencana_restock.subtotal_estimasi` |
| `catatan` | `TEXT` | `NULL` | Optional procurement notes |

### 2.7 `detail_rencana_restock`
Itemized lines within a restock plan, preserving point-in-time stock and reference purchase price snapshots.

| Column | Type | Constraints | Description |
| :--- | :--- | :--- | :--- |
| `id_detail` | `INT` | `PRIMARY KEY GENERATED ALWAYS AS IDENTITY` | Unique line item ID |
| `id_rencana` | `INT` | `NOT NULL REFERENCES rencana_restock(id_rencana) ON DELETE CASCADE` | Parent restock plan |
| `id_barang` | `INT` | `NOT NULL REFERENCES barang(id_barang) ON DELETE RESTRICT` | Item to restock |
| `id_pemasok` | `INT` | `NULL REFERENCES pemasok(id_pemasok) ON DELETE SET NULL` | Optional supplier chosen for this line |
| `stok_saat_dicek` | `INT` | `NOT NULL CHECK (stok_saat_dicek >= 0)` | Snapshot of `barang.stok_terkini` when plan was created |
| `jumlah_disarankan` | `INT` | `NOT NULL CHECK (jumlah_disarankan > 0)` | Planned order quantity (DSS default or owner-adjusted) |
| `harga_beli_acuan` | `NUMERIC(12,2)` | `NOT NULL CHECK (harga_beli_acuan >= 0)` | Snapshot of `barang.harga_beli` used for estimate |
| `subtotal_estimasi` | `NUMERIC(14,2)` | `NOT NULL CHECK (subtotal_estimasi >= 0)` | Server-computed `jumlah_disarankan * harga_beli_acuan` |

Constraint: `UNIQUE (id_rencana, id_barang)` prevents duplicate rows for the same item inside a single restock plan.

### 2.8 `sessions` (Infrastructure Table)
Required by `alexedwards/scs/v2` with `pgxstore`.

| Column | Type | Constraints | Description |
| :--- | :--- | :--- | :--- |
| `token` | `TEXT` | `PRIMARY KEY` | Opaque session token |
| `data` | `BYTEA` | `NOT NULL` | Serialized session state |
| `expiry` | `TIMESTAMPTZ` | `NOT NULL` | Session expiration timestamp |

---

## 3. Initial SQL Migration Blueprint

Target file: `internal/db/migrations/00001_init_schema.sql`

```sql
-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TYPE jenis_jalur_pemasok AS ENUM (
    'Sales Pemasok',
    'Grosir/Distributor',
    'Marketplace'
);

CREATE TYPE satuan_barang AS ENUM (
    'pcs',
    'meter',
    'roll',
    'pack',
    'batang'
);

CREATE TYPE jenis_pembaruan_stok AS ENUM (
    'Pengecekan Fisik',
    'Penerimaan Restock',
    'Koreksi Manual'
);

CREATE TYPE jalur_belanja_rencana AS ENUM (
    'Sales Pemasok',
    'Grosir/Distributor',
    'Marketplace',
    'Campuran'
);

CREATE TYPE status_rencana_restock AS ENUM (
    'Draf',
    'Dipesan',
    'Selesai'
);

CREATE TABLE pengguna (
    id_pengguna INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nama_lengkap VARCHAR(100) NOT NULL,
    username VARCHAR(50) NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    peran VARCHAR(30) NOT NULL DEFAULT 'Pemilik Toko',
    dibuat_pada TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    diperbarui_pada TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE kategori (
    id_kategori INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nama_kategori VARCHAR(60) NOT NULL UNIQUE,
    deskripsi TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE pemasok (
    id_pemasok INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nama_pemasok VARCHAR(100) NOT NULL,
    jenis_jalur jenis_jalur_pemasok NOT NULL,
    kontak VARCHAR(50),
    alamat_tautan TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE barang (
    id_barang INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    id_kategori INT NOT NULL REFERENCES kategori(id_kategori) ON DELETE RESTRICT,
    id_pemasok_utama INT REFERENCES pemasok(id_pemasok) ON DELETE SET NULL,
    nama_barang VARCHAR(120) NOT NULL,
    merek VARCHAR(60) NOT NULL,
    spesifikasi_teknis VARCHAR(120) NOT NULL,
    satuan satuan_barang NOT NULL,
    harga_beli NUMERIC(12,2) NOT NULL CHECK (harga_beli >= 0),
    harga_jual NUMERIC(12,2) NOT NULL CHECK (harga_jual >= 0),
    stok_terkini INT NOT NULL DEFAULT 0 CHECK (stok_terkini >= 0),
    stok_minimum INT NOT NULL DEFAULT 0 CHECK (stok_minimum >= 0),
    stok_target INT NOT NULL DEFAULT 1 CHECK (stok_target >= stok_minimum),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    diperbarui_pada TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE riwayat_pembaruan_stok (
    id_riwayat INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    id_barang INT NOT NULL REFERENCES barang(id_barang) ON DELETE RESTRICT,
    id_pengguna INT NOT NULL REFERENCES pengguna(id_pengguna) ON DELETE RESTRICT,
    stok_sebelum INT NOT NULL CHECK (stok_sebelum >= 0),
    stok_sesudah INT NOT NULL CHECK (stok_sesudah >= 0),
    jenis_pembaruan jenis_pembaruan_stok NOT NULL,
    harga_beli_terbaru NUMERIC(12,2) CHECK (harga_beli_terbaru IS NULL OR harga_beli_terbaru >= 0),
    catatan TEXT,
    waktu_pembaruan TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE rencana_restock (
    id_rencana INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nomor_dokumen VARCHAR(30) NOT NULL UNIQUE,
    id_pengguna INT NOT NULL REFERENCES pengguna(id_pengguna) ON DELETE RESTRICT,
    tanggal_dibuat TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    jalur_belanja jalur_belanja_rencana NOT NULL,
    status_rencana status_rencana_restock NOT NULL DEFAULT 'Draf',
    estimasi_total_biaya NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (estimasi_total_biaya >= 0),
    catatan TEXT
);

CREATE TABLE detail_rencana_restock (
    id_detail INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    id_rencana INT NOT NULL REFERENCES rencana_restock(id_rencana) ON DELETE CASCADE,
    id_barang INT NOT NULL REFERENCES barang(id_barang) ON DELETE RESTRICT,
    id_pemasok INT REFERENCES pemasok(id_pemasok) ON DELETE SET NULL,
    stok_saat_dicek INT NOT NULL CHECK (stok_saat_dicek >= 0),
    jumlah_disarankan INT NOT NULL CHECK (jumlah_disarankan > 0),
    harga_beli_acuan NUMERIC(12,2) NOT NULL CHECK (harga_beli_acuan >= 0),
    subtotal_estimasi NUMERIC(14,2) NOT NULL CHECK (subtotal_estimasi >= 0),
    UNIQUE (id_rencana, id_barang)
);

CREATE TABLE sessions (
    token TEXT PRIMARY KEY,
    data BYTEA NOT NULL,
    expiry TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_sessions_expiry ON sessions (expiry);
CREATE INDEX idx_barang_active_kategori ON barang (id_kategori) WHERE is_active = TRUE;
CREATE INDEX idx_barang_active_restock ON barang (stok_terkini, stok_minimum) WHERE is_active = TRUE;
CREATE INDEX idx_barang_search_trgm ON barang USING GIN (
    (nama_barang || ' ' || merek || ' ' || spesifikasi_teknis) gin_trgm_ops
);
CREATE INDEX idx_riwayat_barang_waktu ON riwayat_pembaruan_stok (id_barang, waktu_pembaruan DESC);
CREATE INDEX idx_rencana_status_tanggal ON rencana_restock (status_rencana, tanggal_dibuat DESC);
CREATE INDEX idx_detail_rencana_id ON detail_rencana_restock (id_rencana);

-- +goose Down
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS detail_rencana_restock;
DROP TABLE IF EXISTS rencana_restock;
DROP TABLE IF EXISTS riwayat_pembaruan_stok;
DROP TABLE IF EXISTS barang;
DROP TABLE IF EXISTS pemasok;
DROP TABLE IF EXISTS kategori;
DROP TABLE IF EXISTS pengguna;
DROP TYPE IF EXISTS status_rencana_restock;
DROP TYPE IF EXISTS jalur_belanja_rencana;
DROP TYPE IF EXISTS jenis_pembaruan_stok;
DROP TYPE IF EXISTS satuan_barang;
DROP TYPE IF EXISTS jenis_jalur_pemasok;
```

---

## 4. Indexing and Search Strategy

Because items have no SKU codes (`UC-07`), multi-attribute search matches every whitespace-separated token typed by the Store Owner across `barang.nama_barang`, `barang.merek`, `barang.spesifikasi_teknis`, and `kategori.nama_kategori`:

- **Composite Trigram GIN Index (`idx_barang_search_trgm`):** Accelerates literal substring matching against the combined item name, brand, and specification. Search also matches tokens against the joined category name. Querying `lampu 12w philips`, `nym 2x2.5`, or `mcb 6a` requires every token to match at least one attribute.
- **Partial Active Indexes:** `WHERE is_active = TRUE` keeps dashboard KPI counts, DSS critical filtering (`stok_terkini <= stok_minimum`), and category joins compact.
- **History Index (`idx_riwayat_barang_waktu`):** Serves the per-item Stock & Price History drawer in descending chronological order without full table scans.

---

## 5. Integrity Constraints and Business Rules

1. **Dynamic Status Computation:** Never add a `status` column to `barang`. Queries compute status via SQL `CASE` matching [PRD.md](PRD.md#61-stock-status-classification):
   ```sql
   CASE
       WHEN b.stok_terkini = 0 THEN 'Habis'
       WHEN b.stok_terkini <= b.stok_minimum THEN 'Menipis'
       ELSE 'Aman'
   END AS status_stok
   ```
2. **Soft-Delete Protection:**
   - Deactivating a `kategori` is rejected by `MasterService` if any active `barang` belongs to it.
   - Deactivating a `barang` sets `is_active = FALSE` so historical `riwayat_pembaruan_stok` and `detail_rencana_restock` rows remain intact.
3. **Price Margin Guardrail:** `barang` allows `harga_jual >= 0` at the DB layer, while the UI displays a non-blocking warning indicator if `harga_jual < harga_beli`.
4. **Atomic Totals:** `detail_rencana_restock.subtotal_estimasi` and `rencana_restock.estimasi_total_biaya` are always computed in Go/SQL inside the saving transaction, never trusted from client form inputs.

---

## 6. Seed Data Plan (Optional Dev/Demo Fixture)

Triggered manually via `/app/server --seed` (idempotent; skips if categories already exist). Contains zero personal names or contact identifiers:

- **7 Electrical Categories:** `Lampu LED & Bohlam`, `Kabel Listrik`, `Saklar & Stop Kontak`, `MCB & Kotak Panel`, `Pipa Pelindung`, `Isolasi Listrik`, `Perkakas Elektronik`.
- **4 Generic Supplier Channels:**
  - `Sales Distributor Lampu & Panel` (`Sales Pemasok`)
  - `Pusat Grosir Kabel & Pipa` (`Grosir/Distributor`)
  - `Grosir Alat Listrik Nusantara` (`Grosir/Distributor`)
  - `Official Store Perlengkapan Listrik (Shopee)` (`Marketplace`)
- **20+ Realistic Electrical Items:** Covering `Habis`, `Menipis`, and `Aman` states across LED lamps (5W, 9W, 12W, 18W), NYM/NYY cables (2x1.5 mm, 2x2.5 mm, 3x2.5 mm), MCBs (2A, 4A, 6A, 10A), switches/outlets (Broco, Uticon), conduit pipes (Clipsal), electrical tape (Nitto), and basic tools so every KPI card, DSS recommendation, and export report can be verified end-to-end.
