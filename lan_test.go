package main

import (
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/lan"
	"hanyajasa/antivirus/sistem"
)

// lanPalsu meniru jaringan, firewall, dan tabel ARP Windows.
type lanPalsu struct {
	k          lan.Keadaan
	aturan     map[string]string
	kunci      string
	gagalTutup string
	gagalLepas bool
	telinga    map[int]net.Listener
	audit      uint32
	auditGagal error
	login      []sistem.GagalLogin
}

const macAsli, macJahat, macHP = "AA-AA-AA-AA-AA-01", "AA-AA-AA-AA-AA-66", "AA-AA-AA-AA-AA-10"

func pasangLAN(t *testing.T) *lanPalsu {
	p := &lanPalsu{aturan: map[string]string{}, telinga: map[int]net.Listener{}}
	p.k.Antarmuka = []lan.Antarmuka{{Indeks: 7, Awalan: []netip.Prefix{netip.MustParsePrefix("192.168.1.5/24")}}}
	p.k.Gerbang = []lan.Gerbang{{Antarmuka: 7, IP: netip.MustParseAddr("192.168.1.1")}}
	p.arp(macAsli)
	lama := lanSistem
	t.Cleanup(func() { lanSistem = lama })
	lanSistem.baca = func() (*lan.Keadaan, error) { k := p.k; return &k, nil }
	lanSistem.proses = func() ([]sistem.Proses, error) { return []sistem.Proses{{PID: 777, Jalur: `D:\aneh\sebar.exe`}}, nil }
	lanSistem.kunci = func(_ int, ip netip.Addr, mac string) error { p.kunci = ip.String() + " " + mac; return nil }
	lanSistem.lepas = func(int, netip.Addr) error {
		if p.gagalLepas {
			return errors.New("ditolak")
		}
		p.kunci = ""
		return nil
	}
	lanSistem.blokirIP = func(n string, ip []netip.Prefix) ([]string, error) {
		p.aturan[n+"1_in"], p.aturan[n+"1_out"] = ip[0].String(), ip[0].String()
		return []string{n + "1_in", n + "1_out"}, nil
	}
	lanSistem.tutup = func(n, proto, port string, dari []string) error {
		if n == p.gagalTutup {
			return errors.New("ditolak")
		}
		p.aturan[n] = proto + " " + port + " " + strings.Join(dari, ",")
		return nil
	}
	lanSistem.izinkan = func(n, _, port string) error { p.aturan[n] = "izin " + port; return nil }
	lanSistem.dengar = func(port int) (net.Listener, error) {
		if port == 23 {
			return nil, errors.New("dipakai")
		}
		x, err := net.Listen("tcp4", "127.0.0.1:0") // port sungguhan bisa sedang dipakai di komputer uji
		if err == nil {
			p.telinga[port] = x
			t.Cleanup(func() { x.Close() })
		}
		return x, err
	}
	lanSistem.audit = func() (uint32, error) { return p.audit, p.auditGagal }
	lanSistem.aturAud = func(x uint32) error {
		if p.auditGagal == nil {
			p.audit = x
		}
		return p.auditGagal
	}
	lanSistem.gagal = func(time.Duration) ([]sistem.GagalLogin, error) { return p.login, nil }
	lanSistem.hapus = func(n string) error { delete(p.aturan, n); return nil }
	return p
}

func (p *lanPalsu) arp(router string) {
	p.k.Tetangga = []lan.Tetangga{{Antarmuka: 7, IP: netip.MustParseAddr("192.168.1.1"), MAC: router},
		{Antarmuka: 7, IP: netip.MustParseAddr("192.168.1.10"), MAC: macHP}, {Antarmuka: 7, IP: netip.MustParseAddr("192.168.1.66"), MAC: macJahat}}
}

func TestPenjagaLAN(t *testing.T) {
	p, l, kini := pasangLAN(t), layananUji(t), time.Now()
	putar := func() []AlarmLAN { kini = kini.Add(jedaLAN); l.putaranLAN(kini); return l.daftarAlarmLAN() }
	p.arp(macJahat)
	if len(putar()) != 0 { // bawaan mati
		t.Fatal("penjaga menyala tanpa diminta")
	}
	l.kfg.Ubah(func(k *Konfigurasi) { k.LANJaga = true })
	p.arp(macAsli)
	putar()
	p.arp(macJahat)
	putar()
	a := putar()
	if len(a) != 1 || a[0].Tingkat != lan.Berbahaya || a[0].Kali != 2 || a[0].MACLama != macAsli {
		t.Fatalf("alarm: %+v", a)
	}
	if w, _ := l.keadaan(); w != sistem.Merah {
		t.Error("ikon tidak merah")
	}
	d, err := l.perangkatLAN()
	if err != nil || len(d) != 3 || !d[0].Router || d[0].MAC != macAsli {
		t.Fatalf("perangkat: %+v %v", d, err)
	}
	for _, x := range d {
		if x.MAC == macJahat && x.IP != "192.168.1.66" {
			t.Error("penyerang dicatat dengan alamat router:", x.IP)
		}
	}
	if _, err := l.tindakLAN(a[0].ID, "blokir"); err == nil {
		t.Error("aksi yang tidak ditawarkan diterima")
	}
	if _, err := l.tindakLAN(a[0].ID, "kunci"); err != nil || p.kunci != "192.168.1.1 "+macAsli {
		t.Fatal(err, p.kunci)
	}
	// Kunci bertahan saat aplikasi dimulai ulang, lalu dilepas sendiri walau penjaga mati.
	l2, err := layananBaru(l.dir)
	if err != nil {
		t.Fatal(err)
	}
	l2.kfg.Ubah(func(k *Konfigurasi) { k.LANJaga = false })
	l2.putaranLAN(time.Now())
	if p.kunci == "" {
		t.Fatal("kunci dilepas terlalu cepat")
	}
	p.gagalLepas = true
	p.k.Tetangga[0].Tetap = true
	l2.putaranLAN(time.Now().Add(lamaKunci + time.Minute))
	if l2.lan.kunci == nil {
		t.Fatal("kegagalan melepas kunci dilupakan")
	}
	p.gagalLepas = false
	l2.putaranLAN(time.Now().Add(2 * lamaKunci))
	if p.kunci != "" || l2.lan.kunci != nil {
		t.Fatal("kunci tidak dilepas")
	}
}

func TestTerimaRouterBaru(t *testing.T) {
	p, l, kini := pasangLAN(t), layananUji(t), time.Now()
	l.kfg.Ubah(func(k *Konfigurasi) { k.LANJaga = true })
	putar := func() []AlarmLAN { kini = kini.Add(jedaLAN); l.putaranLAN(kini); return l.daftarAlarmLAN() }
	putar()
	if err := l.namaiPerangkat(macHP, "HP Ibu"); err != nil {
		t.Fatal(err)
	}
	p.arp("BB-BB-BB-BB-BB-01")
	a := putar()
	if len(a) != 1 || a[0].Tingkat != lan.Mencurigakan {
		t.Fatalf("%+v", a)
	}
	if _, err := l.tindakLAN(a[0].ID, "terima"); err != nil {
		t.Fatal(err)
	}
	if len(putar()) != 0 {
		t.Fatal("router yang diterima diperingatkan lagi")
	}
	if n := l.namaPerangkat("192.168.1.10", macHP); n != "HP Ibu" {
		t.Error("nama perangkat hilang setelah ganti router:", n)
	}
	p.arp(macAsli)
	if len(putar()) != 1 {
		t.Fatal("perubahan berikutnya tidak diperingatkan")
	}
	if err := l.namaiPerangkat("00-00-00-00-00-09", "x"); err == nil {
		t.Error("perangkat tak dikenal diterima")
	}
}

func TestSeranganLAN(t *testing.T) {
	p, l, kini := pasangLAN(t), layananUji(t), time.Now()
	l.kfg.Ubah(func(k *Konfigurasi) { k.LANJaga = true })
	l.putaranLAN(kini)
	serang := func() {
		p.k.Sambungan = []lan.Sambungan{{Dengar: true, Lokal: netip.MustParseAddrPort("0.0.0.0:445"), PID: 4}}
		for i := 0; i < 25; i++ {
			p.k.Sambungan = append(p.k.Sambungan,
				lan.Sambungan{Lokal: netip.MustParseAddrPort("192.168.1.5:445"), Jauh: netip.MustParseAddrPort(fmt.Sprintf("192.168.1.66:%d", 50000+i)), PID: 4},
				lan.Sambungan{Lokal: netip.MustParseAddrPort(fmt.Sprintf("192.168.1.5:%d", 60000+i)), Jauh: netip.MustParseAddrPort(fmt.Sprintf("192.168.1.%d:445", 100+i)), PID: 777})
		}
	}
	serang()
	l.putaranLAN(kini.Add(jedaLAN))
	a := l.daftarAlarmLAN()
	if len(a) != 2 {
		t.Fatalf("%+v", a)
	}
	for _, x := range a {
		aksi := "blokir"
		if x.Jenis == lan.Penyebaran {
			if x.Program != `D:\aneh\sebar.exe` {
				t.Fatal(x.Program)
			}
			aksi = "izinkan"
		}
		if _, err := l.tindakLAN(x.ID, aksi); err != nil {
			t.Fatal(aksi, err)
		}
	}
	if len(p.aturan) != 2 || len(ipDiblokir(l.kfg.Ambil())) != 1 {
		t.Fatalf("%+v", p.aturan)
	}
	if err := l.blokirPerangkat("192.168.1.66"); err != nil || len(l.kfg.Ambil().AturanFirewall) != 2 {
		t.Error("memblokir dua kali menggandakan aturan", err)
	}
	for _, x := range []string{"192.168.1.1", "192.168.1.5", "8.8.8.8", "bukan-ip", "127.0.0.1"} { // router, diri sendiri, internet
		if l.blokirPerangkat(x) == nil {
			t.Error("boleh diblokir:", x)
		}
	}
	l.bukaPerangkat("192.168.1.66")
	if len(p.aturan) != 0 || len(l.kfg.Ambil().AturanFirewall) != 0 {
		t.Error("blokir tidak dilepas")
	}
	l.lan.diam = map[string]time.Time{}
	l.putaranLAN(kini.Add(2 * jedaLAN))
	if a = l.daftarAlarmLAN(); len(a) != 1 || a[0].Jenis != lan.Serangan {
		t.Fatalf("program yang diizinkan diperingatkan lagi: %+v", a)
	}
}

func TestPerisaiLAN(t *testing.T) {
	p, l := pasangLAN(t), layananUji(t)
	l.kfg.Ubah(func(k *Konfigurasi) { k.AturanFirewall = []AturanFW{{Nama: "HanyaJasaAV_Prog_x_in", Jenis: "program"}} })
	if _, err := l.terapkanLAN([]string{"rdp"}, []string{"ngawur"}); err == nil || len(p.aturan) != 0 {
		t.Fatal("alamat salah diterima")
	}
	if _, err := l.terapkanLAN([]string{"berbagi", "rdp", "asing"}, []string{"10.8.0.0/24"}); err != nil {
		t.Fatal(err)
	}
	if r := p.aturan["HanyaJasaAV_LAN_rdp_TCP"]; !strings.HasPrefix(r, "TCP 3389 1.0.0.0-10.7.255.255,10.8.1.0-") || len(p.aturan) != 4 {
		t.Fatalf("%+v", p.aturan)
	}
	if _, err := l.terapkanLAN([]string{"kendali"}, nil); err != nil || len(p.aturan) != 1 {
		t.Fatalf("aturan lama tertinggal: %+v %v", p.aturan, err)
	}
	p.gagalTutup = "HanyaJasaAV_LAN_rdp_UDP"
	if _, err := l.terapkanLAN([]string{"berbagi", "rdp"}, nil); err == nil || len(p.aturan) != 0 || len(l.kfg.Ambil().LANTutup) != 0 {
		t.Fatalf("gagal separuh jalan, tersisa %+v", p.aturan)
	}
	if k := l.kfg.Ambil(); len(k.AturanFirewall) != 1 {
		t.Errorf("aturan lain ikut hilang: %+v", k.AturanFirewall)
	}
}

func TestAPILAN(t *testing.T) {
	pasangLAN(t)
	l := layananUji(t)
	m := l.rute()
	panggil := func(cara, u, isi string) (int, string) {
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest(cara, u, strings.NewReader(isi)))
		return w.Code, w.Body.String()
	}
	if k, b := panggil("GET", "/api/lan", ""); k != 200 || !strings.Contains(b, macHP) || strings.Contains(b, `"izin":null`) || strings.Contains(b, `"diizinkan":null`) {
		t.Fatal(k, b)
	}
	if k, b := panggil("GET", "/api/status", ""); k != 200 || !strings.Contains(b, `"lan_alarm":[]`) {
		t.Fatal(k, b)
	}
	for u, isi := range map[string]string{"perisai": `{"tutup":["rdp"],"izin":[]}`, "blokir": `{"ip":"192.168.1.10"}`, "buka": `{"ip":"192.168.1.10"}`, "nama": `{"mac":"` + macHP + `","nama":"HP"}`, "cabut-izin": `{}`, "lepas-kunci": `{}`} {
		if k, b := panggil("POST", "/api/lan/"+u, isi); k != 200 {
			t.Error(u, k, b)
		}
	}
	for u, isi := range map[string]string{"alarm": `{"id":9,"aksi":"tutup"}`, "blokir": `{"ip":"192.168.1.1"}`, "asing": `{}`} {
		if k, _ := panggil("POST", "/api/lan/"+u, isi); k == 200 {
			t.Error("diterima:", u)
		}
	}
}
