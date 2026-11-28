-- name: ListBarangStockHistory :many
SELECT *
FROM riwayat_pembaruan_stok
WHERE id_barang = $1
ORDER BY waktu_pembaruan DESC, id_riwayat DESC;

-- name: InsertBarangStockHistory :exec
INSERT INTO riwayat_pembaruan_stok (
    id_barang, id_pengguna, stok_sebelum, stok_sesudah,
    jenis_pembaruan, harga_beli_terbaru, catatan, waktu_pembaruan
)
VALUES ($1, $2, $3, $4, $5, $6, $7, clock_timestamp());
