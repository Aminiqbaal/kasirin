package handlers

import (
	"testing"
	"time"

	"kasirin-backend/internal/models"
)

func TestBirthdayPromo(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, wibZone)
	if !withinBirthday("1990-12-20", now, 3) || !withinBirthday("1990-12-18", now, 0) || !withinBirthday("2001-12-15", now, 3) {
		t.Fatal("tanggal dalam jendela harus lolos")
	}
	if withinBirthday("1990-12-30", now, 3) || withinBirthday("1990-06-01", now, 3) || withinBirthday("", now, 3) {
		t.Fatal("tanggal di luar jendela harus ditolak")
	}
	if !withinBirthday("1990-01-01", time.Date(2026, 12, 30, 10, 0, 0, 0, wibZone), 3) {
		t.Fatal("jendela melintasi pergantian tahun harus berlaku")
	}
	items := []models.OrderItem{{MenuID: "kopi", Price: 20000, Qty: 1}}
	p := []promo{{Type: "percent", Value: 20, BirthdayDays: 3, Active: true}}
	if _, d, _ := bestPromo(p, "", items, 20000, now, "1990-12-19"); d != 4000 {
		t.Fatalf("diskon ulang tahun = %d", d)
	}
	if _, d, _ := bestPromo(p, "", items, 20000, now, ""); d != 0 {
		t.Fatal("tanpa tanggal lahir promo tidak berlaku")
	}
}
