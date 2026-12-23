package lan

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"
)

func ringkas(out []byte, err error) string {
	if s := strings.TrimSpace(string(out)); s != "" {
		return s
	}
	return err.Error()
}

// KunciRouter memasang alamat fisik router secara tetap di tabel ARP, sehingga balasan ARP palsu
// diabaikan. Hanya sampai Windows dimulai ulang (store=active).
func KunciRouter(antarmuka int, ip netip.Addr, mac string) error {
	return netshTetangga("set", "neighbors", strconv.Itoa(antarmuka), ip.String(), strings.ToLower(mac), "store=active")
}

// LepasRouter mengembalikan router ke ARP biasa.
func LepasRouter(antarmuka int, ip netip.Addr) error {
	return netshTetangga("delete", "neighbors", strconv.Itoa(antarmuka), ip.String())
}

// LayananTutup adalah layanan Windows yang bisa ditutup dari perangkat lain.
type LayananTutup struct {
	ID, Nama string
	TCP, UDP string // daftar port untuk netsh
}

// DaftarTutup menyusun pilihan Perisai LAN. portRDP bisa berbeda dari 3389.
func DaftarTutup(portRDP int) []LayananTutup {
	r := strconv.Itoa(portRDP)
	return []LayananTutup{
		{"berbagi", "Berbagi berkas & printer", "139,445", "137,138"},
		{"rdp", "Remote Desktop", r, r},
		{"kendali", "Kendali jarak jauh (RPC, WinRM, SSH)", "22,135,5985,5986", ""},
	}
}

// BacaIzin membaca alamat IPv4 atau jaringan yang tetap boleh masuk.
func BacaIzin(d []string) ([]netip.Prefix, error) {
	var o []netip.Prefix
	for _, s := range d {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			a, e := netip.ParseAddr(s)
			if e != nil {
				return nil, fmt.Errorf("alamat tidak dikenal: %s (contoh: 192.168.1.10 atau 10.8.0.0/24)", s)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		if !p.Addr().Is4() {
			return nil, fmt.Errorf("hanya alamat IPv4 yang bisa diizinkan: %s", s)
		}
		if p.Bits() < 8 {
			return nil, fmt.Errorf("jaringan terlalu luas: %s (paling luas /8)", s)
		}
		o = append(o, p.Masked())
	}
	return o, nil
}

// RentangSelain menyusun remoteip netsh yang mencakup semua alamat kecuali yang diizinkan. Aturan blokir
// selalu menang atas aturan izin di Windows Firewall, jadi pengecualian harus dikeluarkan dari blokirnya.
// IPv6 selalu ikut diblokir.
func RentangSelain(izin []netip.Prefix) []string {
	type r struct{ a, b uint64 }
	var d []r
	for _, p := range izin {
		x := p.Masked().Addr().As4()
		a := uint64(binary.BigEndian.Uint32(x[:]))
		d = append(d, r{a, a + 1<<(32-p.Bits()) - 1})
	}
	sort.Slice(d, func(i, j int) bool { return d[i].a < d[j].a })
	teks := func(n uint64) string {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(n))
		return netip.AddrFrom4(b).String()
	}
	var o []string
	mulai, akhir := uint64(1<<24), uint64(0xDFFFFFFF) // 1.0.0.0 – 223.255.255.255
	tambah := func(a, b uint64) {
		if a == b {
			o = append(o, teks(a))
		} else if a < b {
			o = append(o, teks(a)+"-"+teks(b))
		}
	}
	for _, x := range d {
		if x.a > akhir {
			break
		}
		if x.a > mulai {
			tambah(mulai, x.a-1)
		}
		mulai = max(mulai, x.b+1)
	}
	tambah(mulai, akhir)
	return append(o, "2000::/3", "fc00::/7", "fe80::/10")
}
