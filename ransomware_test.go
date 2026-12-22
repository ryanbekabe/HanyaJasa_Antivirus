package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/mesin"
)

func perisaiUji(t *testing.T) (*Layanan, []string) {
	t.Helper()
	l := layananUji(t)
	d := t.TempDir()
	f := []string{filepath.Join(d, "Desktop"), filepath.Join(d, "Documents")}
	for _, x := range f {
		os.Mkdir(x, 0o755)
	}
	a, b := folderUmpan, programJalan
	t.Cleanup(func() { folderUmpan, programJalan = a, b })
	folderUmpan = func() []string { return append([]string{filepath.Join(d, "tidak-ada")}, f...) }
	programJalan = func() ([]string, error) { return nil, nil }
	if _, err := l.aturRansomware(true); err != nil {
		t.Fatal(err)
	}
	if u := l.kfg.Ambil().Umpan; len(u) != 4 {
		t.Fatalf("umpan: %v", u)
	}
	return l, f
}

func TestPerisaiRansomware(t *testing.T) {
	kini := time.Now()
	serangan := map[string]func(t *testing.T, umpan []string){
		"ditimpa": func(t *testing.T, u []string) { tulis(t, u[1], "terenkripsi") }, // umpan terlihat
		"isi diubah di tempat": func(t *testing.T, u []string) { // umpan tersembunyi
			f, err := os.OpenFile(u[0], os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if _, err := f.WriteString("terenkripsi"); err != nil {
				t.Fatal(err)
			}
		},
		"diganti nama": func(t *testing.T, u []string) {
			if err := os.Rename(u[3], u[3]+".locked"); err != nil {
				t.Fatal(err)
			}
		},
		"hilang di dua folder": func(t *testing.T, u []string) { os.Remove(u[0]); os.Remove(u[2]) },
	}
	for nama, serang := range serangan {
		t.Run(nama, func(t *testing.T) {
			l, _ := perisaiUji(t)
			if l.periksaUmpan(kini) {
				t.Fatal("alarm tanpa serangan")
			}
			for _, j := range l.kfg.Ambil().Umpan {
				if h := l.pemindai.PindaiBerkas(j); h.Ancam() {
					t.Fatalf("umpan terdeteksi mesin sendiri: %+v", h)
				}
			}
			l.kfg.Ubah(func(k *Konfigurasi) { k.CatatProgram = true })
			lama, baru := filepath.Join(l.dir, "..", "lama.exe"), filepath.Join(l.dir, "..", "baru.exe")
			l.program.mu.Lock()
			l.muatProgram()
			l.program.d["a"] = &CatatanProgram{Jalur: lama, Pertama: kini.Add(-48 * time.Hour).Format(formatWaktu), Tingkat: mesin.Bersih}
			l.program.mu.Unlock()
			programJalan = func() ([]string, error) { return []string{lama, baru}, nil }

			serang(t, l.kfg.Ambil().Umpan)
			if !l.periksaUmpan(kini) {
				t.Fatal("serangan tidak terdeteksi")
			}
			a := l.alarmRansomware()
			if a == nil || len(a.Dicuriga) != 1 || a.Dicuriga[0] != baru {
				t.Fatalf("alarm: %+v", a)
			}
			if _, ket := l.keadaan(); !strings.Contains(ket, "RANSOMWARE") {
				t.Fatal("ikon tidak memperingatkan:", ket)
			}
			if l.periksaUmpan(kini) {
				t.Fatal("alarm berulang")
			}
			if _, err := l.selesaiRansomware(); err != nil {
				t.Fatal(err)
			}
			if l.alarmRansomware() != nil {
				t.Fatal("alarm belum tertutup")
			}
			if nama != "diganti nama" && l.periksaUmpan(kini) {
				t.Fatal("alarm lagi setelah umpan baru dipasang")
			}
		})
	}
}

func TestUmpanTerhapusSatuFolder(t *testing.T) {
	l, f := perisaiUji(t)
	u := l.kfg.Ambil().Umpan
	os.Remove(u[0])
	os.Remove(u[1])
	kini := time.Now()
	if l.periksaUmpan(kini) || mesin.PeriksaUmpan(u[0]) != mesin.UmpanHilang {
		t.Fatal("penghapusan di satu folder dianggap serangan atau langsung dipasang lagi")
	}
	if l.periksaUmpan(kini.Add(2*tungguUmpan)) || mesin.PeriksaUmpan(u[0]) != mesin.UmpanUtuh || mesin.PeriksaUmpan(u[1]) != mesin.UmpanUtuh {
		t.Fatal("umpan tidak dipasang lagi")
	}
	dok := tulis(t, filepath.Join(f[0], "skripsi.docx"), "milik pengguna")
	if _, err := l.aturRansomware(false); err != nil {
		t.Fatal(err)
	}
	for _, x := range f {
		d, _ := os.ReadDir(x)
		for _, e := range d {
			if filepath.Join(x, e.Name()) != dok {
				t.Fatal("sisa umpan:", e.Name())
			}
		}
	}
	if _, err := os.Stat(dok); err != nil {
		t.Fatal(err)
	}
}

func TestUmpanTidakMenimpa(t *testing.T) {
	l, _ := perisaiUji(t)
	u := l.kfg.Ambil().Umpan[0]
	l.aturRansomware(false)
	tulis(t, u, "berkas lain")
	if _, err := l.aturRansomware(true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(u); string(b) != "berkas lain" || l.periksaUmpan(time.Now()) {
		t.Fatal("berkas pengguna ditimpa atau dianggap umpan")
	}
}

func TestJadwal(t *testing.T) {
	w := func(s string) time.Time {
		x, err := time.ParseInLocation(formatWaktu, s, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	// 23 Des 2026 = Rabu
	for _, u := range []struct {
		j    Jadwal
		kini string
		mau  bool
	}{
		{Jadwal{"", 12, 0, ""}, "2026-12-23 13:00:00", false},
		{Jadwal{jadwalHarian, 12, 0, "2026-12-22 12:00:30"}, "2026-12-23 11:59:00", false},
		{Jadwal{jadwalHarian, 12, 0, "2026-12-22 12:00:30"}, "2026-12-23 12:00:00", true},
		{Jadwal{jadwalHarian, 12, 0, "2026-12-23 12:00:00"}, "2026-12-23 18:00:00", false},
		{Jadwal{jadwalHarian, 12, 0, "2026-12-20 12:00:00"}, "2026-12-23 08:00:00", true}, // terlewat
		{Jadwal{jadwalMingguan, 9, 3, "2026-12-16 09:00:00"}, "2026-12-23 08:59:00", false},
		{Jadwal{jadwalMingguan, 9, 3, "2026-12-16 09:00:00"}, "2026-12-23 09:01:00", true},
		{Jadwal{jadwalMingguan, 9, 5, "2026-12-18 09:05:00"}, "2026-12-23 10:00:00", false},
		{Jadwal{jadwalMingguan, 9, 0, "2026-12-13 09:00:00"}, "2026-12-23 10:00:00", true},
		{Jadwal{jadwalHarian, 12, 0, "2030-01-01 00:00:00"}, "2026-12-23 13:00:00", true}, // jam pernah salah
		{Jadwal{jadwalHarian, 99, 0, ""}, "2026-12-23 13:00:00", false},
	} {
		if u.j.jatuhTempo(w(u.kini)) != u.mau {
			t.Errorf("%+v pada %s: harus %v", u.j, u.kini, u.mau)
		}
	}
	l := layananUji(t)
	if l.aturJadwal(Jadwal{Jenis: "tahunan"}) == nil {
		t.Fatal("jadwal ngawur diterima")
	}
	if err := l.aturJadwal(Jadwal{Jenis: jadwalHarian, Jam: 1}); err != nil || l.kfg.Ambil().Jadwal.jatuhTempo(time.Now()) {
		t.Fatal("jadwal baru langsung jatuh tempo", err)
	}
}
