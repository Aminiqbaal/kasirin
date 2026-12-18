package handlers

import (
	"testing"
	"time"

	"kasirin-backend/internal/models"
)

func TestBestPromo(t *testing.T) {
	items := []models.OrderItem{{MenuID: "kopi", Price: 20000, Qty: 3}}
	list := []promo{
		{Type: "percent", Value: 10, Active: true},
		{Type: "b1g1", MenuID: "kopi", Active: true},
		{Type: "amount", Value: 30000, Code: "HEMAT", Min: 50000, Active: true},
	}
	now := time.Now()
	if _, d, _ := bestPromo(list, "", items, 60000, now, ""); d != 20000 {
		t.Fatalf("otomatis = %d, mau 20000", d)
	}
	if _, d, _ := bestPromo(list, "hemat", items, 60000, now, ""); d != 30000 {
		t.Fatalf("voucher = %d, mau 30000", d)
	}
	if _, _, err := bestPromo(list, "SALAH", items, 60000, now, ""); err == nil {
		t.Fatal("kode salah harus ditolak")
	}
}
