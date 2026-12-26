package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"hanyajasa/antivirus/sistem"
)

const (
	menuDasbor = iota + 1
	menuPindai
	menuPantau
	menuJeda15
	menuJeda60
	menuPerbarui
	menuVersi
	menuKeluar
	menuTentang
)

// keadaan menentukan warna & keterangan ikon di dekat jam.
func (l *Layanan) keadaan() (sistem.Warna, string) {
	k := l.kfg.Ambil()
	if l.alarmRansomware() != nil {
		return sistem.Merah, judul + "\nKEMUNGKINAN RANSOMWARE — buka dasbor sekarang"
	}
	if len(l.daftarAlarmLAN()) > 0 {
		return sistem.Merah, judul + "\nPeringatan jaringan LAN — klik dua kali untuk memeriksa"
	}
	if l.ancamanBaru.Load() {
		return sistem.Merah, judul + "\nAda ancaman — klik dua kali untuk memeriksa"
	}
	if t := l.jedaHingga(); !t.IsZero() {
		return sistem.Kuning, judul + "\nPerlindungan dijeda sampai " + t.Format("15:04")
	}
	if !l.pantauJalan() {
		return sistem.Kuning, judul + "\nPerlindungan waktu-nyata MATI"
	}
	if win := l.perlindunganWindowsMati(); len(win) > 0 {
		return sistem.Kuning, judul + "\nWindows: " + strings.Join(win, " & ") + " MATI"
	}
	if k.PantauSaja {
		return sistem.Kuning, judul + "\nMode Pantau Saja: ancaman hanya dilaporkan"
	}
	var mati []string
	if !k.WebAktif {
		mati = append(mati, "Perlindungan Web")
	}
	if !k.IPAktif {
		mati = append(mati, "Blokir IP")
	}
	if len(mati) > 0 {
		return sistem.Kuning, judul + "\nBelum aktif: " + strings.Join(mati, ", ")
	}
	return sistem.Hijau, judul + "\nKomputer terlindungi"
}

func barisKedua(s string) string { _, s, _ = strings.Cut(s, "\n"); return s }

func (l *Layanan) menuTray() []sistem.MenuTray {
	_, ket := l.keadaan()
	ket = barisKedua(ket)
	t := l.salinTugas()
	memindai := t != nil && t.Berjalan
	pindai := "Pindai cepat"
	if memindai {
		pindai = "Hentikan pemindaian"
	}
	return []sistem.MenuTray{
		{ID: menuDasbor, Teks: "Buka dasbor"},
		{ID: 99, Teks: ket, Mati: true},
		{},
		{ID: menuPindai, Teks: pindai},
		{ID: menuPerbarui, Teks: "Perbarui tanda virus"},
		{ID: menuVersi, Teks: "Cek versi baru"},
		{},
		{ID: menuPantau, Teks: "Perlindungan waktu-nyata", Centang: l.pantauJalan()},
		{ID: menuJeda15, Teks: "Jeda 15 menit", Mati: !l.pantauJalan()},
		{ID: menuJeda60, Teks: "Jeda 1 jam", Mati: !l.pantauJalan()},
		{},
		{ID: menuTentang, Teks: "Tentang…"},
		{ID: menuKeluar, Teks: "Keluar (perlindungan berhenti)"},
	}
}

func (l *Layanan) pilihTray(id int) {
	switch id {
	case menuDasbor:
		l.bukaDasbor()
	case menuPindai:
		if t := l.salinTugas(); t != nil && t.Berjalan {
			l.batalPindai()
		} else if err := l.mulaiPindai("cepat", nil, true); err != nil {
			sistem.Notifikasi(judul, err.Error(), false)
		} else {
			sistem.Notifikasi(judul, "Pemindaian cepat dimulai.", false)
		}
	case menuPantau:
		nyala := !l.pantauJalan()
		l.kfg.Ubah(func(k *Konfigurasi) { k.PantauAktif = nyala })
		l.aturPantau(nyala)
	case menuJeda15:
		l.jeda(15 * time.Minute)
	case menuJeda60:
		l.jeda(time.Hour)
	case menuPerbarui:
		lap := l.perbarui()
		gagal := 0
		for _, x := range lap {
			if strings.HasPrefix(x, "✗") {
				gagal++
			}
		}
		if gagal > 0 {
			sistem.Notifikasi(judul, fmt.Sprintf("Pembaruan selesai, %d sumber gagal diunduh. Rinciannya ada di Riwayat.", gagal), false)
		} else {
			sistem.Notifikasi(judul, "Tanda virus dan daftar blokir sudah terbaru.", false)
		}
	case menuVersi:
		m, baru, err := l.cekAplikasi()
		switch {
		case err != nil:
			sistem.Notifikasi(judul, "Cek versi gagal: "+err.Error(), false)
		case baru:
			sistem.Notifikasi(judul, "Versi "+m.Versi+" tersedia. Pasang lewat dasbor.", false)
		default:
			sistem.Notifikasi(judul, "Versi "+Versi+" sudah yang terbaru.", false)
		}
	case menuTentang:
		_, ket := l.keadaan()
		tampilkanTentang(teksTentang(ket, l.pemindai.Basis().Jumlah(), l.kfg.Ambil().PembaruanTerakhir, false))
	case menuKeluar:
		if sistem.Tanya(judul, "Keluar dari HanyaJasa Antivirus?\n\nPerlindungan waktu-nyata dan pemeriksaan flashdisk berhenti sampai aplikasi dibuka lagi. Blokir domain dan IP tetap berlaku.") {
			l.keluar()
		}
	}
}

func (l *Layanan) bukaDasbor() {
	sistem.BukaURL(alamatDasbor(l.kfg.Ambil().Port, tokenDasbor(l.dir)))
}

func (l *Layanan) keluar() {
	l.catat("info", "HanyaJasa Antivirus ditutup")
	sistem.HentikanSesiProses()
	sistem.TutupTray()
	os.Exit(0)
}

// jagaTray memasang ikon lalu menyesuaikan warnanya.
func (l *Layanan) jagaTray() {
	if runtime.GOOS != "windows" {
		return
	}
	if err := sistem.MulaiTray(sistem.Tray{Menu: l.menuTray, Pilih: l.pilihTray, Buka: l.bukaDasbor}); err != nil {
		l.catat("galat", "Ikon di dekat jam: %v", err)
		return
	}
	for ; ; time.Sleep(2 * time.Second) {
		sistem.AturTray(l.keadaan())
	}
}

// ---------- Jeda ----------

// jeda mematikan perlindungan waktu-nyata sementara; menyala lagi sendiri (juga bila aplikasi dimulai ulang).
func (l *Layanan) jeda(d time.Duration) {
	l.aturPantau(false)
	sampai := time.Now().Add(d)
	l.mu.Lock()
	l.jedaSampai = sampai
	l.jedaTimer = time.AfterFunc(d, func() {
		if l.jedaHingga().Equal(sampai) {
			l.aturPantau(true)
			sistem.Notifikasi(judul, "Jeda selesai, perlindungan waktu-nyata aktif lagi.", false)
		}
	})
	l.mu.Unlock()
	l.catat("info", "Perlindungan dijeda sampai %s", sampai.Format("15:04"))
}

func (l *Layanan) jedaHingga() time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.jedaSampai
}

// ---------- Flashdisk ----------

// jagaUSB memindai flashdisk yang baru dicolok. Memeriksa daftar drive hampir tanpa beban.
func (l *Layanan) jagaUSB(ctx context.Context) {
	lama := sistem.DriveLepas() // yang sudah terpasang saat menyala tidak dipindai ulang
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
		kini := sistem.DriveLepas()
		for _, d := range kini {
			if slices.Contains(lama, d) || !l.kfg.Ambil().PindaiUSB {
				continue
			}
			if err := l.mulaiPindai("flashdisk", []string{d}, true); err != nil {
				l.catat("galat", "Flashdisk %s: %v", d, err)
				continue
			}
			sistem.Notifikasi(judul, "Memeriksa flashdisk "+d+" …", false)
		}
		lama = kini
	}
}

// pulihkanFlashdisk menampilkan lagi folder yang disembunyikan virus shortcut.
func (l *Layanan) pulihkanFlashdisk(akar string) string {
	if l.kfg.Ambil().PantauSaja { // atribut berkas di flashdisk juga tidak diubah
		return ""
	}
	p := sistem.PulihkanTersembunyi(akar)
	if len(p) == 0 {
		return ""
	}
	l.catat("info", "Flashdisk %s: %d folder/berkas yang disembunyikan virus shortcut ditampilkan lagi: %s", akar, len(p), strings.Join(p, "; "))
	return fmt.Sprintf(" %d folder/berkas yang disembunyikan virus ditampilkan lagi; buka yang asli, jangan pintasannya.", len(p))
}
