package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

func nyalakanPantauSaja(t *testing.T, l *Layanan) {
	t.Helper()
	// pengaturan paling galak: tidak satu pun boleh berlaku
	l.kfg.Ubah(func(k *Konfigurasi) {
		k.KarantinaOtomatis, k.KarantinaMencurigakan, k.MatikanVirus, k.PerilakuBekukan = true, true, true, true
	})
	if p := l.aturPantauSaja(true); !strings.Contains(p, "AKTIF") {
		t.Fatal(p)
	}
}

func TestPantauSajaVirusBerjalan(t *testing.T) {
	for _, bobot := range []string{"100", "70"} { // Berbahaya dan Mencurigakan
		l, k := layananUji(t), pasangPalsu(t)
		nyalakanPantauSaja(t, l)
		j, _ := virusUji(t, l, "jahat.exe", bobot)
		k.p[50001] = sistem.Proses{PID: 50001, Jalur: j, Mulai: 10}
		putar := func() { l.catatProgram(context.Background(), []string{j}, 0); l.virus.latar.Wait() }
		putar()
		putar() // putaran berikutnya tidak melaporkan proses yang sama lagi
		d := l.daftarVirus()
		if len(k.jejak) != 0 || len(k.p) != 1 || len(l.karantina.Daftar()) != 0 {
			t.Fatalf("bobot %s: ada tindakan: %v", bobot, k.jejak)
		}
		if _, err := os.Stat(j); err != nil {
			t.Fatal("berkasnya disentuh:", err)
		}
		if len(d) != 1 || d[0].Status != pelakuJalan || d[0].Kali != 1 || len(d[0].Proses) != 1 || !strings.Contains(d[0].Ket, "Mode Pantau Saja") {
			t.Fatalf("bobot %s: %+v", bobot, d)
		}

		// catatan yang ditutup tidak muncul lagi untuk proses yang sama, tetapi muncul untuk proses baru
		if _, err := l.tindakVirus(d[0].ID, "tutup"); err != nil {
			t.Fatal(err)
		}
		putar()
		if n := len(l.daftarVirus()); n != 0 {
			t.Fatal("catatan yang ditutup muncul lagi")
		}
		k.p[50002] = sistem.Proses{PID: 50002, Jalur: j, Mulai: 20}
		putar()
		if d = l.daftarVirus(); len(d) != 1 || len(d[0].Proses) != 1 || d[0].Proses[0].PID != 50002 {
			t.Fatalf("proses baru tidak dilaporkan: %+v", d)
		}

		// pilihan pengguna tetap dijalankan
		if _, err := l.tindakVirus(d[0].ID, "matikan"); err != nil {
			t.Fatal(err)
		}
		l.virus.latar.Wait()
		if d = l.daftarVirus(); len(k.p) != 0 || d[0].Status != pelakuMati || d[0].Karantina == "" {
			t.Fatalf("tidak dimatikan: %+v", d)
		}
	}
}

func TestPantauSajaIzinkan(t *testing.T) {
	l, k := layananUji(t), pasangPalsu(t)
	nyalakanPantauSaja(t, l)
	j, h := virusUji(t, l, "simrs.exe", "100")
	k.p[50001] = sistem.Proses{PID: 50001, Jalur: j, Mulai: 10}
	l.catatProgram(context.Background(), []string{j}, 0)
	if _, err := l.tindakVirus(l.daftarVirus()[0].ID, "lanjut"); err != nil {
		t.Fatal(err)
	}
	l.aturPantauSaja(false)
	l.catatProgram(context.Background(), []string{j}, 0)
	if len(k.p) != 1 || len(k.jejak) != 0 || l.kfg.Ambil().HashDiizinkan[0] != h.SHA256 {
		t.Errorf("program yang diizinkan ditindak setelah mode dimatikan: %v", k.jejak)
	}
}

// Program yang sudah dilaporkan dan belum diputuskan pengguna ditindak setelah mode dimatikan.
func TestPantauSajaDimatikan(t *testing.T) {
	l, k := layananUji(t), pasangPalsu(t)
	nyalakanPantauSaja(t, l)
	j, _ := virusUji(t, l, "jahat.exe", "100")
	k.p[50001] = sistem.Proses{PID: 50001, Jalur: j, Mulai: 10}
	putar := func() { l.catatProgram(context.Background(), []string{j}, 0); l.virus.latar.Wait() }
	putar()
	if d := l.daftarVirus(); len(k.p) != 1 || len(d) != 1 || d[0].Status != pelakuJalan {
		t.Fatalf("seharusnya hanya dilaporkan: %+v", d)
	}
	l.aturPantauSaja(false)
	putar()
	if d := l.daftarVirus(); len(k.p) != 0 || len(d) != 1 || d[0].Status != pelakuMati || len(l.karantina.Daftar()) != 1 {
		t.Errorf("tidak ditindak setelah mode dimatikan: %+v", d)
	}
}

// Pengawas program dan pemantau folder bisa menemukan berkas yang sama bersamaan; yang kalah cepat tidak boleh mengabarkan
// kegagalan.
func TestTanganiSudahDikarantina(t *testing.T) {
	l, _ := layananUji(t), pasangPalsu(t)
	l.kfg.Ubah(func(k *Konfigurasi) { k.KarantinaOtomatis = true })
	j, h := virusUji(t, l, "jahat.exe", "100")
	it, err := l.karantina.Masukkan(j, h.Ancaman, h.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	n := len(l.daftarPeristiwa())
	l.tangani(&h, "uji", false)
	if p := l.daftarPeristiwa(); len(p) != n || !strings.Contains(strings.Join(h.Alasan, " "), "karantina:"+it.ID) {
		t.Errorf("dikabarkan dua kali: %+v %v", p, h.Alasan)
	}

	// hilang tanpa pernah dikarantina: tetap dilaporkan, bukan sebagai kegagalan
	_, h = virusUji(t, l, "lain.exe", "100")
	os.Remove(h.Jalur)
	l.tangani(&h, "uji", false)
	if p := fmt.Sprint(l.daftarPeristiwa()); !strings.Contains(p, "berkasnya sudah tidak ada") || strings.Contains(p, "GAGAL") {
		t.Error(p)
	}
}

// Berkas yang ditemukan pemindaian; setelah mode dimatikan, pengaturan semula berlaku lagi.
func TestPantauSajaBerkas(t *testing.T) {
	l, k := layananUji(t), pasangPalsu(t)
	nyalakanPantauSaja(t, l)
	j, h := virusUji(t, l, "jahat.exe", "100")
	k.p[50001] = sistem.Proses{PID: 50001, Jalur: j, Mulai: 10}
	l.tangani(&h, "uji", false)
	if _, err := os.Stat(j); err != nil || len(l.karantina.Daftar()) != 0 || len(k.jejak) != 0 {
		t.Fatal("berkas ditindak", err, k.jejak)
	}
	if p := l.daftarPeristiwa(); !strings.Contains(p[0].Pesan+p[len(p)-1].Pesan, "Mode Pantau Saja") {
		t.Errorf("tidak dilaporkan: %+v", p)
	}
	l.aturPantauSaja(false)
	l.tangani(&h, "uji", false)
	if _, err := os.Stat(j); !os.IsNotExist(err) || len(l.karantina.Daftar()) != 1 || len(k.p) != 0 {
		t.Error("tidak ditindak setelah mode dimatikan")
	}
}

func TestPantauSajaPerilaku(t *testing.T) {
	l, k := layananUji(t), pasangPalsu(t)
	nyalakanPantauSaja(t, l)
	lahir := awasiPalsu(t, l, k, sistem.TTTanpa)
	lahir(60001, 1, `C:\Users\Budi\pemeras.exe`, "pemeras")
	lahir(60002, 60001, cmdUji, hapus)
	tunggu(t, "peringatan", func() bool { return len(l.daftarVirus()) == 1 })
	if v := l.daftarVirus()[0]; v.Status != pelakuJalan || len(k.jejak) != 0 {
		t.Fatalf("%+v %v", v, k.jejak)
	}
}

func TestPantauSajaRansomware(t *testing.T) {
	w := tiruWindows(t)
	l, f := perisaiUji(t)
	nyalakanPantauSaja(t, l)
	jahat := tulis(t, filepath.Join(filepath.Dir(f[0]), "jahat.exe"), "MZ program jahat")
	lama := basmiSistem
	t.Cleanup(func() { basmiSistem = lama })
	basmiSistem.daftar = func() (o []sistem.Proses, _ error) {
		for pid, s := range w.keadaan {
			if s != "mati" {
				o = append(o, sistem.Proses{PID: pid, Jalur: jahat, Mulai: int64(pid) * 1e15})
			}
		}
		return o, nil
	}
	serang := func(pid int, hidup bool) bool {
		if hidup {
			w.keadaan[pid] = "jalan"
		}
		u := l.kfg.Ambil().Umpan
		w.jejak = []sistem.JejakTulis{{Waktu: time.Now().Add(time.Second), PID: pid, Jalur: jahat, Berkas: u[1]}}
		tulis(t, u[1], "terenkripsi")
		return l.periksaUmpan(time.Now())
	}
	if !serang(10, true) {
		t.Fatal("tidak ada alarm")
	}
	p := l.alarmRansomware().Pelaku
	if len(p) != 1 || p[0].Status != pelakuJalan || p[0].Mulai != 10*1e15 || w.keadaan[10] != "jalan" || !strings.Contains(p[0].Ket, "Mode Pantau Saja") {
		t.Fatalf("%+v %v", p, w.keadaan)
	}
	if _, err := l.tindakPelaku(1, "matikan"); err != nil || w.keadaan[10] != "mati" {
		t.Fatal("pilihan pengguna tidak dijalankan:", err)
	}
	tulis(t, jahat, "MZ program jahat") // dikarantina tadi
	if _, err := l.selesaiRansomware(); err != nil {
		t.Fatal(err)
	}

	if !serang(11, true) {
		t.Fatal("tidak ada alarm kedua")
	}
	if _, err := l.tindakPelaku(1, "lanjut"); err != nil || w.keadaan[11] != "jalan" {
		t.Fatal(err)
	}
	if _, err := l.selesaiRansomware(); err != nil {
		t.Fatal(err)
	}
	if serang(12, true) || l.alarmRansomware() != nil {
		t.Error("program yang diizinkan tetap menimbulkan alarm")
	}
	if mesin.PeriksaUmpan(l.kfg.Ambil().Umpan[1]) != mesin.UmpanUtuh {
		t.Error("umpan tidak dipasang lagi")
	}
	l.kfg.Ubah(func(k *Konfigurasi) { k.RansomDiizinkan = nil })
	if !serang(13, false) || l.alarmRansomware().Pelaku[0].Status != pelakuBerakhir {
		t.Error("proses yang sudah berakhir harus dilaporkan berakhir")
	}
}

func TestPantauSajaIkonDanCLI(t *testing.T) {
	l := layananUji(t)
	l.kfg.Ubah(func(k *Konfigurasi) { k.FolderPantau = nil; k.WebAktif, k.IPAktif = true, true })
	l.aturPantau(true)
	defer l.aturPantau(false)
	l.aturPantauSaja(true)
	if w, ket := l.keadaan(); w != sistem.Kuning || !strings.Contains(ket, "Mode Pantau Saja") {
		t.Error(w, ket)
	}
	// sebelum aplikasi dipasang: berkas pengaturannya belum ada
	d := t.TempDir()
	k, _ := bukaKonfigurasi(d)
	k.Ubah(func(k *Konfigurasi) { k.Port = 1 }) // tidak ada yang mendengarkan di sini
	cliPantauSaja(d, []string{"nyala"})
	k, err := bukaKonfigurasi(d)
	if err != nil || !k.Ambil().PantauSaja || !k.Ambil().KarantinaOtomatis || k.Ambil().tindakan().KarantinaOtomatis {
		t.Error("pengaturan dari baris perintah tidak tersimpan", err)
	}
}
