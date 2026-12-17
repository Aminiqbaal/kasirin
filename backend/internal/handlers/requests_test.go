package handlers

import "testing"

func TestPlanReturn(t *testing.T) {
	lines := []poLine{{Name: "Gula", Qty: 1000, Received: 600, Returned: 100, Price: 100000}, {Name: "Susu", Qty: 10, Received: 10, Price: 50000}}
	value, total, err := planReturn(lines, []int{200, 2})
	if err != nil || total != 202 || value != 20000+10000 {
		t.Fatalf("nilai %d total %d err %v", value, total, err)
	}
	if _, _, err := planReturn(lines, []int{501, 0}); err == nil {
		t.Fatal("retur melebihi sisa diterima (500) harus ditolak")
	}
	if _, _, err := planReturn(lines, []int{0, 0}); err == nil {
		t.Fatal("retur nol harus ditolak")
	}
	if _, _, err := planReturn(lines, []int{1}); err == nil {
		t.Fatal("jumlah baris tidak cocok harus ditolak")
	}
}
