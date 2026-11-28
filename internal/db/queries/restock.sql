-- name: ListRestockRecommendations :many
SELECT
    b.id_barang,
    b.id_kategori,
    k.nama_kategori,
    b.id_pemasok_utama,
    COALESCE(p.nama_pemasok, '')::TEXT AS nama_pemasok_utama,
    COALESCE(p.jenis_jalur::TEXT, '')::TEXT AS jenis_jalur_utama,
    b.nama_barang,
    b.merek,
    b.spesifikasi_teknis,
    b.satuan,
    b.harga_beli,
    b.stok_terkini,
    b.stok_minimum,
    b.stok_target,
    (CASE
        WHEN b.stok_terkini = 0 THEN 'Habis'
        ELSE 'Menipis'
    END)::TEXT AS status_stok
FROM barang b
JOIN kategori k ON k.id_kategori = b.id_kategori
LEFT JOIN pemasok p
    ON p.id_pemasok = b.id_pemasok_utama
    AND p.is_active = TRUE
WHERE b.is_active = TRUE
  AND b.stok_terkini <= b.stok_minimum
  AND (sqlc.arg(jenis_jalur)::TEXT = '' OR p.jenis_jalur::TEXT = sqlc.arg(jenis_jalur))
ORDER BY
    CASE WHEN b.stok_terkini = 0 THEN 0 ELSE 1 END ASC,
    (b.stok_terkini::NUMERIC / GREATEST(b.stok_minimum, 1)) ASC,
    b.stok_terkini ASC,
    LOWER(b.nama_barang) ASC,
    b.id_barang ASC;

-- name: LockRestockDocDay :exec
SELECT pg_advisory_xact_lock(hashtext('rencana_restock:' || sqlc.arg(day_key)::TEXT));

-- name: GetLatestRestockDocNumberByPrefix :one
SELECT nomor_dokumen
FROM rencana_restock
WHERE nomor_dokumen LIKE REPLACE(REPLACE(REPLACE(sqlc.arg(prefix)::TEXT, '!', '!!'), '%', '!%'), '_', '!_') || '%' ESCAPE '!'
ORDER BY LENGTH(nomor_dokumen) DESC, nomor_dokumen DESC
LIMIT 1;

-- name: LockActiveBarangByIDs :many
SELECT id_barang, id_kategori, id_pemasok_utama, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target, is_active, diperbarui_pada
FROM barang
WHERE id_barang = ANY(sqlc.arg(ids)::INT[])
  AND is_active = TRUE
ORDER BY id_barang ASC
FOR UPDATE;

-- name: LockActivePemasokByIDs :many
SELECT id_pemasok, nama_pemasok, jenis_jalur, kontak, alamat_tautan, is_active
FROM pemasok
WHERE id_pemasok = ANY(sqlc.arg(ids)::INT[])
  AND is_active = TRUE
ORDER BY id_pemasok ASC
FOR SHARE;

-- name: CreateRencanaRestock :one
INSERT INTO rencana_restock (
    nomor_dokumen, id_pengguna, jalur_belanja, status_rencana, estimasi_total_biaya, catatan
)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id_rencana, nomor_dokumen, id_pengguna, tanggal_dibuat, jalur_belanja, status_rencana, estimasi_total_biaya, catatan;

-- name: CreateDetailRencanaRestock :one
INSERT INTO detail_rencana_restock (
    id_rencana, id_barang, id_pemasok, stok_saat_dicek, jumlah_disarankan, harga_beli_acuan, subtotal_estimasi
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id_detail, id_rencana, id_barang, id_pemasok, stok_saat_dicek, jumlah_disarankan, harga_beli_acuan, subtotal_estimasi;

-- name: ListRencanaRestock :many
SELECT
    r.id_rencana,
    r.nomor_dokumen,
    r.id_pengguna,
    r.tanggal_dibuat,
    r.jalur_belanja,
    r.status_rencana,
    r.estimasi_total_biaya,
    r.catatan,
    COUNT(d.id_detail)::INT AS jumlah_item,
    COALESCE(SUM(d.jumlah_disarankan), 0)::INT AS total_qty
FROM rencana_restock r
LEFT JOIN detail_rencana_restock d ON d.id_rencana = r.id_rencana
WHERE sqlc.arg(status_rencana)::TEXT = '' OR r.status_rencana::TEXT = sqlc.arg(status_rencana)
GROUP BY r.id_rencana
ORDER BY r.tanggal_dibuat DESC, r.id_rencana DESC;

-- name: GetRencanaRestock :one
SELECT id_rencana, nomor_dokumen, id_pengguna, tanggal_dibuat, jalur_belanja, status_rencana, estimasi_total_biaya, catatan
FROM rencana_restock
WHERE id_rencana = $1;

-- name: LockRencanaRestock :one
SELECT id_rencana, nomor_dokumen, id_pengguna, tanggal_dibuat, jalur_belanja, status_rencana, estimasi_total_biaya, catatan
FROM rencana_restock
WHERE id_rencana = $1
FOR UPDATE;

-- name: ListDetailRencanaRestock :many
SELECT
    d.id_detail,
    d.id_rencana,
    d.id_barang,
    d.id_pemasok,
    d.stok_saat_dicek,
    d.jumlah_disarankan,
    d.harga_beli_acuan,
    d.subtotal_estimasi,
    b.nama_barang,
    b.merek,
    b.spesifikasi_teknis,
    b.satuan,
    b.stok_terkini,
    b.stok_minimum,
    b.harga_beli AS harga_beli_barang,
    b.is_active AS barang_is_active,
    k.nama_kategori,
    COALESCE(p.nama_pemasok, '')::TEXT AS nama_pemasok,
    COALESCE(p.jenis_jalur::TEXT, '')::TEXT AS jenis_jalur_pemasok
FROM detail_rencana_restock d
JOIN barang b ON b.id_barang = d.id_barang
JOIN kategori k ON k.id_kategori = b.id_kategori
LEFT JOIN pemasok p ON p.id_pemasok = d.id_pemasok
WHERE d.id_rencana = $1
ORDER BY d.id_detail ASC;

-- name: UpdateRencanaRestockStatus :one
UPDATE rencana_restock
SET status_rencana = $2
WHERE id_rencana = $1
RETURNING id_rencana, nomor_dokumen, id_pengguna, tanggal_dibuat, jalur_belanja, status_rencana, estimasi_total_biaya, catatan;

-- name: DeleteDraftRencanaRestock :execrows
DELETE FROM rencana_restock
WHERE id_rencana = $1 AND status_rencana = 'Draf';

-- name: LockBarangByIDsForReceive :many
SELECT id_barang, id_kategori, id_pemasok_utama, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target, is_active, diperbarui_pada
FROM barang
WHERE id_barang = ANY(sqlc.arg(ids)::INT[])
ORDER BY id_barang ASC
FOR UPDATE;

-- name: ReceiveBarangStock :one
UPDATE barang
SET stok_terkini = stok_terkini + sqlc.arg(qty_diterima)::INT,
    harga_beli = COALESCE(sqlc.narg(harga_beli)::NUMERIC, harga_beli),
    diperbarui_pada = clock_timestamp()
WHERE id_barang = sqlc.arg(id_barang)
RETURNING id_barang, id_kategori, id_pemasok_utama, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target, is_active, diperbarui_pada;
