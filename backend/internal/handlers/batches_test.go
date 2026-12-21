package handlers

import (
	"testing"
	"time"
)

func TestPlanFIFO(t *testing.T) {
	d := func(day int) time.Time { return time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC) }
	list := []stockBatch{
		{ID: "tanpa", Qty: 100, ReceivedAt: d(1)},
		{ID: "lambat", Qty: 100, ReceivedAt: d(2), Expiry: "2027-03-01"},
		{ID: "cepat", Qty: 50, ReceivedAt: d(5), Expiry: "2027-01-01"},
	}
	got := planFIFO(list, 120)
	if len(got) != 2 || got[0].ID != "cepat" || got[0].Left != 0 || got[1].ID != "lambat" || got[1].Left != 30 {
		t.Fatalf("urutan pakai salah: %v", got)
	}
	if len(planFIFO(list, 0)) != 0 {
		t.Fatal("qty nol tidak boleh memotong batch")
	}
}
