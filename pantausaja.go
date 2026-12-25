package main

import (
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"hanyajasa/antivirus/mesin"
	"hanyajasa/antivirus/sistem"
)

// Mode Pantau Saja: ancaman tetap dicari dan dilaporkan, tetapi aplikasi tidak mematikan, membekukan, atau mengarantina
// apa pun sendiri. Tindakan yang dipilih pengguna tetap berjalan. Untuk komputer yang tidak boleh terganggu salah deteksi.

const ketPantauSaja = "Mode Pantau Saja: hanya dilaporkan, belum ditindak."

// tindakan adalah pengaturan yang berlaku saat aplikasi hendak bertindak sendiri. Pilihan asli pengguna tidak diubah,
// jadi berlaku lagi setelah mode ini dimatikan. Setiap tindakan otomatis baru harus memeriksa hasil fungsi ini.
func (k Konfigurasi) tindakan() Konfigurasi {
	if k.PantauSaja {
		k.KarantinaOtomatis, k.KarantinaMencurigakan, k.MatikanVirus, k.PerilakuBekukan = false, false, false, false
	}
	return k
}

func (l *Layanan) aturPantauSaja(aktif bool) string {
	if err := l.kfg.Ubah(func(k *Konfigurasi) { k.PantauSaja = aktif }); err != nil {
		return "Mode Pantau Saja gagal disimpan: " + err.Error()
	}
	if !aktif {
		return "Mode Pantau Saja DIMATIKAN: ancaman ditindak lagi sesuai pengaturan"
	}
	pesan := "Mode Pantau Saja AKTIF: ancaman hanya dilaporkan"
	beku := 0
	for _, t := range l.daftarVirus() {
		beku += t.hitung(pelakuBeku)
	}
	if a := l.alarmRansomware(); a != nil {
		beku += len(a.masihBeku())
	}
	if beku > 0 {
		pesan += fmt.Sprintf(". %d proses yang sudah dibekukan tetap menunggu keputusan Anda di Ringkasan", beku)
	}
	return pesan
}

func kunciProses(p ProsesVirus) string { return fmt.Sprint(p.PID, "-", p.Mulai) }

// laporVirus mencatat program terdeteksi yang sedang berjalan tanpa menyentuh prosesnya. Dipanggil tiap putaran, jadi
// hanya proses yang belum pernah dilaporkan yang dikabarkan. false = daftar proses tidak terbaca.
func (l *Layanan) laporVirus(h mesin.Hasil) bool {
	l.virus.kerja.Lock()
	defer l.virus.kerja.Unlock()
	semua, err := basmiSistem.daftar()
	if err != nil {
		return false
	}
	t := l.catatanVirus(h)
	semula, baru := t.Status, 0
	lama := slices.Clone(t.Proses) // buangSelesai mengosongkan larik aslinya
	t.buangSelesai()
	for _, p := range sistem.PohonProses(semua, h.Jalur, false, l.exe) {
		x := ProsesVirus{PID: p.PID, Mulai: p.Mulai, Jalur: p.Jalur, Nama: filepath.Base(strings.ReplaceAll(p.Jalur, `\`, "/")), Status: pelakuJalan}
		sama := func(y ProsesVirus) bool { return kunciProses(x) == kunciProses(y) }
		if slices.ContainsFunc(t.Proses, sama) || l.virus.ditutup[kunciProses(x)] { // masih beku, atau catatannya sudah ditutup
			continue
		}
		if !slices.ContainsFunc(lama, sama) {
			baru++
		}
		t.Proses = append(t.Proses, x)
	}
	if baru == 0 {
		return true
	}
	if t.hitung(pelakuBeku) == 0 {
		t.Status, t.Ket = pelakuJalan, ketPantauSaja+" Pilih Matikan & karantina bila Anda tidak mengenalnya."
	}
	t.Kali++
	l.kabarkanVirus(t, "program berjalan", semula != t.Status)
	l.cariStartupVirus(t.ID, t.Jalur)
	return true
}

// pantauPelaku mengisi keadaan pelaku ransomware tanpa membekukannya.
func pantauPelaku(p *Pelaku, kejadian time.Time) {
	p.Status, p.Ket = pelakuJalan, ketPantauSaja+" Program ini masih bisa mengubah berkas Anda."
	semua, err := basmiSistem.daftar()
	if err != nil {
		return
	}
	i := slices.IndexFunc(semua, func(x sistem.Proses) bool {
		return x.PID == p.PID && samaJalur(x.Jalur, p.Jalur) && !time.Unix(0, x.Mulai).After(kejadian)
	})
	if i < 0 {
		p.Status, p.Ket = pelakuBerakhir, ""
		return
	}
	p.Mulai = semua[i].Mulai
}

// cliPantauSaja mengatur mode ini tanpa dasbor, juga sebelum aplikasi dipasang.
func cliPantauSaja(dir string, arg []string) {
	c, err := klienDari(dir)
	if err != nil {
		gagal(err)
	}
	s, galat := c.status()
	jalan := galat == nil
	if !jalan {
		if x, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(c.port), time.Second); err == nil {
			x.Close() // mengubah berkasnya sekarang akan ditimpa lagi oleh aplikasi yang berjalan
			gagal(fmt.Errorf("aplikasi yang berjalan tidak menjawab: %w", galat))
		}
	}
	k, err := bukaKonfigurasi(dir)
	if err != nil {
		gagal(err)
	}
	aktif := k.Ambil().PantauSaja
	if jalan {
		aktif = s.PantauSaja
	}
	if len(arg) > 0 {
		aktif = strings.EqualFold(arg[0], "nyala")
		if !aktif && !strings.EqualFold(arg[0], "mati") {
			gagal(fmt.Errorf("pakai: hjav.exe pantau-saja nyala|mati"))
		}
		if jalan {
			err = c.panggil("POST", "/api/atur", map[string]any{"fitur": "pantau_saja", "aktif": aktif}, nil)
		} else {
			err = k.Ubah(func(k *Konfigurasi) { k.PantauSaja = aktif })
		}
		if err != nil {
			gagal(err)
		}
	}
	fmt.Println("Mode Pantau Saja:", map[bool]string{true: "nyala", false: "mati"}[aktif])
}
