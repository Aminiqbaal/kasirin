package qris

import (
	"strings"
	"testing"
)

func TestDynamic(t *testing.T) {
	if got := CRC16("123456789"); got != "29B1" {
		t.Fatalf("CRC16 = %s", got)
	}
	base := "000201010211" + "5303360" + "5802ID" + "6304"
	got, err := Dynamic(base+CRC16(base), 25000)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "010212") || !strings.Contains(got, "540525000" + "5802ID") {
		t.Fatalf("payload salah: %s", got)
	}
}
