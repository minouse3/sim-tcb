-- name: CountPengguna :one
SELECT COUNT(*) FROM pengguna;

-- name: GetOwnerAccount :one
SELECT id_pengguna, nama_lengkap, username, password_hash, peran, dibuat_pada, diperbarui_pada
FROM pengguna
ORDER BY id_pengguna ASC
LIMIT 1;

-- name: GetPenggunaByID :one
SELECT id_pengguna, nama_lengkap, username, password_hash, peran, dibuat_pada, diperbarui_pada
FROM pengguna
WHERE id_pengguna = $1;

-- name: CreatePengguna :one
INSERT INTO pengguna (nama_lengkap, username, password_hash, peran)
VALUES ($1, $2, $3, $4)
RETURNING id_pengguna, nama_lengkap, username, password_hash, peran, dibuat_pada, diperbarui_pada;

-- name: UpdatePenggunaPassword :exec
UPDATE pengguna
SET password_hash = $2,
    diperbarui_pada = NOW()
WHERE id_pengguna = $1;
