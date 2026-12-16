package handlers

import "testing"

func TestShiftAndPrice(t *testing.T) {
	if s, e, ok := resolveShift(defaultShifts, "Pagi"); !ok || s != "07:00" || e != "15:00" {
		t.Fatalf("pagi = %s %s %v", s, e, ok)
	}
	if s, e, ok := resolveShift(defaultShifts, "libur"); !ok || s != "" || e != "" {
		t.Fatal("libur tidak punya jam kerja")
	}
	if _, _, ok := resolveShift(defaultShifts, "Subuh"); ok {
		t.Fatal("shift tak dikenal harus ditolak")
	}
	prices := map[string]int64{"kopi": 22000}
	if got := applyPrice(prices, "kopi", 18000, 23000); got != 27000 { // varian +5000 tetap berlaku
		t.Fatalf("harga ojol dengan varian = %d", got)
	}
	if got := applyPrice(prices, "roti", 15000, 15000); got != 15000 {
		t.Fatalf("menu tanpa harga khusus = %d", got)
	}
	if priceTarget("gofood", true) != "gofood" || priceTarget("", true) != "member" || priceTarget("", false) != "" {
		t.Fatal("pemilihan daftar harga salah")
	}
}
