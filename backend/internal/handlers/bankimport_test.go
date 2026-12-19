package handlers

import (
	"testing"
	"time"
)

func TestParseAndMatchStatement(t *testing.T) {
	for in, want := range map[string]int64{"1.500.000,00": 1500000, "1,500,000.00": 1500000, "Rp 25.000": 25000, "-12.500": -12500, "(40.000)": -40000, "1500000": 1500000} {
		if got, ok := parseAmount(in); !ok || got != want {
			t.Errorf("%q = %d (%v), mau %d", in, got, ok, want)
		}
	}
	csvText := "Tanggal;Keterangan;Keluar;Masuk\n17/12/2026;QRIS WARKOP;0;50.000,00\n18/12/2026;BIAYA ADMIN;2.500;0\n"
	st, err := parseStatement(csvText)
	if err != nil || len(st) != 2 || st[0].Amount != 50000 || st[1].Amount != -2500 {
		t.Fatalf("hasil parse salah: %+v %v", st, err)
	}
	book := []bankLine{
		{Key: "a", Date: time.Date(2026, 12, 17, 10, 0, 0, 0, wibZone), Amount: 50000},
		{Key: "b", Date: time.Date(2026, 12, 1, 10, 0, 0, 0, wibZone), Amount: 50000},
		{Key: "c", Date: time.Date(2026, 12, 18, 10, 0, 0, 0, wibZone), Amount: 50000, Cleared: true},
	}
	keys, unmatched := matchStatement(st, book)
	if len(keys) != 1 || keys[0] != "a" || len(unmatched) != 1 || unmatched[0].Amount != -2500 {
		t.Fatalf("pencocokan salah: %v %v", keys, unmatched)
	}
	if _, err := parseStatement("Tanggal,Ket,Jumlah\nbukan-tanggal,x,1000\n17/12/2026,y,5000\n"); err == nil {
		t.Fatal("tanggal rusak di tengah berkas harus ditolak")
	}
}
