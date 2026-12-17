package handlers

import "testing"

func TestSerialAndReorder(t *testing.T) {
	if validSerials([]string{"SN-001", "SN_002"}) != nil {
		t.Fatal("nomor seri sah ditolak")
	}
	if validSerials([]string{"SN-001", "SN-001"}) == nil {
		t.Fatal("nomor seri kembar harus ditolak")
	}
	if validSerials([]string{"a/b"}) == nil || validSerials([]string{"ab"}) == nil {
		t.Fatal("karakter berbahaya atau terlalu pendek harus ditolak")
	}
	if suggestQty(200, 300, 1000) != 500 || suggestQty(50, 0, 0) != 0 || suggestQty(900, 300, 1000) >= 0 {
		t.Fatal("saran pemesanan salah")
	}
}
