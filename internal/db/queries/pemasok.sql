-- name: ListActivePemasok :many
SELECT id_pemasok, nama_pemasok, jenis_jalur, kontak, alamat_tautan, is_active
FROM pemasok
WHERE is_active = TRUE
  AND (sqlc.arg(jenis_jalur)::TEXT = '' OR jenis_jalur::TEXT = sqlc.arg(jenis_jalur))
ORDER BY LOWER(nama_pemasok), id_pemasok;

-- name: GetActivePemasok :one
SELECT id_pemasok, nama_pemasok, jenis_jalur, kontak, alamat_tautan, is_active
FROM pemasok
WHERE id_pemasok = $1 AND is_active = TRUE;

-- name: LockActivePemasok :one
SELECT id_pemasok, nama_pemasok, jenis_jalur, kontak, alamat_tautan, is_active
FROM pemasok
WHERE id_pemasok = $1 AND is_active = TRUE
FOR UPDATE;

-- name: CreatePemasok :one
INSERT INTO pemasok (nama_pemasok, jenis_jalur, kontak, alamat_tautan)
VALUES ($1, $2, $3, $4)
RETURNING id_pemasok, nama_pemasok, jenis_jalur, kontak, alamat_tautan, is_active;

-- name: UpdatePemasok :one
UPDATE pemasok
SET nama_pemasok = $2,
    jenis_jalur = $3,
    kontak = $4,
    alamat_tautan = $5
WHERE id_pemasok = $1 AND is_active = TRUE
RETURNING id_pemasok, nama_pemasok, jenis_jalur, kontak, alamat_tautan, is_active;

-- name: DeactivatePemasok :execrows
UPDATE pemasok
SET is_active = FALSE
WHERE id_pemasok = $1 AND is_active = TRUE;
