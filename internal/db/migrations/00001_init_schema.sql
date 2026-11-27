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
