package handlers

import "testing"

func TestLineDiscount(t *testing.T) {
	if got := lineDiscount(20000, 3, 10); got != 6000 {
		t.Fatalf("diskon 10%% atas 3x20000 = %d", got)
	}
	if got := lineDiscount(333, 1, 50); got != 166 {
		t.Fatalf("pembulatan ke bawah = %d", got)
	}
	if lineDiscount(20000, 2, 0) != 0 || lineDiscount(20000, 1, 100) != 20000 {
		t.Fatal("diskon 0 dan 100 persen salah")
	}
}
