package internet

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	tandaAwal  = "# >>> HanyaJasa Antivirus - Perlindungan Web (jangan diubah manual)"
	tandaAkhir = "# <<< HanyaJasa Antivirus"
	// MaksDomain membatasi ukuran hosts agar layanan DNS Windows tetap cepat.
	MaksDomain = 60000
)

// JalurHosts mengembalikan lokasi berkas hosts sistem.
func JalurHosts() string {
	if runtime.GOOS == "windows" {
		root := os.Getenv("SystemRoot")
		if root == "" {
			root = `C:\Windows`
		}
		return filepath.Join(root, "System32", "drivers", "etc", "hosts")
	}
	return "/etc/hosts"
}

// buangBagian menghapus bagian milik HanyaJasa dari isi hosts.
func buangBagian(isi string) string {
	var out []string
	di := false
	sc := bufio.NewScanner(strings.NewReader(isi))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		b := sc.Text()
		switch {
		case strings.TrimSpace(b) == tandaAwal:
			di = true
		case strings.TrimSpace(b) == tandaAkhir:
			di = false
		case !di:
			out = append(out, b)
		}
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\r\n")
}

// tulisHosts menunggu sebentar bila berkasnya sedang dibuka program lain. Antivirus dan layanan DNS membacanya sesaat
// setelah ditulis, jadi mengubahnya dua kali berdekatan bisa ditolak Windows.
func tulisHosts(jalur, isi string) (err error) {
	for batas := time.Now().Add(5 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		if err = os.WriteFile(jalur, []byte(isi), 0o644); err == nil || !sedangDipakai(err) || time.Now().After(batas) {
			return err
		}
	}
}

func sedangDipakai(err error) bool {
	var k syscall.Errno
	return runtime.GOOS == "windows" && errors.As(err, &k) && (k == 32 || k == 33 || k == 1224) // SHARING, LOCK, USER_MAPPED_FILE
}

// TerapkanHosts menulis domain berbahaya ke hosts (diarahkan ke 0.0.0.0).
// Isi hosts milik pengguna di luar bagian HanyaJasa tetap dipertahankan.
// Membutuhkan hak Administrator di Windows.
func TerapkanHosts(jalur string, domain []string, izin map[string]bool) (int, error) {
	lama, err := os.ReadFile(jalur)
	if err != nil && !os.IsNotExist(err) {
		return 0, err
	}
	var sb strings.Builder
	sb.WriteString(buangBagian(string(lama)))
	sb.WriteString("\r\n\r\n" + tandaAwal + "\r\n")
	n := 0
	for _, d := range domain {
		if izin[d] || n >= MaksDomain {
			continue
		}
		sb.WriteString("0.0.0.0 " + d + "\r\n")
		n++
	}
	sb.WriteString(tandaAkhir + "\r\n")
	if err := tulisHosts(jalur, sb.String()); err != nil {
		return 0, fmt.Errorf("gagal menulis %s (jalankan sebagai Administrator): %w", jalur, err)
	}
	return n, nil
}

// LepasHosts menghapus bagian HanyaJasa dari hosts.
func LepasHosts(jalur string) error {
	lama, err := os.ReadFile(jalur)
	if err != nil {
		return err
	}
	baru := buangBagian(string(lama)) + "\r\n"
	if baru == string(lama) {
		return nil
	}
	if err := tulisHosts(jalur, baru); err != nil {
		return fmt.Errorf("gagal menulis %s (jalankan sebagai Administrator): %w", jalur, err)
	}
	return nil
}

// HitungHosts menghitung domain yang sedang diblokir oleh HanyaJasa.
// Hasilnya diingat selama berkas tidak berubah (dasbor bertanya tiap 2 detik).
func HitungHosts(jalur string) int {
	st, err := os.Stat(jalur)
	if err != nil {
		return 0
	}
	ingatan.Lock()
	defer ingatan.Unlock()
	if ingatan.jalur == jalur && ingatan.waktu.Equal(st.ModTime()) && ingatan.ukuran == st.Size() {
		return ingatan.n
	}
	b, err := os.ReadFile(jalur)
	if err != nil {
		return 0
	}
	n, di := 0, false
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		switch {
		case l == tandaAwal:
			di = true
		case l == tandaAkhir:
			di = false
		case di && strings.HasPrefix(l, "0.0.0.0 "):
			n++
		}
	}
	ingatan.jalur, ingatan.waktu, ingatan.ukuran, ingatan.n = jalur, st.ModTime(), st.Size(), n
	return n
}

var ingatan struct {
	sync.Mutex
	jalur  string
	waktu  time.Time
	ukuran int64
	n      int
}
