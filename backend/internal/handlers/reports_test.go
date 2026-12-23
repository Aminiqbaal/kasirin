package handlers

import (
	"testing"
	"time"
)

func TestReportPeriodAndDue(t *testing.T) {
	mon := time.Date(2026, 12, 21, 8, 0, 0, 0, wibZone) // Senin
	if from, to := reportPeriod("harian", mon); from != "2026-12-20" || to != "2026-12-20" {
		t.Fatalf("harian = %s %s", from, to)
	}
	if from, to := reportPeriod("mingguan", mon); from != "2026-12-14" || to != "2026-12-20" {
		t.Fatalf("mingguan = %s %s", from, to)
	}
	first := time.Date(2027, 1, 1, 8, 0, 0, 0, wibZone)
	if from, to := reportPeriod("bulanan", first); from != "2026-12-01" || to != "2026-12-31" {
		t.Fatalf("bulanan = %s %s", from, to)
	}
	if !reportDue("mingguan", mon) || reportDue("mingguan", mon.AddDate(0, 0, 1)) || !reportDue("bulanan", first) || reportDue("bulanan", mon) || !reportDue("harian", mon) {
		t.Fatal("aturan jatuh tempo salah")
	}
}
