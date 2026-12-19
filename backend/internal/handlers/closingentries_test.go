package handlers

import (
	"testing"
	"time"
)

func TestClosingEntries(t *testing.T) {
	d := time.Date(2026, 11, 10, 12, 0, 0, 0, wibZone)
	lines := []journal{
		{Date: d, Debit: "101", Credit: "401", Amount: 100000},
		{Date: d, Debit: "601", Credit: "101", Amount: 40000},
		{Date: d.AddDate(0, 1, 0), Debit: "101", Credit: "401", Amount: 999},       // bulan lain
		{Date: d, Debit: "401", Credit: "302", Amount: 1, Closing: "2026-11"},      // penutup lama diabaikan
	}
	got := closingEntries(lines, "2026-11")
	if len(got) != 2 || got[0].Debit != "401" || got[0].Credit != "302" || got[0].Amount != 100000 ||
		got[1].Debit != "302" || got[1].Credit != "601" || got[1].Amount != 40000 {
		t.Fatalf("jurnal penutup salah: %+v", got)
	}
	if got[0].Date.In(wibZone).Format("2006-01-02") != "2026-11-30" {
		t.Fatalf("tanggal penutup = %v", got[0].Date)
	}
}
