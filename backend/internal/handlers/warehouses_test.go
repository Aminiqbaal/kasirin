package handlers

import "testing"

func TestBlend(t *testing.T) {
	if got := blend(100, 10, 100, 20); got != 15 {
		t.Fatalf("rata-rata = %v, mau 15", got)
	}
	if got := blend(0, 0, 50, 8); got != 8 {
		t.Fatalf("stok kosong = %v, mau 8", got)
	}
	if got := blend(-5, 99, 10, 4); got != 4 {
		t.Fatalf("stok minus tidak boleh memengaruhi harga: %v", got)
	}
}
