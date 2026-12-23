package lan

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func ip(s string) netip.Addr { return netip.MustParseAddr(s) }

func potret(router string, lain ...string) *Keadaan {
	k := &Keadaan{Antarmuka: []Antarmuka{{Indeks: 7, Nama: "Wi-Fi", Awalan: []netip.Prefix{netip.MustParsePrefix("192.168.1.5/24")}}},
		Gerbang: []Gerbang{{7, ip("192.168.1.1")}}}
	if router != "" {
		k.Tetangga = append(k.Tetangga, Tetangga{Antarmuka: 7, IP: ip("192.168.1.1"), MAC: router})
	}
	for i := 0; i < len(lain); i += 2 {
		k.Tetangga = append(k.Tetangga, Tetangga{Antarmuka: 7, IP: ip(lain[i]), MAC: lain[i+1]})
	}
	return k
}

func TestUraiTabel(t *testing.T) {
	le := binary.LittleEndian
	arp := le.AppendUint32(nil, 3)
	for _, x := range []struct {
		mac   [8]byte
		ip    [4]byte
		jenis uint32
	}{{[8]byte{0x02, 1, 2, 3, 4, 5}, [4]byte{192, 168, 1, 1}, 3}, {[8]byte{255, 255, 255, 255, 255, 255}, [4]byte{192, 168, 1, 255}, 4}, {[8]byte{0, 1, 2, 3, 4, 5}, [4]byte{192, 168, 1, 9}, 2}} {
		arp = le.AppendUint32(arp, 7)
		arp = le.AppendUint32(arp, 6)
		arp = append(append(arp, x.mac[:]...), x.ip[:]...)
		arp = le.AppendUint32(arp, x.jenis)
	}
	if d := uraiARP(append(arp, make([]byte, 100)...)); len(d) != 1 || d[0] != (Tetangga{7, ip("192.168.1.1"), "02-01-02-03-04-05", false}) || !MACAcak(d[0].MAC) {
		t.Fatalf("ARP: %+v", d)
	}
	rute := make([]byte, 4+2*56)
	le.PutUint32(rute, 2)
	copy(rute[4+12:], []byte{192, 168, 1, 1})
	le.PutUint32(rute[4+16:], 7)
	copy(rute[4+56:], []byte{10, 0, 0, 0})
	if d := uraiRute(rute); len(d) != 1 || d[0] != (Gerbang{7, ip("192.168.1.1")}) {
		t.Fatalf("rute: %+v", d)
	}
	t4 := make([]byte, 28)
	t4[0], t4[4] = 1, 5
	copy(t4[8:], []byte{192, 168, 1, 5, 0x01, 0xBD, 0, 0, 192, 168, 1, 9, 0xC0, 0x00, 0, 0})
	t4[24] = 4
	if d := uraiTCP4(t4); len(d) != 1 || d[0].Lokal.String() != "192.168.1.5:445" || d[0].Jauh.String() != "192.168.1.9:49152" || d[0].PID != 4 || d[0].Dengar {
		t.Fatalf("TCP4: %+v", d)
	}
	t6 := make([]byte, 60)
	t6[0] = 1
	a, b := ip("fe80::5").As16(), ip("fe80::9").As16()
	copy(t6[4:], a[:])
	copy(t6[24:], []byte{0x0D, 0x3D})
	copy(t6[28:], b[:])
	copy(t6[48:], []byte{0xC0, 0x01})
	t6[52], t6[56] = 2, 99
	if d := uraiTCP6(t6); len(d) != 1 || d[0].Lokal.String() != "[fe80::5]:3389" || d[0].Jauh.String() != "[fe80::9]:49153" || d[0].PID != 99 || !d[0].Dengar {
		t.Fatalf("TCP6: %+v", d)
	}
	for _, x := range [][]byte{nil, {9}, {255, 255, 255, 255, 1, 2}} { // tabel terpotong tidak boleh membuat aplikasi mati
		if len(uraiARP(x))+len(uraiRute(x))+len(uraiTCP4(x))+len(uraiTCP6(x)) != 0 {
			t.Fatal("tabel rusak terbaca")
		}
	}
}

func TestRouterPalsu(t *testing.T) {
	const asli, jahat, hp = "AA-AA-AA-AA-AA-01", "AA-AA-AA-AA-AA-66", "AA-AA-AA-AA-AA-10"
	var p Penjaga
	pindah := 0
	p.Pindah = func(netip.Addr, string, string) { pindah++ }
	aman := func(k *Keadaan) {
		t.Helper()
		if e := p.Router(k); len(e) != 0 {
			t.Fatalf("salah peringatan: %+v", e)
		}
	}
	aman(potret(asli, "192.168.1.10", hp, "192.168.1.66", jahat))
	aman(potret("", "192.168.1.10", hp)) // router belum menjawab
	aman(potret(asli, "192.168.1.10", hp, "192.168.1.66", jahat))
	e := p.Router(potret(jahat, "192.168.1.10", hp, "192.168.1.66", jahat))
	if len(e) != 1 || e[0].Tingkat != Berbahaya || e[0].MACLama != asli || e[0].MAC != jahat || !strings.Contains(e[0].Ket, "192.168.1.66") {
		t.Fatalf("ARP spoofing: %+v", e)
	}
	if e = p.Router(potret(jahat, "192.168.1.10", hp, "192.168.1.66", jahat)); len(e) != 1 || p.Dasar(7, ip("192.168.1.1")) != asli {
		t.Fatal("alamat palsu dianggap sah pada putaran kedua")
	}
	aman(potret(asli, "192.168.1.10", hp))
	// Router diganti sungguhan: tetap ditanyakan, tetapi tidak disebut berbahaya.
	const baru = "BB-BB-BB-BB-BB-01"
	if e = p.Router(potret(baru, "192.168.1.10", hp)); len(e) != 1 || e[0].Tingkat != Mencurigakan {
		t.Fatalf("router baru: %+v", e)
	}
	p.Terima(7, baru)
	aman(potret(baru, "192.168.1.10", hp))
	// Pindah Wi-Fi yang kebetulan memakai alamat router sama.
	aman(potret("CC-CC-CC-CC-CC-01", "192.168.1.10", "CC-CC-CC-CC-CC-10"))
	if pindah != 1 {
		t.Fatal("pindah jaringan tidak dikenali")
	}
	k := potret("DD-DD-DD-DD-DD-01")
	k.Gerbang[0].IP, k.Tetangga[0].IP = ip("192.168.0.1"), ip("192.168.0.1")
	aman(k)
}

func sambung(k *Keadaan, lokal, jauh string, pid int) {
	k.Sambungan = append(k.Sambungan, Sambungan{Lokal: netip.MustParseAddrPort(lokal), Jauh: netip.MustParseAddrPort(jauh), PID: pid})
}

func TestSambunganMencurigakan(t *testing.T) {
	dasar := func() *Keadaan {
		k := potret("AA-AA-AA-AA-AA-01", "192.168.1.9", "AA-AA-AA-AA-AA-09")
		for _, p := range []int{135, 445, 3389, 5357, 7680, 8080, 49664} {
			k.Sambungan = append(k.Sambungan, Sambungan{Dengar: true, Lokal: netip.MustParseAddrPort(fmt.Sprintf("0.0.0.0:%d", p)), PID: 4})
		}
		return k
	}
	t0 := time.Now()
	uji := func(nama string, isi func(k *Keadaan, i int), putaran int, jeda time.Duration, mau string) {
		var p Penjaga
		var e []Kejadian
		p.Sambungan(dasar(), t0)
		for i := 0; i < putaran; i++ {
			k := dasar()
			isi(k, i)
			e = append(e, p.Sambungan(k, t0.Add(time.Duration(i+1)*jeda))...)
		}
		dapat := ""
		if len(e) > 0 {
			dapat = e[0].Jenis
		}
		if dapat != mau {
			t.Errorf("%s: %q, harus %q (%+v)", nama, dapat, mau, e)
		}
	}
	uji("tebak sandi RDP", func(k *Keadaan, i int) { sambung(k, "192.168.1.5:3389", fmt.Sprintf("192.168.1.9:%d", 50000+i), 900) }, 25, 3*time.Second, Serangan)
	uji("satu sesi RDP lama", func(k *Keadaan, i int) { sambung(k, "192.168.1.5:3389", "192.168.1.9:50000", 900) }, 200, 5*time.Second, "")
	uji("sambungan masuk yang jarang", func(k *Keadaan, i int) { sambung(k, "192.168.1.5:445", fmt.Sprintf("192.168.1.9:%d", 50000+i), 4) }, 60, 30*time.Second, "")
	uji("pindai port", func(k *Keadaan, i int) {
		for n, p := range []int{135, 445, 3389, 5357, 7680, 8080} {
			sambung(k, fmt.Sprintf("192.168.1.5:%d", p), fmt.Sprintf("192.168.1.9:%d", 51000+n), 0)
		}
	}, 1, 5*time.Second, Serangan)
	uji("worm", func(k *Keadaan, i int) { sambung(k, "192.168.1.5:52000", fmt.Sprintf("192.168.1.%d:445", 20+i), 777) }, 20, 3*time.Second, Penyebaran)
	uji("NAS dan printer biasa", func(k *Keadaan, i int) {
		sambung(k, fmt.Sprintf("192.168.1.5:%d", 52000+i), fmt.Sprintf("192.168.1.%d:445", 20+i%3), 777)
	}, 60, 2*time.Second, "")
	uji("peramban ke internet", func(k *Keadaan, i int) {
		sambung(k, fmt.Sprintf("192.168.1.5:%d", 52000+i), fmt.Sprintf("8.8.8.%d:445", i), 777)
	}, 60, time.Second, "")

	// Sambungan yang sudah ada saat penjaga menyala bukan serangan baru.
	var p Penjaga
	k := dasar()
	for i := 0; i < 40; i++ {
		sambung(k, "192.168.1.5:445", fmt.Sprintf("192.168.1.9:%d", 50000+i), 4)
	}
	if e := append(p.Sambungan(k, t0), p.Sambungan(k, t0.Add(5*time.Second))...); len(e) != 0 {
		t.Errorf("sambungan lama: %+v", e)
	}
	p.Sambungan(dasar(), t0.Add(time.Hour))
	if len(p.lihat)+len(p.hilang) != 0 {
		t.Error("catatan sambungan tidak pernah dibersihkan")
	}
}

func TestRentangSelain(t *testing.T) {
	izin, err := BacaIzin([]string{" 192.168.1.10 ", "", "10.8.0.0/24", "10.8.0.7", "192.168.1.11"})
	if err != nil {
		t.Fatal(err)
	}
	if s := strings.Join(RentangSelain(izin), ","); s != "1.0.0.0-10.7.255.255,10.8.1.0-192.168.1.9,192.168.1.12-223.255.255.255,2000::/3,fc00::/7,fe80::/10" {
		t.Fatal(s)
	}
	if s := RentangSelain(nil)[0]; s != "1.0.0.0-223.255.255.255" {
		t.Fatal(s)
	}
	for _, x := range []string{"abc", "192.168.1.300", "0.0.0.0/0", "fe80::1", "192.168.1.1-192.168.1.9", "1.1.1.1,any"} {
		if _, err := BacaIzin([]string{x}); err == nil {
			t.Error("diterima:", x)
		}
	}
}

func TestSasaranCari(t *testing.T) {
	k := potret("")
	if d := k.sasaranCari(); len(d) != 253 || d[0] != ip("192.168.1.1") || d[252] != ip("192.168.1.254") {
		t.Fatal(len(d), d)
	}
	k.Antarmuka[0].Awalan[0] = netip.MustParsePrefix("192.168.1.5/16")
	if d := k.sasaranCari(); len(d) != 253 {
		t.Fatal("jaringan besar tidak dibatasi:", len(d))
	}
	k.Antarmuka[0].Awalan[0] = netip.MustParsePrefix("103.10.1.5/24") // alamat publik tidak pernah disapa
	k.Gerbang[0].IP = ip("103.10.1.1")
	if d := k.sasaranCari(); len(d) != 0 {
		t.Fatal(d)
	}
}
