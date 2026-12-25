package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"hanyajasa/antivirus/pusat/protokol"
	"hanyajasa/antivirus/sistem"
)

// Pelapor ke HanyaJasa Pusat, server milik kantor sendiri di jaringan lokal. Hanya berjalan setelah administrator
// mendaftarkan komputer ini. Isi jawaban Pusat selain tanda terima diabaikan, jadi Pusat tidak bisa menyuruh apa pun.

// sambunganPusat disimpan terpisah dari konfigurasi.json, yang isinya tampil di dasbor dan ditimpa aplikasi yang
// sedang berjalan.
type sambunganPusat struct {
	Alamat string `json:"alamat"`
	Sidik  string `json:"sidik"`
	ID     string `json:"id"`
	Token  string `json:"token"`
}

type keadaanPusat struct {
	mu       sync.Mutex
	antrean  []protokol.Kejadian // belum diterima Pusat; paling lama dulu
	terakhir string
	galat    string
}

// tampilPusat adalah yang boleh dilihat di dasbor, termasuk oleh pegawai.
type tampilPusat struct {
	Alamat   string `json:"alamat"`
	Terakhir string `json:"terakhir"`
	Galat    string `json:"galat"`
}

var errDitolakPusat = errors.New("ditolak HanyaJasa Pusat")

func jalurPusat(dir string) string { return filepath.Join(dir, "pusat.json") }

// bacaPusat mengembalikan nil bila komputer ini tidak terdaftar.
func bacaPusat(dir string) (*sambunganPusat, error) {
	b, err := os.ReadFile(jalurPusat(dir))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := &sambunganPusat{}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("%s rusak: %w", jalurPusat(dir), err)
	}
	return s, nil
}

func (s sambunganPusat) simpan(dir string) error {
	b, _ := json.Marshal(s)
	tmp := jalurPusat(dir) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, jalurPusat(dir))
}

func (s sambunganPusat) kirim(ctx context.Context, jalur string, isi, hasil any) error {
	b, err := json.Marshal(isi)
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, "POST", "https://"+s.Alamat+jalur, bytes.NewReader(b))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	if s.ID != "" {
		r.Header.Set("Authorization", "Bearer "+s.ID+"."+s.Token)
	}
	res, err := protokol.Klien(s.Sidik).Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	baca := json.NewDecoder(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode != http.StatusOK {
		var g struct{ Galat string }
		baca.Decode(&g)
		pesan := protokol.Rapi(g.Galat, 200)
		if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
			return fmt.Errorf("%w: %s", errDitolakPusat, pesan)
		}
		return fmt.Errorf("HTTP %d %s", res.StatusCode, pesan)
	}
	return baca.Decode(hasil)
}

func namaKomputer() string {
	n, _ := os.Hostname()
	return n
}

func daftarPusat(dir, kode string) (*sambunganPusat, error) {
	k, err := protokol.BacaKode(kode)
	if err != nil {
		return nil, err
	}
	s := &sambunganPusat{Alamat: k.Alamat, Sidik: k.Sidik}
	var t protokol.Terdaftar
	if err := s.kirim(context.Background(), "/agen/daftar", protokol.Daftar{Rahasia: k.Rahasia, Nama: namaKomputer()}, &t); err != nil {
		return nil, err
	}
	if t.ID == "" || t.Token == "" {
		return nil, errors.New("jawaban HanyaJasa Pusat tidak lengkap")
	}
	s.ID, s.Token = t.ID, t.Token
	return s, s.simpan(dir)
}

// Sumber dan tindakan yang dilaporkan. Teks bebas dari catatan lokal tidak dipakai karena memuat jalur berkas.
const (
	sumberPindai   = "Pemindaian"
	sumberProgram  = "Program berjalan"
	sumberPerisai  = "Perisai Ransomware"
	sumberLAN      = "LAN Security"
	tindakLapor    = "Hanya dilaporkan"
	tindakKaran    = "Dikarantina"
	tindakGagal    = "Gagal dikarantina"
	tindakBeku     = "Dibekukan, menunggu keputusan"
	tindakMati     = "Dimatikan"
	gabungKejadian = time.Hour
)

func tindakanVirus(t *TindakanVirus) string {
	switch {
	case t.Karantina != "":
		return tindakKaran
	case t.Status == pelakuBeku:
		return tindakBeku
	case t.Status == pelakuMati:
		return tindakMati
	}
	return tindakLapor
}

// kabariPusat mengantrekan satu ancaman. Yang sama dalam satu jam digabung, sehingga ribuan berkas dengan nama ancaman
// yang sama tidak membanjiri Pusat.
func (l *Layanan) kabariPusat(sumber, tingkat, nama, tindakan string) {
	if _, err := os.Stat(jalurPusat(l.dir)); err != nil {
		return
	}
	nama = protokol.NamaAncaman(nama)
	p, kini := &l.pusat, time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.antrean {
		if e := &p.antrean[i]; e.Sumber == sumber && e.Tingkat == tingkat && e.Nama == nama && kini.Sub(e.Waktu) < gabungKejadian {
			e.Kali++
			e.Tindakan = tindakan
			return
		}
	}
	p.antrean = append(p.antrean, protokol.Kejadian{ID: acakHeks(), Waktu: kini, Sumber: sumber, Tingkat: tingkat, Nama: nama, Tindakan: tindakan, Kali: 1})
	if n := len(p.antrean); n > protokol.MaksKejadian {
		p.antrean = slices.Clone(p.antrean[n-protokol.MaksKejadian:])
	}
	l.simpanAntreanPusat()
}

func (l *Layanan) jalurAntreanPusat() string { return filepath.Join(l.dir, "pusat-antrean.json") }

// simpanAntreanPusat dipanggil dengan p.mu terkunci, supaya ancaman tidak hilang bila komputer dimatikan sebelum
// Pusat bisa dihubungi.
func (l *Layanan) simpanAntreanPusat() {
	b, _ := json.Marshal(l.pusat.antrean)
	os.WriteFile(l.jalurAntreanPusat(), b, 0o600)
}

func (l *Layanan) muatAntreanPusat() {
	l.pusat.mu.Lock()
	defer l.pusat.mu.Unlock()
	if b, err := os.ReadFile(l.jalurAntreanPusat()); err == nil && json.Unmarshal(b, &l.pusat.antrean) != nil {
		l.pusat.antrean = nil
	}
}

func usiaTandaJam(pembaruan string, kini time.Time) int {
	t, err := time.ParseInLocation(formatWaktu, pembaruan, time.Local)
	if err != nil {
		return -1
	}
	return max(0, int(kini.Sub(t).Hours()))
}

func (l *Layanan) laporanPusat() protokol.Laporan {
	k := l.kfg.Ambil()
	menunggu := 0
	for _, t := range l.daftarVirus() {
		if t.hitung(pelakuBeku)+t.hitung(pelakuJalan) > 0 {
			menunggu++
		}
	}
	l.pusat.mu.Lock()
	kejadian := slices.Clone(l.pusat.antrean)
	l.pusat.mu.Unlock()
	return protokol.Laporan{
		Nama: namaKomputer(), OS: sistem.VersiOS(), Versi: Versi, Service: modeService,
		Pantau: l.pantauJalan(), PantauSaja: k.PantauSaja, Ransomware: k.Ransomware, Web: k.WebAktif, IP: k.IPAktif,
		WindowsMati: l.perlindunganWindowsMati(), Tanda: l.pemindai.Basis().Jumlah(), UsiaTandaJam: usiaTandaJam(k.PembaruanTerakhir, time.Now()),
		Karantina: len(l.karantina.Daftar()), AlarmRansomware: l.alarmRansomware() != nil, AlarmLAN: len(l.daftarAlarmLAN()), VirusMenunggu: menunggu,
		Kejadian: kejadian,
	}
}

// laporPusat mengirim satu laporan; nil juga bila komputer ini tidak terdaftar.
func (l *Layanan) laporPusat(ctx context.Context) error {
	s, err := bacaPusat(l.dir)
	if s != nil {
		isi := l.laporanPusat()
		var t protokol.Tanda
		if err = s.kirim(ctx, "/agen/lapor", isi, &t); err == nil {
			l.terimaTandaPusat(isi.Kejadian, t.Diterima)
		}
	}
	p := &l.pusat
	p.mu.Lock()
	semula := p.galat
	p.galat = ""
	if err != nil {
		p.galat = err.Error()
	} else if s != nil {
		p.terakhir = time.Now().Format(formatWaktu)
	}
	kini := p.galat
	p.mu.Unlock()
	switch { // hanya perubahan yang dicatat, supaya log tidak penuh saat Pusat mati semalaman
	case err != nil && semula == "":
		l.catat("info", "Laporan ke HanyaJasa Pusat gagal: %s", kini)
	case err == nil && semula != "" && s != nil:
		l.catat("info", "HanyaJasa Pusat terhubung lagi")
	}
	return err
}

// terimaTandaPusat membuang yang sudah tersimpan di Pusat, kecuali yang terulang lagi selama pengiriman.
func (l *Layanan) terimaTandaPusat(terkirim []protokol.Kejadian, diterima []string) {
	p := &l.pusat
	p.mu.Lock()
	defer p.mu.Unlock()
	n := len(p.antrean)
	p.antrean = slices.DeleteFunc(p.antrean, func(e protokol.Kejadian) bool {
		return slices.Contains(diterima, e.ID) && slices.ContainsFunc(terkirim, func(x protokol.Kejadian) bool { return x.ID == e.ID && x.Kali == e.Kali })
	})
	if len(p.antrean) != n {
		l.simpanAntreanPusat()
	}
}

func (l *Layanan) jagaPusat(ctx context.Context) {
	l.muatAntreanPusat()
	t := 10 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(t):
		}
		t = protokol.JedaLapor
		if errors.Is(l.laporPusat(ctx), errDitolakPusat) { // dihapus dari Pusat: menunggu didaftarkan ulang
			t = 10 * time.Minute
		}
	}
}

func (l *Layanan) keadaanPusat() *tampilPusat {
	s, err := bacaPusat(l.dir)
	if s == nil && err == nil {
		return nil
	}
	l.pusat.mu.Lock()
	defer l.pusat.mu.Unlock()
	t := &tampilPusat{Terakhir: l.pusat.terakhir, Galat: l.pusat.galat}
	if s != nil {
		t.Alamat = s.Alamat
	}
	return t
}

func cliPusat(dir string, arg []string) {
	perintah := "status"
	if len(arg) > 0 {
		perintah = strings.ToLower(arg[0])
	}
	s, err := bacaPusat(dir)
	switch {
	case perintah == "daftar" && len(arg) > 1:
		if s != nil && err == nil {
			gagal(fmt.Errorf("komputer ini sudah terdaftar di %s; jalankan dulu: hjav.exe pusat lepas", s.Alamat))
		}
		if s, err = daftarPusat(dir, strings.Join(arg[1:], "")); err != nil {
			gagal(err)
		}
		fmt.Printf("Terdaftar di HanyaJasa Pusat %s.\nYang dilaporkan: nama komputer, alamat IP lokal, versi Windows dan aplikasi, keadaan perlindungan, serta nama ancaman.\nNama dan isi berkas tidak dikirim.\n", s.Alamat)
	case perintah == "lepas":
		if s == nil && err == nil {
			fmt.Println("Komputer ini tidak terdaftar di HanyaJasa Pusat.")
			return
		}
		var galat error
		if s != nil {
			galat = s.kirim(context.Background(), "/agen/lepas", struct{}{}, &struct{}{})
		}
		if err := os.Remove(jalurPusat(dir)); err != nil {
			gagal(err)
		}
		fmt.Println("Komputer ini tidak lagi melapor ke HanyaJasa Pusat.")
		if galat != nil && !errors.Is(galat, errDitolakPusat) {
			fmt.Println("Pusat tidak bisa dihubungi, jadi namanya masih ada di daftar; hapus dari dasbor Pusat.")
		}
	case perintah == "status":
		if err != nil {
			gagal(err)
		}
		if s == nil {
			fmt.Println("Komputer ini tidak terdaftar di HanyaJasa Pusat.")
			return
		}
		fmt.Println("Terdaftar di HanyaJasa Pusat", s.Alamat)
		c, err := klienDari(dir)
		if err != nil {
			gagal(err)
		}
		k, err := c.status()
		switch {
		case err != nil:
			fmt.Println("HanyaJasa Antivirus tidak berjalan, jadi tidak ada laporan yang dikirim.")
		case k.Pusat == nil || k.Pusat.Terakhir == "" && k.Pusat.Galat == "":
			fmt.Println("Laporan pertama belum dikirim; tunggu satu menit.")
		default:
			fmt.Println("Laporan terakhir diterima:", cmp.Or(k.Pusat.Terakhir, "belum pernah"))
			if k.Pusat.Galat != "" {
				fmt.Println("Galat:", k.Pusat.Galat)
			}
		}
	default:
		gagal(fmt.Errorf("pakai: hjav.exe pusat daftar <kode> | lepas | status"))
	}
}
