package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"hanyajasa/antivirus/internet"
	"hanyajasa/antivirus/lan"
	"hanyajasa/antivirus/sistem"
)

// LAN Security: mengawasi jaringan lokal, menutup layanan Windows dari perangkat lain, dan mencatat
// perangkat yang terhubung. Penjaga hanya memperingatkan; semua pemblokiran dipilih pengguna.

// lanSistem membungkus bagian Windows agar alurnya bisa diuji di sistem lain.
var lanSistem = struct {
	baca     func() (*lan.Keadaan, error)
	proses   func() ([]sistem.Proses, error)
	kunci    func(int, netip.Addr, string) error
	lepas    func(int, netip.Addr) error
	blokirIP func(string, []netip.Prefix) ([]string, error)
	tutup    func(nama, proto, port string, dari []string) error
	hapus    func(string) error
	izinkan  func(nama, program, port string) error
	dengar   func(port int) (net.Listener, error)
	audit    func() (uint32, error)
	aturAud  func(uint32) error
	gagal    func(time.Duration) ([]sistem.GagalLogin, error)
}{lan.Baca, sistem.DaftarProses, lan.KunciRouter, lan.LepasRouter, internet.BlokirIP, internet.TutupPort, internet.HapusAturan,
	internet.IzinkanPortLAN, dengarPerangkap, sistem.AuditLogin, sistem.AturAuditLogin, sistem.LoginGagal}

const (
	jedaLAN       = 5 * time.Second
	belajarLAN    = 10 * time.Minute // perangkat yang terlihat selama ini dianggap penghuni lama
	diamLAN       = time.Hour        // peringatan yang ditutup tidak muncul lagi selama ini
	lamaKunci     = time.Hour        // router dikunci paling lama, agar tidak salah bila pindah jaringan
	maksAlarmLAN  = 30
	maksPerangkat = 1000
	maksJaringan  = 30
)

// PerangkatLAN adalah perangkat yang pernah terlihat di sebuah jaringan.
type PerangkatLAN struct {
	MAC      string `json:"mac"`
	IP       string `json:"ip"`
	Nama     string `json:"nama"`  // hasil pencarian nama
	Label    string `json:"label"` // diisi pengguna
	Pertama  string `json:"pertama"`
	Terakhir string `json:"terakhir"`
}

// JaringanLAN dikenali dari alamat fisik routernya.
type JaringanLAN struct {
	Router    string                   `json:"router"`
	IP        string                   `json:"ip"`
	Pertama   time.Time                `json:"pertama"`
	Terakhir  time.Time                `json:"terakhir"`
	Perangkat map[string]*PerangkatLAN `json:"perangkat"`
}

// KunciRouterLAN adalah router yang sedang dikunci.
type KunciRouterLAN struct {
	Antarmuka int       `json:"antarmuka"`
	IP        string    `json:"ip"`
	MAC       string    `json:"mac"`
	Sampai    time.Time `json:"sampai"`
}

// AlarmLAN adalah peringatan yang menunggu keputusan pengguna.
type AlarmLAN struct {
	ID      int      `json:"id"`
	Waktu   string   `json:"waktu"`
	Jenis   string   `json:"jenis"`
	Tingkat string   `json:"tingkat"`
	Ket     string   `json:"ket"`
	IP      string   `json:"ip"`
	Nama    string   `json:"nama"`
	MAC     string   `json:"mac"`
	MACLama string   `json:"mac_lama"`
	PID     int      `json:"pid"`
	Program string   `json:"program"`
	Kali    int      `json:"kali"`
	Aksi    []string `json:"aksi"`

	k lan.Kejadian
}

type keadaanLAN struct {
	mu       sync.Mutex
	termuat  bool
	penjaga  lan.Penjaga
	jaringan map[string]*JaringanLAN
	kunci    *KunciRouterLAN
	alarm    []*AlarmLAN
	nomor    int
	diam     map[string]time.Time
	mencari  time.Time // sampai saat ini perangkat baru tidak dikabarkan
	disimpan time.Time
	galat    string
	potret   *lan.Keadaan // potret terakhir selama penjaga aktif
	umpan    perangkapLAN
	login    awasLogin
}

type berkasLAN struct {
	Jaringan map[string]*JaringanLAN `json:"jaringan"`
	Kunci    *KunciRouterLAN         `json:"kunci,omitempty"`
}

func (l *Layanan) jalurLAN() string { return filepath.Join(l.dir, "lan.json") }

// muatLAN dan simpanLAN dipanggil dengan l.lan.mu terkunci.
func (l *Layanan) muatLAN() {
	s := &l.lan
	if s.termuat {
		return
	}
	s.termuat, s.diam = true, map[string]time.Time{}
	var b berkasLAN
	if d, err := os.ReadFile(l.jalurLAN()); err == nil {
		if err := json.Unmarshal(d, &b); err != nil {
			l.catat("galat", "Catatan perangkat LAN rusak dan dimulai dari awal: %v", err)
			b = berkasLAN{}
		}
	}
	s.jaringan, s.kunci = b.Jaringan, b.Kunci
	if s.jaringan == nil {
		s.jaringan = map[string]*JaringanLAN{}
	}
	for n, j := range s.jaringan {
		if j == nil {
			delete(s.jaringan, n)
		} else if j.Perangkat == nil {
			j.Perangkat = map[string]*PerangkatLAN{}
		}
	}
}

func (l *Layanan) simpanLAN() error {
	b, _ := json.Marshal(berkasLAN{l.lan.jaringan, l.lan.kunci})
	l.lan.disimpan = time.Now()
	if err := os.WriteFile(l.jalurLAN()+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(l.jalurLAN()+".tmp", l.jalurLAN())
}

// jagaLAN berjalan selama aplikasi menyala; tanpa penjaga aktif ia hanya melepas kunci router yang kedaluwarsa.
func (l *Layanan) jagaLAN(ctx context.Context) {
	for {
		l.putaranLAN(time.Now())
		select {
		case <-ctx.Done():
			return
		case <-time.After(jedaLAN):
		}
	}
}

func (l *Layanan) putaranLAN(kini time.Time) {
	s := &l.lan
	aktif := l.kfg.Ambil().LANJaga
	s.mu.Lock()
	defer s.mu.Unlock()
	l.muatLAN()
	if s.kunci != nil && kini.After(s.kunci.Sampai) {
		if err := l.lepasKunciLAN(); err != nil {
			l.catat("galat", "LAN Security: %v", err)
			s.kunci.Sampai = kini.Add(10 * time.Minute) // coba lagi nanti
		}
	}
	l.selaraskanPerangkap(kini)
	l.selaraskanLogin(kini)
	if !aktif {
		s.potret = nil
		s.penjaga, s.alarm, s.galat = lan.Penjaga{}, nil, "" // potret lama tidak berlaku lagi saat dinyalakan ulang
		return
	}
	k, err := lanSistem.baca()
	if err != nil {
		if s.galat != err.Error() {
			s.galat = err.Error()
			l.catat("galat", "Penjaga LAN: %v", err)
		}
		return
	}
	s.galat, s.potret = "", k
	for _, e := range append(s.penjaga.Router(k), s.penjaga.Sambungan(k, kini)...) {
		l.alarmLAN(e, kini)
	}
	l.catatPerangkat(k, kini, true)
}

// dasarRouter: alamat fisik router yang dipercaya; selama ada alarm, bukan yang sedang terlihat.
func (l *Layanan) dasarRouter(k *lan.Keadaan, g lan.Gerbang) string {
	if m := l.lan.penjaga.Dasar(g.Antarmuka, g.IP); m != "" {
		return m
	}
	for _, t := range k.Tetangga {
		if t.Antarmuka == g.Antarmuka && t.IP == g.IP {
			return t.MAC
		}
	}
	return ""
}

func stempel(t time.Time) string { return t.Format("2006-01-02 15:04:05") }

func (l *Layanan) catatPerangkat(k *lan.Keadaan, kini time.Time, kabari bool) {
	s := &l.lan
	baru := false
	for _, g := range k.Gerbang {
		m := l.dasarRouter(k, g)
		if m == "" {
			continue
		}
		j := s.jaringan[m]
		if j == nil {
			j = &JaringanLAN{Router: m, Pertama: kini, Perangkat: map[string]*PerangkatLAN{}}
			s.jaringan[m], baru = j, true
		}
		j.IP, j.Terakhir = g.IP.String(), kini
		for _, t := range k.Tetangga {
			if t.Antarmuka != g.Antarmuka || !k.DiLAN(t.IP) {
				continue
			}
			// Satu router bisa memegang beberapa alamat, dan perangkat yang menyamar memegang alamat router:
			// masing-masing dicatat dengan alamatnya sendiri.
			if (t.MAC == m) != (t.IP == g.IP) {
				continue
			}
			p := j.Perangkat[t.MAC]
			if p == nil {
				if len(j.Perangkat) >= maksPerangkat {
					continue
				}
				p = &PerangkatLAN{MAC: t.MAC, Pertama: stempel(kini)}
				j.Perangkat[t.MAC], baru = p, true
				if kabari && l.kfg.Ambil().LANBaru && kini.Sub(j.Pertama) > belajarLAN && kini.After(s.mencari) {
					l.catat("info", "Perangkat baru di jaringan: %s (%s)", t.IP, t.MAC)
					sistem.Notifikasi(judul, "Perangkat baru di jaringan Anda: "+t.IP.String()+"\nBuka LAN Security untuk memeriksanya.", false)
				}
			}
			p.IP, p.Terakhir = t.IP.String(), stempel(kini)
		}
	}
	for len(s.jaringan) > maksJaringan { // buang jaringan yang paling lama tidak dipakai
		tua := ""
		for n, j := range s.jaringan {
			if tua == "" || j.Terakhir.Before(s.jaringan[tua].Terakhir) {
				tua = n
			}
		}
		delete(s.jaringan, tua)
	}
	if baru || kini.Sub(s.disimpan) > 10*time.Minute {
		if err := l.simpanLAN(); err != nil {
			l.catat("galat", "Catatan perangkat LAN tidak tersimpan: %v", err)
		}
	}
}

func (l *Layanan) namaPerangkat(ip, mac string) string {
	for _, j := range l.lan.jaringan {
		if p := j.Perangkat[mac]; p != nil && p.IP == ip {
			if p.Label != "" {
				return p.Label
			}
			return p.Nama
		}
	}
	return ""
}

func (l *Layanan) alarmLAN(e lan.Kejadian, kini time.Time) {
	s := &l.lan
	kunci := e.Kunci()
	if kini.Before(s.diam[kunci]) {
		return
	}
	for _, a := range s.alarm {
		if a.k.Kunci() == kunci {
			a.Kali++
			a.Ket = e.Ket
			if a.Tingkat != e.Tingkat && e.Tingkat == lan.Berbahaya {
				a.Tingkat = e.Tingkat
				l.kabariPusat(sumberLAN, e.Tingkat, "LAN."+e.Jenis, tindakLapor)
				l.catat("ancaman", "[LAN] %s", e.Ket)
			}
			return
		}
	}
	a := &AlarmLAN{Waktu: stempel(kini), Jenis: e.Jenis, Tingkat: e.Tingkat, Ket: e.Ket, MAC: e.MAC, MACLama: e.MACLama, PID: e.PID, Kali: 1, k: e}
	izin := l.kfg.Ambil().LANDiizinkan
	judulnya := ""
	switch e.Jenis {
	case lan.Router:
		a.IP, a.Aksi, judulnya = e.IP.String(), []string{"kunci", "terima"}, "Router mungkin dibajak"
	case lan.Serangan, lan.Perangkap, lan.Sandi:
		judulnya = map[string]string{lan.Serangan: "Perangkat lain mencoba masuk", lan.Perangkap: "Port umpan disentuh", lan.Sandi: "Login gagal berulang kali"}[e.Jenis]
		a.IP, a.Aksi = e.IP.String(), []string{"blokir", "izinkan"}
		a.Nama = l.namaPerangkat(a.IP, a.MAC)
		if slices.Contains(izin, a.IP) {
			return
		}
	case lan.Penyebaran:
		judulnya = "Program menghubungi banyak perangkat"
		d, _ := lanSistem.proses()
		for _, p := range d {
			if p.PID == e.PID {
				a.Program = p.Jalur
			}
		}
		if a.Program != "" && slices.ContainsFunc(izin, func(x string) bool { return samaJalur(x, a.Program) }) {
			return
		}
		switch {
		case a.Program == "" || e.PID <= 4: // berbagi berkas dilakukan Windows sendiri atas nama program lain
			a.Ket += " Sambungannya dibuat oleh Windows, jadi program pemicunya tidak terlihat; periksa menu Program Berjalan."
		case sistem.MilikWindows(a.Program):
			a.Aksi = []string{"izinkan"}
		default:
			a.Aksi = []string{"blokir", "izinkan"}
		}
	}
	a.Aksi = append(a.Aksi, "tutup")
	s.nomor++
	a.ID = s.nomor
	if s.alarm = append(s.alarm, a); len(s.alarm) > maksAlarmLAN {
		s.alarm = s.alarm[1:]
	}
	siapa := strings.TrimSpace(a.IP + " " + a.Program)
	l.kabariPusat(sumberLAN, e.Tingkat, "LAN."+e.Jenis, tindakLapor)
	l.catat("ancaman", "[LAN] %s %s: %s %s", e.Tingkat, judulnya, siapa, a.Ket)
	sistem.Notifikasi(judulnya, siapa+"\n"+a.Ket, true)
}

func (l *Layanan) daftarAlarmLAN() []AlarmLAN {
	l.lan.mu.Lock()
	defer l.lan.mu.Unlock()
	o := []AlarmLAN{}
	for i := len(l.lan.alarm) - 1; i >= 0; i-- {
		o = append(o, *l.lan.alarm[i])
	}
	return o
}

// tindakLAN menjalankan pilihan pengguna atas sebuah peringatan.
func (l *Layanan) tindakLAN(id int, aksi string) (string, error) {
	s := &l.lan
	s.mu.Lock()
	i := slices.IndexFunc(s.alarm, func(a *AlarmLAN) bool { return a.ID == id })
	if i < 0 {
		s.mu.Unlock()
		return "", errors.New("peringatan sudah tidak ada")
	}
	a := *s.alarm[i]
	s.mu.Unlock()
	if !slices.Contains(a.Aksi, aksi) {
		return "", errors.New("tindakan tidak dikenal")
	}
	pesan := "Peringatan ditutup. Hal yang sama tidak diperingatkan lagi selama 1 jam."
	var err error
	switch aksi {
	case "kunci":
		pesan, err = l.kunciRouterLAN(a.k)
	case "terima":
		s.mu.Lock()
		s.penjaga.Terima(a.k.Antarmuka, a.MAC)
		if lama := s.jaringan[a.MACLama]; lama != nil && s.jaringan[a.MAC] == nil { // nama perangkat ikut ke router baru
			lama.Router, s.jaringan[a.MAC] = a.MAC, lama
			delete(s.jaringan, a.MACLama)
			err = l.simpanLAN()
		}
		s.mu.Unlock()
		pesan = "Router baru diterima."
	case "blokir":
		if a.Jenis != lan.Penyebaran {
			err = l.blokirAlamat(a.IP, a.Jenis == lan.Sandi)
			pesan = a.IP + " diblokir dari komputer ini."
		} else {
			err = l.blokirProgram(a.Program)
			pesan = "Akses jaringan program diblokir. Pindai komputer ini untuk memastikan programnya bersih."
		}
	case "izinkan":
		x := a.IP
		if a.Jenis == lan.Penyebaran {
			x = a.Program
		}
		err = l.kfg.Ubah(func(k *Konfigurasi) {
			if !slices.Contains(k.LANDiizinkan, x) {
				k.LANDiizinkan = append(k.LANDiizinkan, x)
			}
		})
		pesan = x + " tidak akan diperingatkan lagi."
	}
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.alarm = slices.DeleteFunc(s.alarm, func(x *AlarmLAN) bool { return x.ID == id })
	switch aksi {
	case "terima": // perubahan berikutnya harus tetap diperingatkan
	case "kunci": // bila penyamaran masih ada setelah kunci dilepas, peringatkan lagi
		s.diam[a.k.Kunci()] = time.Now().Add(time.Minute)
	default:
		s.diam[a.k.Kunci()] = time.Now().Add(diamLAN)
	}
	s.mu.Unlock()
	l.catat("info", "LAN Security: %s", pesan)
	return pesan, nil
}

func (l *Layanan) kunciRouterLAN(e lan.Kejadian) (string, error) {
	s := &l.lan
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kunci != nil {
		if err := l.lepasKunciLAN(); err != nil {
			return "", err
		}
	}
	// Dicatat sebelum dipasang: bila aplikasi mati di tengah jalan, kuncinya tetap dilepas nanti.
	s.kunci = &KunciRouterLAN{e.Antarmuka, e.IP.String(), e.MACLama, time.Now().Add(lamaKunci)}
	if err := l.simpanLAN(); err != nil {
		s.kunci = nil
		return "", err
	}
	if err := lanSistem.kunci(e.Antarmuka, e.IP, e.MACLama); err != nil {
		s.kunci = nil
		l.simpanLAN()
		return "", err
	}
	return "Router dikunci ke " + e.MACLama + " selama 1 jam. Bila internet terputus, tekan Lepas kunci di menu LAN Security.", nil
}

// lepasKunciLAN dipanggil dengan l.lan.mu terkunci.
func (l *Layanan) lepasKunciLAN() error {
	k := l.lan.kunci
	if k == nil {
		return nil
	}
	ip, err := netip.ParseAddr(k.IP)
	if err == nil {
		if err = lanSistem.lepas(k.Antarmuka, ip); err != nil {
			// Entri bisa sudah hilang karena Windows dimulai ulang atau kartu jaringannya dicabut.
			if d, e := lanSistem.baca(); e == nil && !slices.ContainsFunc(d.Tetangga, func(t lan.Tetangga) bool {
				return t.Tetap && t.Antarmuka == k.Antarmuka && t.IP == ip
			}) {
				err = nil
			}
		}
		if err != nil {
			return fmt.Errorf("kunci router belum bisa dilepas: %w", err)
		}
	}
	l.lan.kunci = nil
	l.catat("info", "LAN Security: kunci router %s dilepas", k.IP)
	return l.simpanLAN()
}

// ---------- Perisai LAN ----------

// terapkanLAN menutup layanan yang dipilih dari semua alamat selain yang diizinkan.
func (l *Layanan) terapkanLAN(tutup, izin []string) (string, error) {
	awalan, err := lan.BacaIzin(izin)
	if err != nil {
		return "", err
	}
	var pilih []lan.LayananTutup
	var id, nama []string
	for _, x := range lan.DaftarTutup(sistem.PortRDP()) {
		if slices.Contains(tutup, x.ID) {
			pilih, id, nama = append(pilih, x), append(id, x.ID), append(nama, x.Nama)
		}
	}
	l.sibuk.Lock()
	defer l.sibuk.Unlock()
	l.lepasAturanLAN(func(a AturanFW) bool { return a.Jenis == "lan-port" })
	dari := lan.RentangSelain(awalan)
	var dibuat []string
	for _, x := range pilih {
		for _, p := range [][2]string{{"TCP", x.TCP}, {"UDP", x.UDP}} {
			if p[1] == "" {
				continue
			}
			n := internet.AwalanAturan + "LAN_" + x.ID + "_" + p[0]
			lanSistem.hapus(n)
			if err = lanSistem.tutup(n, p[0], p[1], dari); err != nil {
				break
			}
			dibuat = append(dibuat, n)
		}
		if err != nil {
			break
		}
	}
	if err != nil { // jangan tinggalkan perlindungan setengah jadi
		for _, n := range dibuat {
			lanSistem.hapus(n)
		}
		dibuat, id = nil, nil
	}
	w := stempel(time.Now())
	if e := l.kfg.Ubah(func(k *Konfigurasi) {
		for _, n := range dibuat {
			k.AturanFirewall = append(k.AturanFirewall, AturanFW{Nama: n, Jenis: "lan-port", Target: "Perisai LAN", Waktu: w})
		}
		k.LANTutup, k.LANIzinIP = id, bersihkan(izin)
	}); err == nil {
		err = e
	}
	pesan := "Perisai LAN DIMATIKAN"
	if err != nil {
		l.catat("galat", "Perisai LAN tidak aktif: %v", err)
		return "", fmt.Errorf("Perisai LAN tidak aktif: %w", err)
	}
	if len(id) > 0 {
		pesan = "Perisai LAN AKTIF, ditutup: " + strings.Join(nama, ", ")
	}
	l.catat("info", "%s", pesan)
	return pesan, nil
}

// lepasAturanLAN menghapus aturan firewall yang cocok. Dipanggil dengan l.sibuk terkunci.
func (l *Layanan) lepasAturanLAN(cocok func(AturanFW) bool) {
	for _, a := range l.kfg.Ambil().AturanFirewall {
		if cocok(a) {
			lanSistem.hapus(a.Nama)
		}
	}
	l.kfg.Ubah(func(k *Konfigurasi) { k.AturanFirewall = slices.DeleteFunc(k.AturanFirewall, cocok) })
}

// blokirPerangkat memutus satu perangkat LAN dari komputer ini, dua arah.
func (l *Layanan) blokirPerangkat(ip string) error { return l.blokirAlamat(ip, false) }

// blokirAlamat: luar membolehkan alamat internet, yaitu penebak sandi Remote Desktop yang terbuka ke internet.
func (l *Layanan) blokirAlamat(ip string, luar bool) error {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return fmt.Errorf("alamat tidak dikenal: %s", ip)
	}
	k, err := lanSistem.baca()
	if err != nil {
		return err
	}
	if !k.DiLAN(a) && !(luar && a.IsGlobalUnicast() && !k.MilikSendiri(a)) {
		return fmt.Errorf("%s bukan perangkat lain di jaringan ini", ip)
	}
	for _, g := range k.Gerbang {
		if g.IP == a {
			return fmt.Errorf("%s adalah router; memblokirnya memutus internet komputer ini", ip)
		}
	}
	l.sibuk.Lock()
	defer l.sibuk.Unlock()
	l.lepasAturanLAN(func(x AturanFW) bool { return x.Jenis == "lan-ip" && x.Target == ip })
	nama, err := lanSistem.blokirIP(internet.NamaAturan("LAN_ip_"+strings.ReplaceAll(ip, ":", "-")+"_"), []netip.Prefix{netip.PrefixFrom(a, a.BitLen())})
	if err != nil {
		for _, n := range nama {
			lanSistem.hapus(n)
		}
		return err
	}
	l.catat("info", "LAN Security: perangkat %s diblokir", ip)
	return l.kfg.Ubah(func(k *Konfigurasi) {
		for _, n := range nama {
			k.AturanFirewall = append(k.AturanFirewall, AturanFW{Nama: n, Jenis: "lan-ip", Target: ip, Waktu: stempel(time.Now())})
		}
	})
}

func (l *Layanan) bukaPerangkat(ip string) {
	l.sibuk.Lock()
	defer l.sibuk.Unlock()
	l.lepasAturanLAN(func(x AturanFW) bool { return x.Jenis == "lan-ip" && x.Target == ip })
	l.catat("info", "LAN Security: blokir perangkat %s dilepas", ip)
}

// ---------- Daftar perangkat ----------

// BarisPerangkat adalah perangkat seperti yang tampil di dasbor.
type BarisPerangkat struct {
	PerangkatLAN
	Router   bool `json:"router"`
	Acak     bool `json:"acak"`
	Terlihat bool `json:"terlihat"`
	Diblokir bool `json:"diblokir"`
}

// LayananTerbuka adalah program yang menunggu sambungan dari jaringan.
type LayananTerbuka struct {
	Port    int    `json:"port"`
	Nama    string `json:"nama"`
	Program string `json:"program"`
	PID     int    `json:"pid"`
}

func ipDiblokir(k Konfigurasi) []string {
	o := []string{}
	for _, a := range k.AturanFirewall {
		if a.Jenis == "lan-ip" && !slices.Contains(o, a.Target) {
			o = append(o, a.Target)
		}
	}
	return o
}

func (l *Layanan) perangkatLAN() ([]BarisPerangkat, error) {
	k, err := lanSistem.baca()
	if err != nil {
		return nil, err
	}
	blokir := ipDiblokir(l.kfg.Ambil())
	s := &l.lan
	s.mu.Lock()
	defer s.mu.Unlock()
	l.muatLAN()
	l.catatPerangkat(k, time.Now(), false)
	o := []BarisPerangkat{}
	sudah := map[string]bool{}
	for _, g := range k.Gerbang {
		m := l.dasarRouter(k, g)
		j := s.jaringan[m]
		if j == nil || sudah[m] {
			continue
		}
		sudah[m] = true
		for _, p := range j.Perangkat {
			o = append(o, BarisPerangkat{*p, p.MAC == m, lan.MACAcak(p.MAC),
				slices.ContainsFunc(k.Tetangga, func(t lan.Tetangga) bool { return t.MAC == p.MAC && t.Antarmuka == g.Antarmuka }), slices.Contains(blokir, p.IP)})
		}
	}
	sort.Slice(o, func(i, j int) bool {
		if o[i].Router != o[j].Router {
			return o[i].Router
		}
		if o[i].Terlihat != o[j].Terlihat {
			return o[i].Terlihat
		}
		a, _ := netip.ParseAddr(o[i].IP)
		b, _ := netip.ParseAddr(o[j].IP)
		if a != b {
			return a.Less(b)
		}
		return o[i].MAC < o[j].MAC
	})
	return o, nil
}

// cariPerangkat menyapa semua alamat di jaringan ini, lalu mencari nama perangkat yang menjawab.
func (l *Layanan) cariPerangkat(ctx context.Context) (string, error) {
	k, err := lanSistem.baca()
	if err != nil {
		return "", err
	}
	s := &l.lan
	s.mu.Lock()
	if time.Now().Before(s.mencari) {
		s.mu.Unlock()
		return "", errors.New("pencarian masih berjalan")
	}
	s.mencari = time.Now().Add(time.Minute)
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.mencari = time.Now().Add(2 * jedaLAN)
		s.mu.Unlock()
	}()
	n, err := k.Sapa()
	if err != nil {
		return "", err
	}
	time.Sleep(3 * time.Second) // beri waktu perangkat menjawab
	d, err := l.perangkatLAN()
	if err != nil {
		return "", err
	}
	nama, terlihat := make([]string, len(d)), 0
	var tunggu sync.WaitGroup
	giliran := make(chan struct{}, 16)
	for i, p := range d {
		if !p.Terlihat {
			continue
		}
		terlihat++
		tunggu.Add(1)
		go func() {
			defer tunggu.Done()
			giliran <- struct{}{}
			defer func() { <-giliran }()
			c, batal := context.WithTimeout(ctx, 3*time.Second)
			defer batal()
			if h, err := net.DefaultResolver.LookupAddr(c, p.IP); err == nil && len(h) > 0 {
				nama[i] = strings.TrimSuffix(h[0], ".")
			}
		}()
	}
	tunggu.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, p := range d {
		for _, j := range s.jaringan {
			if x := j.Perangkat[p.MAC]; x != nil && nama[i] != "" && x.IP == p.IP {
				x.Nama = nama[i]
			}
		}
	}
	return fmt.Sprintf("%d alamat diperiksa, %d perangkat terlihat.", n, terlihat), l.simpanLAN()
}

func (l *Layanan) namaiPerangkat(mac, label string) error {
	label = strings.TrimSpace(label)
	if len([]rune(label)) > 60 {
		return errors.New("nama paling panjang 60 karakter")
	}
	l.lan.mu.Lock()
	defer l.lan.mu.Unlock()
	l.muatLAN()
	ada := false
	for _, j := range l.lan.jaringan {
		if p := j.Perangkat[mac]; p != nil {
			p.Label, ada = label, true
		}
	}
	if !ada {
		return errors.New("perangkat tidak dikenal; muat ulang daftarnya")
	}
	return l.simpanLAN()
}

// layananTerbuka mendaftar program yang bisa dihubungi dari jaringan, bila firewall mengizinkannya.
func layananTerbuka() ([]LayananTerbuka, error) {
	k, err := lanSistem.baca()
	if err != nil {
		return nil, err
	}
	jalur := map[int]string{4: "Windows (System)"}
	d, _ := lanSistem.proses()
	for _, p := range d {
		if p.Jalur != "" {
			jalur[p.PID] = p.Jalur
		}
	}
	o := []LayananTerbuka{}
	for _, s := range k.Sambungan {
		if !s.Dengar || s.Lokal.Addr().IsLoopback() {
			continue
		}
		x := LayananTerbuka{int(s.Lokal.Port()), lan.PortRawan[s.Lokal.Port()], jalur[s.PID], s.PID}
		if s.PID == os.Getpid() {
			x.Nama = "port umpan (Perangkap LAN)"
		}
		if !slices.Contains(o, x) {
			o = append(o, x)
		}
	}
	sort.Slice(o, func(i, j int) bool {
		if (o[i].Nama != "") != (o[j].Nama != "") {
			return o[i].Nama != ""
		}
		return o[i].Port < o[j].Port
	})
	return o, nil
}

func (l *Layanan) apiLAN(w http.ResponseWriter) {
	d, err := l.perangkatLAN()
	if err != nil {
		kirimGalat(w, 501, err.Error())
		return
	}
	t, err := layananTerbuka()
	if err != nil {
		kirimGalat(w, 500, err.Error())
		return
	}
	type pilihan struct {
		ID    string `json:"id"`
		Nama  string `json:"nama"`
		Port  string `json:"port"`
		Aktif bool   `json:"aktif"`
	}
	k := l.kfg.Ambil()
	var p []pilihan
	for _, x := range lan.DaftarTutup(sistem.PortRDP()) {
		pt := x.TCP
		if x.UDP != "" && x.UDP != x.TCP {
			pt += "," + x.UDP
		}
		p = append(p, pilihan{x.ID, x.Nama, pt, slices.Contains(k.LANTutup, x.ID)})
	}
	l.lan.mu.Lock()
	kunci, galat := l.lan.kunci, l.lan.galat
	umpan, umpanGalat, loginGalat := l.lan.umpan.daftar(), l.lan.umpan.galat, l.lan.login.galat
	l.lan.mu.Unlock()
	kirimJSON(w, map[string]any{"port": k.LANPort, "umpan": umpan, "umpan_galat": umpanGalat, "login_galat": loginGalat, "perangkat": d, "terbuka": t, "tutup": p, "izin": k.LANIzinIP, "diblokir": ipDiblokir(k),
		"diizinkan": k.LANDiizinkan, "kunci": kunci, "galat": galat})
}

func (l *Layanan) apiAksiLAN(w http.ResponseWriter, r *http.Request) {
	var q struct {
		ID    int      `json:"id"`
		Aksi  string   `json:"aksi"`
		IP    string   `json:"ip"`
		MAC   string   `json:"mac"`
		Nama  string   `json:"nama"`
		Tutup []string `json:"tutup"`
		Izin  []string `json:"izin"`
		Port  []int    `json:"port"`
	}
	if bacaJSON(r, &q) != nil {
		kirimGalat(w, 400, "permintaan salah")
		return
	}
	pesan := "Tersimpan"
	var err error
	switch r.PathValue("aksi") {
	case "alarm":
		pesan, err = l.tindakLAN(q.ID, q.Aksi)
	case "perisai":
		pesan, err = l.terapkanLAN(q.Tutup, q.Izin)
	case "cari":
		pesan, err = l.cariPerangkat(r.Context())
	case "port":
		err = l.aturPortUmpan(q.Port)
	case "nama":
		err = l.namaiPerangkat(q.MAC, q.Nama)
	case "blokir":
		pesan, err = q.IP+" diblokir dari komputer ini.", l.blokirPerangkat(q.IP)
	case "buka":
		pesan = "Blokir " + q.IP + " dilepas."
		l.bukaPerangkat(q.IP)
	case "lepas-kunci":
		pesan = "Kunci router dilepas."
		l.lan.mu.Lock()
		l.muatLAN()
		err = l.lepasKunciLAN()
		l.lan.mu.Unlock()
	case "cabut-izin":
		pesan = "Daftar yang tidak diperingatkan dikosongkan."
		err = l.kfg.Ubah(func(k *Konfigurasi) { k.LANDiizinkan = nil })
	case "berhenti-berbagi":
		if err = sistem.HentikanBerbagi(q.Nama); err == nil {
			pesan = "Folder " + q.Nama + " tidak lagi dibagikan. Isinya tidak dihapus."
			l.catat("info", "LAN Security: %s", pesan)
		}
	default:
		kirimGalat(w, 404, "aksi tidak dikenal")
		return
	}
	if err != nil {
		kirimGalat(w, 400, err.Error())
		return
	}
	kirimJSON(w, map[string]string{"pesan": pesan})
}

// lepasLAN dipakai saat aplikasi dicopot; aturan firewall dihapus bersama aturan lain.
func (l *Layanan) lepasLAN() error {
	l.lan.mu.Lock()
	defer l.lan.mu.Unlock()
	l.muatLAN()
	err := errors.Join(l.lepasKunciLAN(), l.pulihkanAuditLogin())
	l.kfg.Ubah(func(k *Konfigurasi) { k.LANTutup, k.LANPerangkap, k.LANLogin = nil, false, false })
	return err
}

func cliLAN(dir string) {
	l := buatLayanan(dir)
	d, err := l.perangkatLAN()
	if err != nil {
		gagal(err)
	}
	fmt.Println("Perangkat:")
	for _, p := range d {
		fmt.Printf("  %-16s %s %s%s\n", p.IP, p.MAC, p.Label+p.Nama, map[bool]string{true: " (router)"}[p.Router])
	}
	t, err := layananTerbuka()
	if err != nil {
		gagal(err)
	}
	fmt.Println("Layanan terbuka (TCP):")
	for _, x := range t {
		fmt.Println("  "+strconv.Itoa(x.Port), x.Nama, x.Program)
	}
	b, bagi, err := sistem.PeriksaLAN()
	if err != nil {
		gagal(err)
	}
	fmt.Println("Folder berbagi:")
	for _, x := range bagi {
		fmt.Println("  "+x.Nama, x.Jalur, x.Akses)
	}
	cetakButir(b)
}
