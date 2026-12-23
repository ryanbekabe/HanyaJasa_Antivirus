package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"hanyajasa/antivirus/sistem"
)

func TestAkhiriProses(t *testing.T) {
	t.Setenv("SystemRoot", `C:\Windows`)
	l, k := layananUji(t), pasangPalsu(t)
	lama := daftarRinci
	t.Cleanup(func() { daftarRinci = lama })
	isi := func() {
		k.p, k.jejak = map[int]sistem.Proses{}, nil
		d := []sistem.ProsesRinci{
			{PID: 50001, Jalur: `C:\x\induk.exe`, Mulai: 1},
			{PID: 50002, Induk: 50001, Jalur: `C:\x\anak.exe`, Mulai: 2},
			{PID: 50003, Induk: 50002, Jalur: `C:\x\cucu.exe`, Mulai: 3},
			{PID: 50004, Induk: 50001, Jalur: `C:\Windows\explorer.exe`, Mulai: 4},
			{PID: 50005, Induk: 50004, Jalur: `C:\x\milik-pengguna.exe`, Mulai: 5}, // jangan menembus explorer
			{PID: 50006, Induk: 50001, Jalur: l.exe, Mulai: 6},
			{PID: 50007, Induk: 50001, Jalur: `C:\x\bungsu.exe`, Mulai: 7},
			{PID: 50008, Jalur: `C:\x\lain.exe`, Mulai: 8},
			{PID: os.Getpid(), Jalur: `C:\x\uji.exe`, Mulai: 9},
		}
		for i := range d {
			d[i].Nama = d[i].Jalur[strings.LastIndexAny(d[i].Jalur, `\/`)+1:]
			k.p[d[i].PID] = sistem.Proses{PID: d[i].PID, Mulai: d[i].Mulai}
		}
		daftarRinci = func() ([]sistem.ProsesRinci, error) { return sistem.SusunPohon(d), nil }
	}
	panggil := func(pid int, mulai int64, anak bool) (int, string) {
		w := httptest.NewRecorder()
		l.rute().ServeHTTP(w, httptest.NewRequest("POST", "/api/program/akhiri", strings.NewReader(fmt.Sprintf(`{"pid":%d,"mulai":"%d","anak":%v}`, pid, mulai, anak))))
		return w.Code, w.Body.String()
	}
	isi()
	for _, x := range [][2]int64{{50004, 4}, {50006, 6}, {int64(os.Getpid()), 9}, {50001, 99}, {50001, 0}, {1, 1}} {
		if kode, b := panggil(int(x[0]), x[1], true); kode != 409 || len(k.jejak) > 0 {
			t.Error("harus ditolak:", x, kode, b, k.jejak)
		}
	}
	if kode, b := panggil(50001, 1, false); kode != 200 || strings.Join(k.jejak, " ") != "mati 50001" {
		t.Error(kode, b, k.jejak)
	}
	isi()
	if kode, b := panggil(50001, 1, true); kode != 200 || strings.Join(k.jejak, " ") != "mati 50001 mati 50002 mati 50003 mati 50007" || !strings.Contains(b, "4 proses") {
		t.Error(kode, b, k.jejak)
	}
	isi()
	k.kebal[50002] = true
	if kode, b := panggil(50001, 1, true); kode != 409 || !strings.Contains(b, "3 proses diakhiri, 1 gagal: anak.exe") {
		t.Error(kode, b)
	}
	d, err := l.pohonProgram()
	if err != nil || d[0].Lindung || d[0].Windows || !d[3].Lindung || !d[3].Windows || !d[5].Lindung {
		t.Errorf("%+v %v", d, err)
	}
}
