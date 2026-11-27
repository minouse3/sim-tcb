-- name: GetDashboardKPI :one
SELECT
    COUNT(*)::INT AS total_barang,
    COUNT(*) FILTER (WHERE stok_terkini > stok_minimum)::INT AS stok_aman,
    COUNT(*) FILTER (WHERE stok_terkini > 0 AND stok_terkini <= stok_minimum)::INT AS stok_menipis,
    COUNT(*) FILTER (WHERE stok_terkini = 0)::INT AS stok_habis,
    (SELECT COUNT(*)::INT FROM kategori WHERE is_active = TRUE) AS kategori_aktif,
    COALESCE(MAX(diperbarui_pada), TO_TIMESTAMP(0))::TIMESTAMPTZ AS pembaruan_terakhir
FROM barang
WHERE is_active = TRUE;

-- name: ListPriorityRestockItems :many
SELECT
    b.id_barang,
    b.nama_barang,
    b.merek,
    b.spesifikasi_teknis,
    b.satuan,
    b.stok_terkini,
    b.stok_minimum,
    b.stok_target,
    k.nama_kategori,
    (CASE
        WHEN b.stok_terkini = 0 THEN 'Habis'
        WHEN b.stok_terkini <= b.stok_minimum THEN 'Menipis'
        ELSE 'Aman'
    END)::TEXT AS status_stok
FROM barang b
JOIN kategori k ON k.id_kategori = b.id_kategori
WHERE b.is_active = TRUE
  AND b.stok_terkini <= b.stok_minimum
ORDER BY
    CASE WHEN b.stok_terkini = 0 THEN 0 ELSE 1 END ASC,
    (b.stok_terkini::NUMERIC / GREATEST(b.stok_minimum, 1)) ASC,
    b.stok_terkini ASC,
    b.nama_barang ASC
LIMIT $1;
