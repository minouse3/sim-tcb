-- name: ListActiveKategoriWithItemCount :many
SELECT
    k.id_kategori,
    k.nama_kategori,
    k.deskripsi,
    k.is_active,
    COUNT(b.id_barang)::BIGINT AS jumlah_barang_aktif
FROM kategori k
LEFT JOIN barang b
    ON b.id_kategori = k.id_kategori
    AND b.is_active = TRUE
WHERE k.is_active = TRUE
GROUP BY k.id_kategori
ORDER BY LOWER(k.nama_kategori), k.id_kategori;

-- name: GetActiveKategori :one
SELECT id_kategori, nama_kategori, deskripsi, is_active
FROM kategori
WHERE id_kategori = $1 AND is_active = TRUE;

-- name: LockActiveKategori :one
SELECT id_kategori, nama_kategori, deskripsi, is_active
FROM kategori
WHERE id_kategori = $1 AND is_active = TRUE
FOR UPDATE;

-- name: GetKategoriByLowerName :one
SELECT id_kategori, nama_kategori, deskripsi, is_active
FROM kategori
WHERE LOWER(nama_kategori) = LOWER(sqlc.arg(nama_kategori)::TEXT)
LIMIT 1;

-- name: CreateKategori :one
INSERT INTO kategori (nama_kategori, deskripsi)
VALUES ($1, $2)
RETURNING id_kategori, nama_kategori, deskripsi, is_active;

-- name: UpdateKategori :one
UPDATE kategori
SET nama_kategori = $2,
    deskripsi = $3
WHERE id_kategori = $1 AND is_active = TRUE
RETURNING id_kategori, nama_kategori, deskripsi, is_active;

-- name: CountActiveBarangInKategori :one
SELECT COUNT(*)::BIGINT
FROM barang
WHERE id_kategori = $1 AND is_active = TRUE;

-- name: DeactivateKategori :execrows
UPDATE kategori
SET is_active = FALSE
WHERE id_kategori = $1 AND is_active = TRUE;
