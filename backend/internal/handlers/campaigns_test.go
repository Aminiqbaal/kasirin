package handlers

import (
	"testing"
	"time"

	"kasirin-backend/internal/models"
)

func TestCampaignStats(t *testing.T) {
	at := func(d int) *time.Time { x := time.Date(2026, 12, d, 10, 0, 0, 0, time.UTC); return &x }
	paid := func(id, phone, promo string, total, off int64, d int) models.Order {
		return models.Order{ID: id, CustomerPhone: phone, Promo: promo, Total: total, PromoOff: off, PaymentStatus: "paid", Status: "selesai", PaidAt: at(d)}
	}
	orders := []models.Order{
		paid("1", "081", "HEMAT", 40000, 10000, 2),  // pelanggan baru, kembali 5 hari kemudian
		paid("2", "081", "", 30000, 0, 7),
		paid("3", "082", "HEMAT", 50000, 5000, 3),   // tidak kembali
		paid("4", "083", "", 20000, 0, 4),
		{ID: "5", Promo: "HEMAT", Total: 99999, PaymentStatus: "paid", Status: "batal", PaidAt: at(5)},
	}
	list, base := campaignStats(orders, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if len(list) != 1 {
		t.Fatalf("jumlah kampanye = %d", len(list))
	}
	g := list[0]
	if g.Uses != 2 || g.Discount != 15000 || g.Revenue != 90000 || g.AvgTicket != 45000 || g.NewCustomers != 2 || g.Returned != 1 || g.ReturnPct != 50 {
		t.Fatalf("statistik salah: %+v", g)
	}
	if base != 25000 {
		t.Fatalf("rata-rata tanpa promo = %d, mau 25000", base)
	}
}
