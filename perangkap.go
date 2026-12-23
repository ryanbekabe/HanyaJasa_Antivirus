package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"hanyajasa/antivirus/internet"
	"hanyajasa/antivirus/lan"
	"hanyajasa/antivirus/sistem"
)

// Pelengkap Penjaga LAN: port umpan (honeypot) dan pengawas login gagal. Keduanya hanya bekerja selama
// penjaga menyala. Port umpan tidak membaca kiriman apa pun, jadi tidak menambah celah.

const (
	aturanPerangkap = internet.AwalanAturan + "LAN_perangkap"
	maksPortUmpan   = 10
	ingatSentuh     = 10 * time.Minute
	jedaCobaLAN     = 5 * time.Minute // yang gagal dipasang dicoba lagi
	jedaLogin       = time.Minute
	jendelaLogin    = 10 * time.Minute
	batasLogin      = 8 // login gagal dari satu alamat
)

type perangkapLAN struct {
	diminta []int // port yang terakhir dicoba; nil = perangkap mati
	telinga map[int]net.Listener
	galat   string
	ulang   time.Time
	sentuh  map[netip.Addr]map[int]time.Time
}

func (p *perangkapLAN) daftar() []int {
	o := []int{}
	for x := range p.telinga {
		o = append(o, x)
	}
	slices.Sort(o)
	return o
}

func dengarPerangkap(port int) (net.Listener, error) {
	return net.Listen("tcp4", "0.0.0.0:"+strconv.Itoa(port))
}

func (p *perangkapLAN) tutup() {
	for _, t := range p.telinga {
		t.Close()
	}
	*p = perangkapLAN{}
}

// selaraskanPerangkap membuka atau menutup port umpan sesuai pengaturan. Dipanggil dengan l.lan.mu terkunci.
func (l *Layanan) selaraskanPerangkap(kini time.Time) {
	k, p := l.kfg.Ambil(), &l.lan.umpan
	punyaAturan := slices.ContainsFunc(k.AturanFirewall, func(a AturanFW) bool { return a.Jenis == "lan-perangkap" })
	if !k.LANJaga || !k.LANPerangkap {
		if p.diminta != nil || punyaAturan {
			p.tutup()
			l.aturanPerangkap(false)
		}
		return
	}
	for ip, d := range p.sentuh {
		for x, t := range d {
			if kini.Sub(t) > ingatSentuh {
				delete(d, x)
			}
		}
		if len(d) == 0 {
			delete(p.sentuh, ip)
		}
	}
	if p.diminta != nil && slices.Equal(p.diminta, k.LANPort) && (p.galat == "" || kini.Before(p.ulang)) {
		return
	}
	lama := p.galat
	sentuh := p.sentuh
	p.tutup()
	p.diminta, p.telinga, p.ulang, p.sentuh = append([]int{}, k.LANPort...), map[int]net.Listener{}, kini.Add(jedaCobaLAN), sentuh
	if p.sentuh == nil {
		p.sentuh = map[netip.Addr]map[int]time.Time{}
	}
	var dipakai, teks []string
	for _, x := range k.LANPort {
		t, err := lanSistem.dengar(x)
		if err != nil {
			dipakai = append(dipakai, strconv.Itoa(x))
			continue
		}
		p.telinga[x] = t
		teks = append(teks, strconv.Itoa(x))
	}
	var g []string
	if len(dipakai) > 0 {
		g = append(g, "port "+strings.Join(dipakai, ", ")+" dilewati karena dipakai program lain")
	}
	// Tanpa aturan izin, Windows Firewall menahan sambungan sebelum sampai ke umpan.
	l.aturanPerangkap(false)
	if len(teks) > 0 {
		if err := lanSistem.izinkan(aturanPerangkap, l.exe, strings.Join(teks, ",")); err != nil {
			g = append(g, "firewall belum mengizinkan port umpan: "+err.Error())
		} else {
			l.aturanPerangkap(true)
		}
	}
	p.galat = strings.Join(g, "; ")
	for x, t := range p.telinga {
		go l.jagaPerangkap(x, t)
	}
	if p.galat != lama || p.galat == "" {
		l.catat("info", "Perangkap LAN: %d port umpan terbuka. %s", len(p.telinga), p.galat)
	}
}

// aturanPerangkap mencatat atau menghapus aturan izin firewall.
func (l *Layanan) aturanPerangkap(ada bool) {
	if !ada {
		lanSistem.hapus(aturanPerangkap)
	}
	l.kfg.Ubah(func(k *Konfigurasi) {
		k.AturanFirewall = slices.DeleteFunc(k.AturanFirewall, func(a AturanFW) bool { return a.Jenis == "lan-perangkap" })
		if ada {
			k.AturanFirewall = append(k.AturanFirewall, AturanFW{Nama: aturanPerangkap, Jenis: "lan-perangkap", Target: "Perangkap LAN", Waktu: stempel(time.Now())})
		}
	})
}

func (l *Layanan) jagaPerangkap(port int, t net.Listener) {
	for {
		c, err := t.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		a, err := netip.ParseAddrPort(c.RemoteAddr().String())
		c.Close()
		if err == nil {
			l.sentuhPerangkap(a.Addr().Unmap(), port, time.Now())
		}
	}
}

func (l *Layanan) sentuhPerangkap(ip netip.Addr, port int, kini time.Time) {
	s := &l.lan
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.potret == nil || s.umpan.sentuh == nil || !s.potret.DiLAN(ip) {
		return
	}
	d := s.umpan.sentuh[ip]
	if d == nil {
		d = map[int]time.Time{}
		s.umpan.sentuh[ip] = d
	}
	d[port] = kini
	var pt []int
	for x := range d {
		pt = append(pt, x)
	}
	slices.Sort(pt)
	e := lan.Kejadian{Jenis: lan.Perangkap, Tingkat: lan.Mencurigakan, IP: ip,
		Ket: fmt.Sprintf("Menghubungi port umpan %s. Tidak ada layanan sungguhan di sana, jadi perangkat ini kemungkinan sedang memindai jaringan. Wajar bila Anda atau pengelola jaringan sedang memakai aplikasi pemindai.", teksPort(pt))}
	for _, t := range s.potret.Tetangga {
		if t.IP == ip {
			e.MAC = t.MAC
		}
	}
	l.alarmLAN(e, kini)
}

func teksPort(d []int) string {
	var o []string
	for _, x := range d {
		o = append(o, strconv.Itoa(x))
	}
	return strings.Join(o, ", ")
}

func (l *Layanan) aturPortUmpan(d []int) error {
	var o []int
	for _, x := range d {
		if x < 1 || x > 65535 || x == l.kfg.Ambil().Port {
			return fmt.Errorf("port tidak bisa dipakai: %d", x)
		}
		if !slices.Contains(o, x) {
			o = append(o, x)
		}
	}
	if len(o) == 0 || len(o) > maksPortUmpan {
		return fmt.Errorf("isi 1 sampai %d port", maksPortUmpan)
	}
	slices.Sort(o)
	if err := l.kfg.Ubah(func(k *Konfigurasi) { k.LANPort = o }); err != nil {
		return err
	}
	l.putaranLAN(time.Now())
	return nil
}

// ---------- Login gagal ----------

type awasLogin struct {
	aktif bool
	galat string
	ulang time.Time
}

// selaraskanLogin meminta Windows mencatat login gagal, atau mengembalikan pengaturannya. Dipanggil dengan l.lan.mu terkunci.
func (l *Layanan) selaraskanLogin(kini time.Time) {
	k, s := l.kfg.Ambil(), &l.lan.login
	if !k.LANJaga || !k.LANLogin {
		if k.LoginSemula != nil && !kini.Before(s.ulang) {
			if err := l.pulihkanAuditLogin(); err != nil {
				s.ulang = kini.Add(jedaCobaLAN)
				l.catat("galat", "LAN Security: %v", err)
				return
			}
		}
		if s.aktif || s.galat != "" {
			*s = awasLogin{}
		}
		return
	}
	if s.aktif || kini.Before(s.ulang) && s.galat != "" {
		return
	}
	audit, err := lanSistem.audit()
	if err == nil && audit&sistem.AuditGagal == 0 {
		if k.LoginSemula == nil {
			err = l.kfg.Ubah(func(k *Konfigurasi) { k.LoginSemula = &audit })
		}
		if err == nil {
			err = lanSistem.aturAud(audit | sistem.AuditGagal)
		}
	}
	if err != nil {
		if g := "login gagal belum bisa diawasi: " + err.Error(); g != s.galat {
			s.galat = g
			l.catat("galat", "LAN Security: %s", g)
		}
		s.ulang = kini.Add(jedaCobaLAN)
		return
	}
	s.aktif, s.galat = true, ""
}

func (l *Layanan) pulihkanAuditLogin() error {
	a := l.kfg.Ambil().LoginSemula
	if a == nil {
		return nil
	}
	if err := lanSistem.aturAud(*a); err != nil {
		return fmt.Errorf("kebijakan audit login Windows belum dikembalikan: %w", err)
	}
	return l.kfg.Ubah(func(k *Konfigurasi) { k.LoginSemula = nil })
}

func (l *Layanan) jagaLogin(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(jedaLogin):
		}
		l.putaranLogin(time.Now())
	}
}

func (l *Layanan) putaranLogin(kini time.Time) {
	s := &l.lan
	s.mu.Lock()
	aktif := s.login.aktif
	s.mu.Unlock()
	if !aktif {
		return
	}
	d, err := lanSistem.gagal(jendelaLogin) // di luar kunci: membaca log bisa beberapa detik
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.login.aktif {
		return
	}
	if err != nil {
		if s.login.galat != err.Error() {
			s.login.galat = err.Error()
			l.catat("galat", "LAN Security: %v", err)
		}
		return
	}
	s.login.galat = ""
	if s.potret == nil {
		return
	}
	jumlah, akun := map[netip.Addr]int{}, map[netip.Addr][]string{}
	for _, g := range d {
		a, err := netip.ParseAddr(g.IP)
		if err != nil {
			continue
		}
		if a = a.Unmap().WithZone(""); s.potret.MilikSendiri(a) {
			continue
		}
		jumlah[a]++
		if g.Akun != "" && len(akun[a]) < 5 && !slices.Contains(akun[a], g.Akun) {
			akun[a] = append(akun[a], g.Akun)
		}
	}
	for a, n := range jumlah {
		if n < batasLogin {
			continue
		}
		e := lan.Kejadian{Jenis: lan.Sandi, Tingkat: lan.Mencurigakan, IP: a,
			Ket: fmt.Sprintf("Gagal login ke komputer ini %d kali dalam 10 menit (akun: %s). Bisa berarti menebak kata sandi, atau perangkat Anda sendiri yang masih menyimpan sandi lama.", n, strings.Join(akun[a], ", "))}
		if !s.potret.DiLAN(a) {
			e.Tingkat = lan.Berbahaya
			e.Ket += " Alamat ini berasal dari internet: tutup penerusan port (port forwarding) di router dan pakai VPN."
		}
		for _, t := range s.potret.Tetangga {
			if t.IP == a {
				e.MAC = t.MAC
			}
		}
		l.alarmLAN(e, kini)
	}
}

// aturPelengkapLAN menyalakan atau mematikan perangkap atau pengawas login. Menyalakannya ikut menyalakan penjaga.
func (l *Layanan) aturPelengkapLAN(fitur string, aktif bool) string {
	l.kfg.Ubah(func(k *Konfigurasi) {
		k.LANJaga = k.LANJaga || aktif
		if fitur == "lan_perangkap" {
			k.LANPerangkap = aktif
		} else {
			k.LANLogin = aktif
		}
	})
	l.lan.mu.Lock()
	l.lan.umpan.ulang, l.lan.login.ulang = time.Time{}, time.Time{}
	l.lan.mu.Unlock()
	l.putaranLAN(time.Now())
	l.lan.mu.Lock()
	defer l.lan.mu.Unlock()
	nama, galat, rinci := "Pengawas login gagal", l.lan.login.galat, ""
	if fitur == "lan_perangkap" {
		nama, galat = "Perangkap LAN", l.lan.umpan.galat
		rinci = " di port " + teksPort(l.lan.umpan.daftar())
		if len(l.lan.umpan.telinga) == 0 {
			rinci = ", tetapi tidak ada port yang terbuka"
		}
	}
	if !aktif {
		return nama + " DIMATIKAN"
	}
	if galat != "" {
		rinci += " (" + galat + ")"
	}
	return nama + " AKTIF" + rinci
}
