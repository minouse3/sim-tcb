-- name: ListBarang :many
WITH search_patterns AS (
    SELECT DISTINCT '%' || REPLACE(REPLACE(REPLACE(token, '!', '!!'), '%', '!%'), '_', '!_') || '%' AS pattern
    FROM UNNEST(sqlc.arg(tokens)::TEXT[]) AS words(token)
),
search_hits AS (
    SELECT b.id_barang, p.pattern
    FROM search_patterns p
    JOIN barang b
        ON (b.nama_barang || ' ' || b.merek || ' ' || b.spesifikasi_teknis) ILIKE p.pattern ESCAPE '!'
    WHERE b.is_active
    UNION
    SELECT b.id_barang, p.pattern
    FROM search_patterns p
    JOIN kategori k ON k.nama_kategori ILIKE p.pattern ESCAPE '!'
    JOIN barang b ON b.id_kategori = k.id_kategori
    WHERE b.is_active
)
SELECT sqlc.embed(barang), k.nama_kategori
FROM barang
JOIN kategori k ON k.id_kategori = barang.id_kategori
WHERE barang.is_active
    AND (sqlc.arg(id_kategori)::INT = 0 OR barang.id_kategori = sqlc.arg(id_kategori))
    AND CASE sqlc.arg(status)::TEXT
        WHEN 'Habis' THEN barang.stok_terkini = 0
        WHEN 'Menipis' THEN barang.stok_terkini > 0 AND barang.stok_terkini <= barang.stok_minimum
        WHEN 'Aman' THEN barang.stok_terkini > barang.stok_minimum
        ELSE TRUE
    END
    AND (
        NOT EXISTS (SELECT 1 FROM search_patterns)
        OR barang.id_barang IN (
            SELECT h.id_barang
            FROM search_hits h
            GROUP BY h.id_barang
            HAVING COUNT(*) = (SELECT COUNT(*) FROM search_patterns)
        )
    )
ORDER BY
    CASE WHEN sqlc.arg(sort)::TEXT = 'stok_asc' THEN barang.stok_terkini END,
    CASE WHEN sqlc.arg(sort)::TEXT = 'terbaru' THEN barang.diperbarui_pada END DESC,
    LOWER(barang.nama_barang),
    barang.id_barang
LIMIT sqlc.arg(page_limit)::INT
OFFSET sqlc.arg(page_offset)::BIGINT;

-- name: CountBarang :one
WITH search_patterns AS (
    SELECT DISTINCT '%' || REPLACE(REPLACE(REPLACE(token, '!', '!!'), '%', '!%'), '_', '!_') || '%' AS pattern
    FROM UNNEST(sqlc.arg(tokens)::TEXT[]) AS words(token)
),
search_hits AS (
    SELECT b.id_barang, p.pattern
    FROM search_patterns p
    JOIN barang b
        ON (b.nama_barang || ' ' || b.merek || ' ' || b.spesifikasi_teknis) ILIKE p.pattern ESCAPE '!'
    WHERE b.is_active
    UNION
    SELECT b.id_barang, p.pattern
    FROM search_patterns p
    JOIN kategori k ON k.nama_kategori ILIKE p.pattern ESCAPE '!'
    JOIN barang b ON b.id_kategori = k.id_kategori
    WHERE b.is_active
)
SELECT COUNT(*)::BIGINT
FROM barang
WHERE barang.is_active
    AND (sqlc.arg(id_kategori)::INT = 0 OR barang.id_kategori = sqlc.arg(id_kategori))
    AND CASE sqlc.arg(status)::TEXT
        WHEN 'Habis' THEN barang.stok_terkini = 0
        WHEN 'Menipis' THEN barang.stok_terkini > 0 AND barang.stok_terkini <= barang.stok_minimum
        WHEN 'Aman' THEN barang.stok_terkini > barang.stok_minimum
        ELSE TRUE
    END
    AND (
        NOT EXISTS (SELECT 1 FROM search_patterns)
        OR barang.id_barang IN (
            SELECT h.id_barang
            FROM search_hits h
            GROUP BY h.id_barang
            HAVING COUNT(*) = (SELECT COUNT(*) FROM search_patterns)
        )
    );

-- name: GetBarang :one
SELECT sqlc.embed(barang), k.nama_kategori, COALESCE(p.nama_pemasok, '')::TEXT AS nama_pemasok
FROM barang
JOIN kategori k ON k.id_kategori = barang.id_kategori
LEFT JOIN pemasok p ON p.id_pemasok = barang.id_pemasok_utama
WHERE barang.id_barang = $1;

-- name: LockActiveBarang :one
SELECT *
FROM barang
WHERE id_barang = $1 AND is_active
FOR UPDATE;

-- name: CreateBarang :one
INSERT INTO barang (
    id_kategori, id_pemasok_utama, nama_barang, merek, spesifikasi_teknis,
    satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: UpdateBarang :one
UPDATE barang
SET id_kategori = $2,
    id_pemasok_utama = $3,
    nama_barang = $4,
    merek = $5,
    spesifikasi_teknis = $6,
    satuan = $7,
    harga_beli = $8,
    harga_jual = $9,
    stok_terkini = $10,
    stok_minimum = $11,
    stok_target = $12,
    diperbarui_pada = clock_timestamp()
WHERE id_barang = $1 AND is_active
RETURNING *;

-- name: DeactivateBarang :execrows
UPDATE barang
SET is_active = FALSE, diperbarui_pada = clock_timestamp()
WHERE id_barang = $1 AND is_active;

-- name: UpdateBarangStock :one
UPDATE barang
SET stok_terkini = sqlc.arg(stok_terkini),
    harga_beli = COALESCE(sqlc.narg(harga_beli)::NUMERIC, harga_beli),
    diperbarui_pada = clock_timestamp()
WHERE id_barang = sqlc.arg(id_barang) AND is_active
RETURNING *;

-- name: ListBarangCategories :many
SELECT id_kategori, nama_kategori
FROM kategori
WHERE is_active
ORDER BY LOWER(nama_kategori), id_kategori;

-- name: ListBarangSuppliers :many
SELECT id_pemasok, nama_pemasok
FROM pemasok
WHERE is_active
ORDER BY LOWER(nama_pemasok), id_pemasok;

-- name: LockBarangCategory :one
SELECT id_kategori
FROM kategori
WHERE id_kategori = $1 AND is_active
FOR SHARE;

-- name: LockBarangSupplier :one
SELECT id_pemasok
FROM pemasok
WHERE id_pemasok = $1 AND is_active
FOR SHARE;
