package handlers

import (
	"net"
	"testing"
)

func TestBlockedIP(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "192.168.0.5", "169.254.169.254", "::1", "0.0.0.0"} {
		if !blockedIP(net.ParseIP(ip)) {
			t.Errorf("%s harus diblokir", ip)
		}
	}
	if blockedIP(net.ParseIP("8.8.8.8")) {
		t.Error("alamat publik tidak boleh diblokir")
	}
	if digest("a") == digest("b") || len(digest("a")) != 64 {
		t.Error("digest salah")
	}
}
