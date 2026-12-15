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
