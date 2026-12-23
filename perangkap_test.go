package main

import (
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/lan"
	"hanyajasa/antivirus/sistem"
)

func TestPerangkapLAN(t *testing.T) {
	p, l, kini := pasangLAN(t), layananUji(t), time.Now()
	if k := l.kfg.Ambil(); k.LANPerangkap || k.LANLogin || len(k.LANPort) == 0 {
		t.Fatal("bawaan salah")
	}
	pesan := l.aturPelengkapLAN("lan_perangkap", true)
	if !strings.Contains(pesan, "AKTIF di port 111, 1433, 5900") || !strings.Contains(pesan, "port 23 dilewati") {
		t.Fatal(pesan)
	}
	if !l.kfg.Ambil().LANJaga || p.aturan[aturanPerangkap] != "izin 111,1433,5900" {
		t.Fatalf("%+v", p.aturan)
	}
	// Sambungan sungguhan diterima lalu langsung ditutup. Dari komputer ini sendiri tidak dihitung.
	c, err := net.Dial("tcp4", p.telinga[1433].Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil || errors.Is(err, net.ErrClosed) {
		t.Error("umpan mengirim sesuatu:", err)
	}
	c.Close()
	for _, x := range []string{"192.168.1.5", "127.0.0.1", "8.8.8.8"} {
		l.sentuhPerangkap(netip.MustParseAddr(x), 1433, kini)
	}
	if a := l.daftarAlarmLAN(); len(a) != 0 {
		t.Fatalf("salah peringatan: %+v", a)
	}
	l.sentuhPerangkap(netip.MustParseAddr("192.168.1.66"), 1433, kini)
	l.sentuhPerangkap(netip.MustParseAddr("192.168.1.66"), 111, kini)
	a := l.daftarAlarmLAN()
	if len(a) != 1 || a[0].Jenis != lan.Perangkap || a[0].MAC != macJahat || !strings.Contains(a[0].Ket, "111, 1433") || !slices.Contains(a[0].Aksi, "blokir") {
		t.Fatalf("%+v", a)
	}
	if _, err := l.tindakLAN(a[0].ID, "blokir"); err != nil || !slices.Contains(ipDiblokir(l.kfg.Ambil()), "192.168.1.66") {
		t.Fatal(err)
	}
	if err := l.aturPortUmpan([]int{5900, 5900, 2323}); err != nil || p.aturan[aturanPerangkap] != "izin 2323,5900" {
		t.Fatalf("%v %+v", err, p.aturan)
	}
	for _, d := range [][]int{nil, {0}, {70000}, {l.kfg.Ambil().Port}, {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}} {
		if l.aturPortUmpan(d) == nil {
			t.Error("diterima:", d)
		}
	}
	// Mematikan penjaga ikut menutup port dan aturannya.
	alamat := p.telinga[5900].Addr().String()
	l.kfg.Ubah(func(k *Konfigurasi) { k.LANJaga = false })
	l.putaranLAN(time.Now())
	if _, ada := p.aturan[aturanPerangkap]; ada {
		t.Error("aturan firewall tertinggal")
	}
	if c, err := net.Dial("tcp4", alamat); err == nil {
		c.Close()
		t.Error("port umpan masih terbuka")
	}
	l.sentuhPerangkap(netip.MustParseAddr("192.168.1.10"), 5900, kini)
	if len(l.daftarAlarmLAN()) != 0 {
		t.Error("peringatan setelah dimatikan")
	}
}

func TestLoginGagalLAN(t *testing.T) {
	p, l := pasangLAN(t), layananUji(t)
	p.auditGagal = errors.New("ditolak")
	if s := l.aturPelengkapLAN("lan_login", true); !strings.Contains(s, "ditolak") || l.lan.login.aktif {
		t.Fatal(s)
	}
	p.auditGagal = nil
	p.audit = sistem.AuditSukses
	if s := l.aturPelengkapLAN("lan_login", true); s != "Pengawas login gagal AKTIF" || p.audit != sistem.AuditSukses|sistem.AuditGagal {
		t.Fatal(s, p.audit)
	}
	tambah := func(ip, akun string, n int) {
		for i := 0; i < n; i++ {
			p.login = append(p.login, sistem.GagalLogin{Waktu: time.Now(), IP: ip, Akun: akun})
		}
	}
	tambah("192.168.1.10", "Budi", batasLogin-1)
	tambah("192.168.1.5", "Budi", 50) // komputer ini sendiri
	tambah("::1", "Budi", 50)
	l.putaranLogin(time.Now())
	if a := l.daftarAlarmLAN(); len(a) != 0 {
		t.Fatalf("salah peringatan: %+v", a)
	}
	tambah("::ffff:192.168.1.66", "Administrator", batasLogin)
	tambah("203.0.113.9", "admin", 100)
	l.putaranLogin(time.Now())
	a := l.daftarAlarmLAN()
	if len(a) != 2 {
		t.Fatalf("%+v", a)
	}
	for _, x := range a {
		luar := x.IP == "203.0.113.9"
		if luar != (x.Tingkat == lan.Berbahaya) || luar != strings.Contains(x.Ket, "internet") || !strings.Contains(strings.ToLower(x.Ket), "admin") {
			t.Errorf("%+v", x)
		}
		if _, err := l.tindakLAN(x.ID, "blokir"); err != nil {
			t.Error(x.IP, err)
		}
	}
	// Pengaturan audit Windows dikembalikan, juga bila percobaan pertama gagal.
	p.auditGagal = errors.New("ditolak")
	l.aturPelengkapLAN("lan_login", false)
	if l.kfg.Ambil().LoginSemula == nil {
		t.Fatal("kegagalan memulihkan audit dilupakan")
	}
	p.auditGagal = nil
	l.putaranLAN(time.Now().Add(time.Hour))
	if p.audit != sistem.AuditSukses || l.kfg.Ambil().LoginSemula != nil {
		t.Fatal("audit tidak dikembalikan", p.audit)
	}
	// Yang sudah menyala sebelum aplikasi tidak ikut dimatikan.
	p.audit = sistem.AuditGagal
	l.aturPelengkapLAN("lan_login", true)
	l.aturPelengkapLAN("lan_login", false)
	if p.audit != sistem.AuditGagal {
		t.Fatal("audit milik pengguna diubah")
	}
}
