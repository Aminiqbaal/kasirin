package handlers

import (
	"testing"
	"time"
)

func TestJournalKey(t *testing.T) {
	l := journal{Date: time.Unix(1700000000, 0), Note: "Penjualan x", Debit: "102", Credit: "401", Amount: 50000}
	if journalKey(l, 1) != journalKey(l, 1) {
		t.Fatal("kunci harus stabil")
	}
	if journalKey(l, 1) == journalKey(l, 2) {
		t.Fatal("baris kembar harus punya kunci berbeda")
	}
	l.Amount = 50001
	if journalKey(l, 1) == journalKey(journal{Date: l.Date, Note: l.Note, Debit: "102", Credit: "401", Amount: 50000}, 1) {
		t.Fatal("jumlah berbeda harus beda kunci")
	}
}
