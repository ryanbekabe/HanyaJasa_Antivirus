// Paket internet berisi fitur "Internet Security": perlindungan web lewat
// berkas hosts, firewall Windows, dan pemantau koneksi jaringan.
package internet

import (
	"bufio"
	"io"
	"net/netip"
	"sort"
	"strings"
)

// DomainSah memeriksa nama domain secara sederhana.
func DomainSah(d string) bool {
	if len(d) < 3 || len(d) > 253 || !strings.Contains(d, ".") || strings.HasPrefix(d, ".") || strings.HasSuffix(d, ".") {
		return false
	}
	for _, c := range d {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_') {
			return false
		}
	}
	return d != "localhost" && d != "localhost.localdomain"
}

// BacaDomain membaca daftar domain berformat hosts ("0.0.0.0 domain") atau satu domain per baris.
func BacaDomain(r io.Reader) []string {
	set := map[string]bool{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		b := sc.Text()
		if i := strings.IndexAny(b, "#;!"); i >= 0 {
			b = b[:i]
		}
		f := strings.Fields(strings.ToLower(b))
		var d string
		switch len(f) {
		case 1:
			d = f[0]
		case 2:
			d = f[1]
		default:
			continue
		}
		if DomainSah(d) {
			set[d] = true
		}
	}
	out := make([]string, 0, len(set))
	for d := range set {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

// BacaIP membaca daftar alamat IP atau CIDR (satu per baris, komentar ; atau #).
// Alamat lokal/privat diabaikan agar jaringan sendiri tidak ikut terblokir.
func BacaIP(r io.Reader) []netip.Prefix {
	set := map[netip.Prefix]bool{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		b := sc.Text()
		if i := strings.IndexAny(b, "#;"); i >= 0 {
			b = b[:i]
		}
		f := strings.Fields(b)
		if len(f) == 0 {
			continue
		}
		var p netip.Prefix
		if strings.Contains(f[0], "/") {
			x, err := netip.ParsePrefix(f[0])
			if err != nil {
				continue
			}
			p = x.Masked()
		} else {
			a, err := netip.ParseAddr(f[0])
			if err != nil {
				continue
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		a := p.Addr()
		if a.IsPrivate() || a.IsLoopback() || a.IsUnspecified() || a.IsLinkLocalUnicast() || p.Bits() < 8 {
			continue
		}
		set[p] = true
	}
	out := make([]netip.Prefix, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

// DaftarIP memeriksa apakah sebuah alamat termasuk daftar IP berbahaya.
type DaftarIP struct{ awalan []netip.Prefix }

// DaftarIPBaru membuat pencocok IP.
func DaftarIPBaru(p []netip.Prefix) *DaftarIP { return &DaftarIP{p} }

// Berisi mengembalikan awalan yang cocok, atau string kosong.
func (d *DaftarIP) Berisi(ip string) string {
	if d == nil {
		return ""
	}
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ""
	}
	a = a.Unmap()
	for _, p := range d.awalan {
		if p.Contains(a) {
			return p.String()
		}
	}
	return ""
}

// Jumlah awalan dalam daftar.
func (d *DaftarIP) Jumlah() int {
	if d == nil {
		return 0
	}
	return len(d.awalan)
}
