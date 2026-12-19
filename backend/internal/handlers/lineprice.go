package handlers

// lineDiscount: potongan persen untuk satu baris pesanan (harga satuan x jumlah), dibulatkan ke bawah.
func lineDiscount(price int64, qty, pct int) int64 {
	return price * int64(qty) * int64(pct) / 100
}
