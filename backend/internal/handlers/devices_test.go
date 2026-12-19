package handlers

import "testing"

func TestDeviceLabelAndID(t *testing.T) {
	ua := "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36"
	if got := deviceLabel(ua); got != "Chrome di Mac" {
		t.Fatalf("label = %q", got)
	}
	if got := deviceLabel("Mozilla/5.0 (iPhone; CPU iPhone OS 17_0) AppleWebKit/605 Version/17 Safari/604"); got != "Safari di iPhone" {
		t.Fatalf("label = %q", got)
	}
	if !devicePattern.MatchString("0123456789abcdef0123456789abcdef") || devicePattern.MatchString("../x") || devicePattern.MatchString("abc") {
		t.Fatal("pola ID perangkat salah")
	}
}
