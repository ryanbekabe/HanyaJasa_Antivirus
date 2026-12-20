package internet

import (
	"encoding/csv"
	"net"
	"runtime"
	"strconv"
	"strings"

	"hanyajasa/antivirus/sistem"
)

// Koneksi adalah satu baris koneksi jaringan aktif.
type Koneksi struct {
	Proto   string `json:"proto"`
	Lokal   string `json:"lokal"`
	Jauh    string `json:"jauh"`
	IPJauh  string `json:"ip_jauh"`
	Status  string `json:"status"`
	PID     int    `json:"pid"`
	Program string `json:"program"`
	Bahaya  string `json:"bahaya,omitempty"`
}

// BacaNetstat mengurai keluaran "netstat -ano" Windows. Hanya kolom data yang
// dipakai sehingga tetap berfungsi pada Windows berbahasa apa pun.
func BacaNetstat(out string) []Koneksi {
	var k []Koneksi
	for _, b := range strings.Split(out, "\n") {
		f := strings.Fields(b)
		if len(f) < 4 {
			continue
		}
		p := strings.ToUpper(f[0])
		if p != "TCP" && p != "UDP" {
			continue
		}
		pid, err := strconv.Atoi(f[len(f)-1])
		if err != nil {
			continue
		}
		c := Koneksi{Proto: p, Lokal: f[1], Jauh: f[2], PID: pid}
		if len(f) >= 5 {
			c.Status = strings.Join(f[3:len(f)-1], " ")
		}
		if h, _, err := net.SplitHostPort(c.Jauh); err == nil {
			if i := strings.Index(h, "%"); i >= 0 {
				h = h[:i]
			}
			c.IPJauh = h
		}
		k = append(k, c)
	}
	return k
}

// BacaTasklist mengurai "tasklist /fo csv /nh" menjadi peta PID -> nama program.
func BacaTasklist(out string) map[int]string {
	m := map[int]string{}
	r := csv.NewReader(strings.NewReader(out))
	r.FieldsPerRecord = -1
	rec, _ := r.ReadAll()
	for _, x := range rec {
		if len(x) >= 2 {
			if pid, err := strconv.Atoi(strings.TrimSpace(x[1])); err == nil {
				m[pid] = x[0]
			}
		}
	}
	return m
}

func ipPublik(s string) bool {
	ip := net.ParseIP(s)
	return ip != nil && !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsUnspecified() && !ip.IsLinkLocalUnicast() && !ip.IsMulticast()
}

// DaftarKoneksi mengambil koneksi aktif yang menuju alamat publik dan
// menandai yang tercantum di daftar IP berbahaya.
func DaftarKoneksi(bahaya *DaftarIP) ([]Koneksi, error) {
	if runtime.GOOS != "windows" {
		return nil, nil
	}
	out, err := sistem.Perintah("netstat", "-ano").Output()
	if err != nil {
		return nil, err
	}
	tl, _ := sistem.Perintah("tasklist", "/fo", "csv", "/nh").Output()
	nama := BacaTasklist(string(tl))
	var hasil []Koneksi
	for _, c := range BacaNetstat(string(out)) {
		if !ipPublik(c.IPJauh) {
			continue
		}
		c.Program = nama[c.PID]
		if p := bahaya.Berisi(c.IPJauh); p != "" {
			c.Bahaya = "IP masuk daftar berbahaya (" + p + ")"
		}
		hasil = append(hasil, c)
	}
	return hasil, nil
}
