package handlers

import (
	"testing"

	"kasirin-backend/internal/models"
)

func TestValidateSplit(t *testing.T) {
	ok := []models.Payment{{Method: "tunai", Amount: 30000}, {Method: "hutang", Amount: 20000}}
	if credit, err := validateSplit(50000, ok, true); err != nil || credit != 20000 {
		t.Fatalf("credit %d err %v", credit, err)
	}
	if _, err := validateSplit(50000, ok, false); err == nil {
		t.Fatal("hutang tanpa member harus ditolak")
	}
	if _, err := validateSplit(60000, ok, true); err == nil {
		t.Fatal("jumlah kurang harus ditolak")
	}
	if _, err := validateSplit(30000, ok[:1], true); err == nil {
		t.Fatal("satu metode bukan split")
	}
	o := models.Order{PaymentMethod: "split", Payments: ok}
	if cashOf(o) != 30000 || cashOf(models.Order{PaymentMethod: "tunai", Total: 5000}) != 5000 {
		t.Fatal("cashOf salah")
	}
}
