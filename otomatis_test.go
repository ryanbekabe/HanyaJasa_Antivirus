package main

import (
	"os"
	"path/filepath"
	"testing"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// Pintasan bersih yang menuju program berbahaya (dan sebaliknya) harus dilaporkan berbahaya.
func TestPeriksaOtomatisPintasan(t *testing.T) {
	l, err := layananBaru(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	bersih, jahat := filepath.Join(d, "bersih.exe"), filepath.Join(d, "jahat.exe")
	os.WriteFile(bersih, []byte("aman"), 0o644)
	os.WriteFile(jahat, []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$"+"EICAR-STANDARD-"+"ANTIVIRUS-TEST-FILE!$H+H*"), 0o644)
	for _, k := range []struct {
		tujuan, lnk string
		mau         string
	}{{jahat, bersih, mesin.Berbahaya}, {bersih, jahat, mesin.Berbahaya}, {bersih, bersih, mesin.Bersih}} {
		p, _, h := l.periksaOtomatis(sistem.Temuan{Perintah: `"` + k.tujuan + `" -x`, Pintasan: k.lnk})
		if h.Tingkat != k.mau || p != k.tujuan {
			t.Errorf("%s lewat %s: %s %+v", k.tujuan, k.lnk, p, h)
		}
	}
}
