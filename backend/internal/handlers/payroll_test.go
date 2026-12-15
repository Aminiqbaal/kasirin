package handlers

import "testing"

func TestComputeSlip(t *testing.T) {
	p := payProfile{Base: 3_000_000, Allowance: 500_000, Meal: 20_000, OvertimeRate: 15_000, LatePenalty: 10_000, BPJS: 3, Tax: 1}
	s := computeSlip(p, 20, 2, 60, 0)
	// bruto 3.915.000; potongan 105.000 + 39.150 + 20.000
	if s.Gross != 3_915_000 || s.Net != 3_750_850 {
		t.Fatalf("bruto %d, bersih %d", s.Gross, s.Net)
	}
	if u := computeSlip(p, 20, 0, 0, 1); u.Deduct != 105_000+39_000+115_384 {
		t.Fatalf("potongan izin salah: %d", u.Deduct)
	}
}
