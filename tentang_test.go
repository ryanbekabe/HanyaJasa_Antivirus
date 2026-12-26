package main

import (
	"slices"
	"strings"
	"testing"

	"hanyajasa/antivirus/sistem"
)

func TestTentang(t *testing.T) {
	s := teksTentang(judul+"\nKomputer terlindungi", 1234, "2026-12-26 08:00", true)
	for _, x := range []string{"Versi " + Versi, "Keadaan: Komputer terlindungi", "1234 (diperbarui: 2026-12-26 08:00)", "semua akun", penyedia, situsWeb} {
		if !strings.Contains(s, x) {
			t.Errorf("tidak memuat %q:\n%s", x, s)
		}
	}
	if s := teksTentang("", -1, "", false); !strings.Contains(s, "Tanda virus: tidak diketahui") || !strings.Contains(s, "akun ini saja") {
		t.Error(s)
	}
	if s := teksTentang("", 5, "", false); !strings.Contains(s, "belum pernah") {
		t.Error(s)
	}
	// ikon mode service
	ada := func(m []sistem.MenuTray) bool {
		return slices.ContainsFunc(m, func(x sistem.MenuTray) bool { return x.ID == menuTentang && x.Teks != "" && !x.Mati })
	}
	if !ada((&baki{}).menu()) {
		t.Error("menu Tentang tidak ada di ikon mode service")
	}
}
