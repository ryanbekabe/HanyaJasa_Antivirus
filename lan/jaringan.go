// Paket lan berisi "LAN Security": membaca keadaan jaringan lokal, mengenali serangan dari dalam
// jaringan, dan menutup layanan Windows dari perangkat lain. Tidak ada data yang dikirim keluar.
package lan

import (
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"
)

// Tetangga adalah satu baris tabel ARP: perangkat yang pernah berbicara dengan komputer ini.
type Tetangga struct {
	Antarmuka int
	IP        netip.Addr
	MAC       string // AA-BB-CC-DD-EE-FF
	Tetap     bool   // entri statis, mis. router yang dikunci
}

// Gerbang adalah router bawaan sebuah kartu jaringan.
type Gerbang struct {
	Antarmuka int
	IP        netip.Addr
}

// Sambungan adalah satu baris tabel TCP.
type Sambungan struct {
	Dengar      bool // menunggu sambungan masuk
	Lokal, Jauh netip.AddrPort
	PID         int
}

// Antarmuka adalah kartu jaringan yang sedang menyala.
type Antarmuka struct {
	Indeks int
	Nama   string
	Awalan []netip.Prefix // alamat komputer ini beserta panjang jaringannya
}

// Keadaan adalah potret jaringan pada satu saat.
type Keadaan struct {
	Antarmuka []Antarmuka
	Gerbang   []Gerbang
	Tetangga  []Tetangga
	Sambungan []Sambungan
}

// TeksMAC menulis alamat fisik seperti Windows. Kosong bila bukan alamat satu perangkat.
func TeksMAC(b []byte) string {
	if len(b) != 6 || b[0]&1 == 1 { // siaran & multicast
		return ""
	}
	if binary.BigEndian.Uint16(b) == 0 && binary.BigEndian.Uint32(b[2:]) == 0 {
		return ""
	}
	return strings.ToUpper(strings.ReplaceAll(net.HardwareAddr(b).String(), ":", "-"))
}

// MACAcak: alamat fisik buatan sendiri, biasa dipakai HP demi privasi.
func MACAcak(mac string) bool {
	h, err := net.ParseMAC(mac)
	return err == nil && len(h) == 6 && h[0]&2 != 0
}

// baris memecah tabel iphlpapi: jumlah baris (4 byte) diikuti baris berukuran tetap.
func baris(b []byte, ukuran int, f func([]byte)) {
	if len(b) < 4 {
		return
	}
	n := int(binary.LittleEndian.Uint32(b))
	for b = b[4:]; n > 0 && len(b) >= ukuran; n-- {
		f(b[:ukuran])
		b = b[ukuran:]
	}
}

func ip4(b []byte) netip.Addr      { return netip.AddrFrom4([4]byte(b[:4])) }
func ip6(b []byte) netip.Addr      { return netip.AddrFrom16([16]byte(b[:16])).Unmap() }
func port(b []byte) uint16         { return binary.BigEndian.Uint16(b) }
func dword(b []byte, i int) uint32 { return binary.LittleEndian.Uint32(b[4*i:]) }

// uraiARP membaca MIB_IPNETTABLE.
func uraiARP(b []byte) (o []Tetangga) {
	baris(b, 24, func(r []byte) {
		n, jenis := dword(r, 1), dword(r, 5)
		if n != 6 || jenis != 3 && jenis != 4 { // 3 = dinamis, 4 = statis
			return
		}
		if t := (Tetangga{Antarmuka: int(dword(r, 0)), IP: ip4(r[16:]), MAC: TeksMAC(r[8:14]), Tetap: jenis == 4}); t.MAC != "" && !t.IP.IsMulticast() {
			o = append(o, t)
		}
	})
	return o
}

// uraiRute mengambil router bawaan dari MIB_IPFORWARDTABLE.
func uraiRute(b []byte) (o []Gerbang) {
	baris(b, 56, func(r []byte) {
		if g := ip4(r[12:]); dword(r, 0) == 0 && dword(r, 1) == 0 && !g.IsUnspecified() {
			o = append(o, Gerbang{int(dword(r, 4)), g})
		}
	})
	return o
}

// uraiTCP4 dan uraiTCP6 membaca tabel TCP_TABLE_OWNER_PID_ALL.
func uraiTCP4(b []byte) (o []Sambungan) {
	baris(b, 24, func(r []byte) {
		o = append(o, Sambungan{Dengar: dword(r, 0) == 2, PID: int(dword(r, 5)),
			Lokal: netip.AddrPortFrom(ip4(r[4:]), port(r[8:])), Jauh: netip.AddrPortFrom(ip4(r[12:]), port(r[16:]))})
	})
	return o
}

func uraiTCP6(b []byte) (o []Sambungan) {
	baris(b, 56, func(r []byte) {
		o = append(o, Sambungan{Dengar: dword(r, 12) == 2, PID: int(dword(r, 13)),
			Lokal: netip.AddrPortFrom(ip6(r), port(r[20:])), Jauh: netip.AddrPortFrom(ip6(r[24:]), port(r[44:]))})
	})
	return o
}

func antarmuka() []Antarmuka {
	d, _ := net.Interfaces()
	var o []Antarmuka
	for _, i := range d {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		a := Antarmuka{Indeks: i.Index, Nama: i.Name}
		al, _ := i.Addrs()
		for _, x := range al {
			if p, err := netip.ParsePrefix(x.String()); err == nil {
				a.Awalan = append(a.Awalan, p)
			}
		}
		o = append(o, a)
	}
	return o
}

// milikSendiri: alamat itu dipakai komputer ini.
func (k *Keadaan) milikSendiri(a netip.Addr) bool {
	for _, i := range k.Antarmuka {
		for _, p := range i.Awalan {
			if p.Addr() == a {
				return true
			}
		}
	}
	return a.IsLoopback()
}

// DiLAN: alamat perangkat lain di jaringan lokal (bukan internet, bukan komputer ini).
func (k *Keadaan) DiLAN(a netip.Addr) bool {
	if !a.IsValid() || a.IsUnspecified() || a.IsMulticast() || k.milikSendiri(a) {
		return false
	}
	if a.IsPrivate() || a.IsLinkLocalUnicast() {
		return true
	}
	for _, i := range k.Antarmuka {
		for _, p := range i.Awalan {
			if p.Contains(a) {
				return true
			}
		}
	}
	return false
}

// sasaranCari menyusun alamat yang disapa saat mencari perangkat: jaringan yang punya router, paling
// besar 1.024 alamat. Jaringan yang lebih besar dibatasi pada /24 di sekitar komputer ini.
func (k *Keadaan) sasaranCari() (o []netip.Addr) {
	sudah := map[netip.Prefix]bool{}
	for _, g := range k.Gerbang {
		for _, i := range k.Antarmuka {
			for _, p := range i.Awalan {
				if i.Indeks != g.Antarmuka || !p.Addr().Is4() || !p.Addr().IsPrivate() || !p.Contains(g.IP) {
					continue
				}
				if p.Bits() < 22 {
					p = netip.PrefixFrom(p.Addr(), 24)
				}
				if m := p.Masked(); !sudah[m] {
					sudah[m] = true
					for a := m.Addr().Next(); m.Contains(a) && m.Contains(a.Next()); a = a.Next() {
						if a != p.Addr() {
							o = append(o, a)
						}
					}
				}
			}
		}
	}
	return o
}

// Sapa mengirim satu paket UDP kecil ke tiap alamat supaya Windows menanyakan alamat fisiknya (ARP).
// Perangkat yang menyala menjawab ARP walau firewall-nya menolak paket itu.
func (k *Keadaan) Sapa() (int, error) {
	d := k.sasaranCari()
	if len(d) == 0 {
		return 0, fmt.Errorf("tidak ada jaringan lokal dengan router di komputer ini")
	}
	c, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	for _, a := range d {
		c.WriteToUDPAddrPort([]byte{0}, netip.AddrPortFrom(a, 9)) // port 9 = discard
		time.Sleep(3 * time.Millisecond)
	}
	return len(d), nil
}
