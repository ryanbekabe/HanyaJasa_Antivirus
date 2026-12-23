package main

import (
	"net"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"hanyajasa/antivirus/lan"
	"hanyajasa/antivirus/sistem"
)

// Jaringan, firewall, tabel ARP, dan folder berbagi sungguhan.
func TestLANWindows(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("mengubah firewall dan folder berbagi; hanya dijalankan di GitHub Actions")
	}
	ps := func(s string) string {
		t.Helper()
		o, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop';"+s).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v %s", s, err, o)
		}
		return strings.TrimSpace(string(o))
	}
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	k, err := lan.Baca()
	if err != nil {
		t.Fatal(err)
	}
	if len(k.Antarmuka) == 0 || len(k.Gerbang) == 0 || len(k.Tetangga) == 0 || !slices.ContainsFunc(k.Sambungan, func(s lan.Sambungan) bool {
		return s.Dengar && s.PID == os.Getpid() && int(s.Lokal.Port()) == ln.Addr().(*net.TCPAddr).Port
	}) {
		t.Fatalf("jaringan tidak terbaca: %+v %+v %+v", k.Antarmuka, k.Gerbang, k.Tetangga)
	}
	t.Logf("%d perangkat di tabel ARP, router %v", len(k.Tetangga), k.Gerbang)

	l := layananUji(t)
	t.Cleanup(func() {
		l.terapkanLAN(nil, nil)
		l.sibuk.Lock()
		l.lepasAturanLAN(func(a AturanFW) bool { return a.Jenis == "lan-ip" })
		l.sibuk.Unlock()
	})
	hitung := func() string {
		return ps(`@(Get-NetFirewallRule -DisplayName 'HanyaJasaAV_LAN_*' -ErrorAction SilentlyContinue).Count`)
	}
	if _, err := l.terapkanLAN([]string{"berbagi", "rdp", "kendali"}, []string{"192.168.1.10", "10.8.0.0/24"}); err != nil {
		t.Fatal(err)
	}
	if n := hitung(); n != "5" {
		t.Fatal("jumlah aturan:", n)
	}
	r := ps(`$r=Get-NetFirewallRule -DisplayName 'HanyaJasaAV_LAN_berbagi_TCP';"$($r.Direction) $($r.Action) $($r.Enabled) $(($r|Get-NetFirewallPortFilter).LocalPort) | $(($r|Get-NetFirewallAddressFilter).RemoteAddress)"`)
	t.Log(r)
	if !strings.HasPrefix(r, "Inbound Block True 139 445 |") || !strings.Contains(r, "10.8.1.0-192.168.1.9") || !strings.Contains(r, "fe80::/10") {
		t.Fatal("aturan salah")
	}
	if _, err := l.terapkanLAN(nil, nil); err != nil || hitung() != "0" {
		t.Fatal("Perisai LAN tidak bersih", err)
	}

	// Alamat yang tidak dipakai siapa pun di jaringan yang sama.
	g := k.Gerbang[0]
	var bebas netip.Addr
	for a := g.IP.Next(); !bebas.IsValid(); a = a.Next() {
		if k.DiLAN(a) && !slices.ContainsFunc(k.Tetangga, func(x lan.Tetangga) bool { return x.IP == a }) {
			bebas = a
		}
	}
	bebas = bebas.Next().Next()
	if err := l.blokirPerangkat(bebas.String()); err != nil || hitung() != "2" {
		t.Fatal("blokir perangkat", err)
	}
	l.bukaPerangkat(bebas.String())
	if hitung() != "0" {
		t.Fatal("blokir perangkat tidak dilepas")
	}

	const mac = "02-11-22-33-44-55"
	terkunci := func() bool {
		x, err := lan.Baca()
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(x.Tetangga, lan.Tetangga{Antarmuka: g.Antarmuka, IP: bebas, MAC: mac, Tetap: true})
	}
	if _, err := l.kunciRouterLAN(lan.Kejadian{Antarmuka: g.Antarmuka, IP: bebas, MACLama: mac}); err != nil || !terkunci() {
		t.Fatal("kunci router tidak terpasang", err)
	}
	if err := l.lepasLAN(); err != nil || terkunci() {
		t.Fatal("kunci router tidak dilepas", err)
	}

	const nama = "HJ Uji 'Кантор' $x"
	t.Setenv("HJ_NAMA", nama)
	t.Setenv("HJ_FOLDER", t.TempDir())
	ps(`New-SmbShare -Name $env:HJ_NAMA -Path $env:HJ_FOLDER -FullAccess (New-Object Security.Principal.SecurityIdentifier 'S-1-1-0').Translate([Security.Principal.NTAccount]).Value|Out-Null`)
	t.Cleanup(func() { sistem.HentikanBerbagi(nama) })
	cari := func() (b sistem.Berbagi, ada bool) {
		butir, d, err := sistem.PeriksaLAN()
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range butir {
			t.Logf("[%s] %s: %s", x.Status, x.Nama, x.Ket)
		}
		for _, x := range d {
			if x.Nama == nama {
				return x, true
			}
		}
		return b, false
	}
	if b, ada := cari(); !ada || b.Umum() != "ubah" || b.Jalur == "" {
		t.Fatalf("folder berbagi: %+v %v", b, ada)
	}
	if err := sistem.HentikanBerbagi("C$"); err == nil {
		t.Error("berbagi bawaan Windows boleh dicabut")
	}
	if err := sistem.HentikanBerbagi(nama); err != nil {
		t.Fatal(err)
	}
	if _, ada := cari(); ada {
		t.Fatal("folder masih dibagikan")
	}
}
