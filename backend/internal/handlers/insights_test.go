package handlers

import "testing"

func TestLinearForecast(t *testing.T) {
	got := linearForecast([]int64{10, 20, 30}, 2)
	if got[0] != 40 || got[1] != 50 {
		t.Fatalf("ramalan = %v, mau [40 50]", got)
	}
	if f := linearForecast([]int64{30, 20, 10}, 3); f[2] != 0 {
		t.Fatalf("ramalan tidak boleh negatif: %v", f)
	}
}
