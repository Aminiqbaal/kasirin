package handlers

import (
	"testing"

	"kasirin-backend/internal/models"
)

func TestPickVariant(t *testing.T) {
	m := models.Menu{Name: "Kopi", Price: 18000, Variants: []models.Variant{{Name: "Large", Delta: 5000}}}
	if n, p, err := pickVariant(m, "Large"); err != nil || p != 23000 || n != "Kopi (Large)" {
		t.Fatalf("hasil %q %d %v", n, p, err)
	}
	if _, p, _ := pickVariant(m, ""); p != 18000 {
		t.Fatalf("harga dasar = %d", p)
	}
	if _, _, err := pickVariant(m, "XL"); err == nil {
		t.Fatal("varian tak dikenal harus ditolak")
	}
}

func TestApplyUnit(t *testing.T) {
	m := models.Menu{Name: "Air", Price: 3000, Units: []models.SaleUnit{{Name: "Dus", Factor: 24, Price: 60000}, {Name: "Lusin", Factor: 12}}}
	if p, q, err := applyUnit(m, "Dus", 3000, 2); err != nil || p != 60000 || q != 48 {
		t.Fatalf("dus: %d %d %v", p, q, err)
	}
	if p, q, _ := applyUnit(m, "Lusin", 3500, 1); p != 36500 || q != 12 { // 12x3000 + selisih varian 500
		t.Fatalf("lusin: %d %d", p, q)
	}
	if _, _, err := applyUnit(m, "Karung", 3000, 1); err == nil {
		t.Fatal("satuan tak dikenal harus ditolak")
	}
}
