-- name: ListReportStockItems :many
SELECT
    b.id_barang,
    b.nama_barang,
    b.merek,
    b.spesifikasi_teknis,
    b.satuan,
    b.harga_beli,
    b.harga_jual,
    b.stok_terkini,
    b.stok_minimum,
    b.stok_target,
    k.nama_kategori,
    (CASE
        WHEN b.stok_terkini = 0 THEN 'Habis'
        WHEN b.stok_terkini <= b.stok_minimum THEN 'Menipis'
        ELSE 'Aman'
    END)::TEXT AS status_stok,
    (b.stok_terkini::NUMERIC * b.harga_beli)::NUMERIC(16,2) AS nilai_modal
FROM barang b
JOIN kategori k ON k.id_kategori = b.id_kategori
WHERE b.is_active = TRUE
  AND (sqlc.arg(id_kategori)::INT = 0 OR b.id_kategori = sqlc.arg(id_kategori))
  AND CASE sqlc.arg(status)::TEXT
      WHEN 'Habis' THEN b.stok_terkini = 0
      WHEN 'Menipis' THEN b.stok_terkini > 0 AND b.stok_terkini <= b.stok_minimum
      WHEN 'Aman' THEN b.stok_terkini > b.stok_minimum
      ELSE TRUE
  END
ORDER BY LOWER(k.nama_kategori) ASC, LOWER(b.nama_barang) ASC, b.id_barang ASC;

-- name: ListReportCategories :many
SELECT id_kategori, nama_kategori
FROM kategori
WHERE is_active = TRUE
ORDER BY LOWER(nama_kategori) ASC, id_kategori ASC;

-- name: GetReportCategoryName :one
SELECT nama_kategori
FROM kategori
WHERE id_kategori = $1;

-- name: ListReportRestockPlans :many
SELECT
    r.id_rencana,
    r.nomor_dokumen,
    r.tanggal_dibuat,
    r.jalur_belanja,
    r.status_rencana,
    r.estimasi_total_biaya,
    COALESCE(r.catatan, '')::TEXT AS catatan,
    COUNT(d.id_detail)::INT AS jumlah_item
FROM rencana_restock r
LEFT JOIN detail_rencana_restock d ON d.id_rencana = r.id_rencana
GROUP BY r.id_rencana
ORDER BY r.tanggal_dibuat DESC, r.id_rencana DESC;

-- name: GetReportRestockPlanHeader :one
SELECT
    r.id_rencana,
    r.nomor_dokumen,
    r.tanggal_dibuat,
    r.jalur_belanja,
    r.status_rencana,
    r.estimasi_total_biaya,
    COALESCE(r.catatan, '')::TEXT AS catatan
FROM rencana_restock r
WHERE r.id_rencana = $1;

-- name: ListReportRestockPlanItems :many
SELECT
    d.id_detail,
    d.id_barang,
    b.nama_barang,
    b.merek,
    b.spesifikasi_teknis,
    b.satuan,
    d.stok_saat_dicek,
    b.stok_minimum,
    d.jumlah_disarankan,
    d.harga_beli_acuan,
    d.subtotal_estimasi,
    COALESCE(p.nama_pemasok, '')::TEXT AS nama_pemasok,
    COALESCE(p.jenis_jalur::TEXT, '')::TEXT AS jenis_jalur
FROM detail_rencana_restock d
JOIN barang b ON b.id_barang = d.id_barang
LEFT JOIN pemasok p ON p.id_pemasok = d.id_pemasok
WHERE d.id_rencana = $1
ORDER BY
    CASE WHEN d.stok_saat_dicek = 0 THEN 0 ELSE 1 END ASC,
    LOWER(b.nama_barang) ASC,
    d.id_detail ASC;

-- name: ListReportLiveRestockItems :many
SELECT
    b.id_barang,
    b.nama_barang,
    b.merek,
    b.spesifikasi_teknis,
    b.satuan,
    b.stok_terkini,
    b.stok_minimum,
    b.stok_target,
    b.harga_beli,
    GREATEST(b.stok_target - b.stok_terkini, 1)::INT AS jumlah_disarankan,
    (GREATEST(b.stok_target - b.stok_terkini, 1)::NUMERIC * b.harga_beli)::NUMERIC(14,2) AS subtotal_estimasi,
    COALESCE(p.nama_pemasok, '')::TEXT AS nama_pemasok,
    COALESCE(p.jenis_jalur::TEXT, '')::TEXT AS jenis_jalur
FROM barang b
LEFT JOIN pemasok p ON p.id_pemasok = b.id_pemasok_utama AND p.is_active = TRUE
WHERE b.is_active = TRUE
  AND b.stok_terkini <= b.stok_minimum
ORDER BY
    CASE WHEN b.stok_terkini = 0 THEN 0 ELSE 1 END ASC,
    (b.stok_terkini::NUMERIC / GREATEST(b.stok_minimum, 1)) ASC,
    b.stok_terkini ASC,
    LOWER(b.nama_barang) ASC,
    b.id_barang ASC;

-- name: ListReportCategoryRecap :many
SELECT
    k.id_kategori,
    k.nama_kategori,
    COUNT(b.id_barang)::INT AS jumlah_item,
    COUNT(b.id_barang) FILTER (WHERE b.stok_terkini > b.stok_minimum)::INT AS item_aman,
    COUNT(b.id_barang) FILTER (WHERE b.stok_terkini <= b.stok_minimum)::INT AS item_kritis,
    COALESCE(SUM(b.stok_terkini::NUMERIC * b.harga_beli), 0)::NUMERIC(16,2) AS estimasi_nilai_modal
FROM kategori k
LEFT JOIN barang b ON b.id_kategori = k.id_kategori AND b.is_active = TRUE
WHERE k.is_active = TRUE
GROUP BY k.id_kategori, k.nama_kategori
ORDER BY LOWER(k.nama_kategori) ASC, k.id_kategori ASC;
