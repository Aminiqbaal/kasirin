package handlers

import (
	"slices"
	"testing"
)

func TestDeniedFromAndKinds(t *testing.T) {
	got := deniedFrom([]string{"diskon", "pindah"})
	if !slices.Equal(got, []string{"harga", "keuangan", "batal"}) {
		t.Fatalf("daftar larangan = %v", got)
	}
	if len(deniedFrom(allPermissions)) != 0 || len(deniedFrom(nil)) != len(allPermissions) {
		t.Fatal("semua izin atau tanpa izin salah")
	}
	for link, kind := range linkKind {
		found := false
		for _, k := range alertKinds {
			found = found || k[0] == kind
		}
		if !found {
			t.Fatalf("jenis %q untuk %s tidak terdaftar", kind, link)
		}
	}
}
