package handlers

import (
	"testing"
	"time"

	"kasirin-backend/internal/models"
)

func TestContractAndMetrics(t *testing.T) {
	if validateContract("PKWTT", "2026-01-01", "") != nil || validateContract("PKWTT", "2026-01-01", "2027-01-01") == nil {
		t.Fatal("kontrak tetap tidak boleh punya tanggal berakhir")
	}
	if validateContract("PKWT", "2026-01-01", "") == nil || validateContract("PKWT", "2026-06-01", "2026-01-01") == nil {
		t.Fatal("PKWT wajib punya tanggal berakhir yang valid")
	}
	if validateContract("PKWT", "2026-01-01", "2026-12-31") != nil {
		t.Fatal("PKWT sah ditolak")
	}
	at := time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC) // 10:00 WIB
	orders := []models.Order{
		{PaidBy: "a", PaymentStatus: "paid", Status: "selesai", PaidAt: &at, Total: 30000},
		{PaidBy: "a", PaymentStatus: "paid", Status: "batal", PaidAt: &at, Total: 99000},
		{PaidBy: "b", PaymentStatus: "paid", Status: "selesai", PaidAt: &at, Total: 5000},
	}
	att := []attendance{{UserUID: "a", Date: "2026-12-10", Late: true, Overtime: 30}, {UserUID: "a", Date: "2026-11-30"}}
	tx, rev, present, late, ot := performanceMetrics(orders, att, "a", "2026-12")
	if tx != 1 || rev != 30000 || present != 1 || late != 1 || ot != 30 {
		t.Fatalf("metrik salah: %d %d %d %d %d", tx, rev, present, late, ot)
	}
}
