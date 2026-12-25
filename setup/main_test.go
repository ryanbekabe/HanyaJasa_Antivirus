package main

import "testing"

func TestBacaPilihan(t *testing.T) {
	for _, x := range []struct {
		arg []string
		mau pilihan
		ok  bool
	}{
		{nil, pilihan{}, true},
		{[]string{"/S"}, pilihan{senyap: true}, true},
		{[]string{"--silent"}, pilihan{senyap: true}, true},
		{[]string{"/kerja", `C:\Users\Ani B\AppData`, `PC\Ani B`, "/S"}, pilihan{senyap: true, kerja: true, dir: `C:\Users\Ani B\AppData`, pengguna: `PC\Ani B`}, true},
		{[]string{"/kerja", "x"}, pilihan{}, false},
		{[]string{"/S", "/SERVICE", "/PANTAU-SAJA"}, pilihan{senyap: true, service: true, pantauSaja: true}, true},
		{[]string{"/S", "/lengkap"}, pilihan{senyap: true, lengkap: true}, true},
		{[]string{"/hapus"}, pilihan{}, false},
	} {
		if p, ok := bacaPilihan(x.arg); ok != x.ok || ok && p != x.mau {
			t.Errorf("%q: %+v %v", x.arg, p, ok)
		}
	}
}

func TestKodeDari(t *testing.T) {
	for k, mau := range map[int]int{0: 0, 3010: 3010, 2: kodeGagal, -1: kodeGagal} {
		if h := kodeDari(k); h != mau {
			t.Errorf("%d: %d, mau %d", k, h, mau)
		}
	}
}
