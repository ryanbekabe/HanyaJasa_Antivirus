package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"time"
)

// Hak memakai dasbor saat berjalan sebagai service. Akun biasa memegang token pegawai: melihat keadaan dan memindai.
// Mengubah apa pun perlu sesi admin, yang hanya bisa disahkan proses berhak Administrator dan berakhir sendiri.

type hak string

const (
	hakAdmin   hak = "admin"
	hakPegawai hak = "pegawai"
)

const umurSesi = 30 * time.Minute

const pesanTerkunci = "Pengaturan dikunci administrator. Klik kanan ikon HanyaJasa di dekat jam, lalu pilih Buka sebagai Administrator."

// modeService: komputer ini dilindungi service, dan data berada di folder yang tidak bisa dibuka akun biasa.
var modeService bool

// bolehPegawai adalah satu-satunya yang bisa dipanggil dengan token pegawai; selebihnya ditolak.
var bolehPegawai = map[string]bool{
	"GET /api/status": true, "GET /api/baki": true, "POST /api/pindai": true, "POST /api/pindai/batal": true,
}

// aksesUmum adalah isi umum\akses.json, yang bisa dibaca semua akun.
type aksesUmum struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func jalurAkses(dir string) string { return filepath.Join(dir, "umum", "akses.json") }

func tulisAkses(dir string, a aksesUmum) error {
	b, _ := json.Marshal(a)
	return os.WriteFile(jalurAkses(dir), b, 0o644)
}

func bacaAkses(dir string) (a aksesUmum, err error) {
	b, err := os.ReadFile(jalurAkses(dir))
	if err == nil {
		err = json.Unmarshal(b, &a)
	}
	return a, err
}

func acakHeks() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// sidik adalah yang disimpan dan dikirim di baris perintah, sehingga token sesinya sendiri tidak terbaca program lain.
func sidik(token string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(token))) }

var reSidik = regexp.MustCompile(`^[0-9a-f]{64}$`)

func folderSesi(dir string) string { return filepath.Join(dir, "sesi") }

// izinkanSesi mengesahkan sesi admin. Yang boleh menulis ke folder ini hanya Administrator.
func izinkanSesi(dir, s string) error {
	if !reSidik.MatchString(s) {
		return fmt.Errorf("sesi tidak dikenal")
	}
	if err := os.MkdirAll(folderSesi(dir), 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folderSesi(dir), s), nil, 0o600)
}

func sesiSah(dir, token string) bool {
	if len(token) != 32 {
		return false
	}
	j := filepath.Join(folderSesi(dir), sidik(token))
	st, err := os.Stat(j)
	if err != nil {
		return false
	}
	if u := time.Since(st.ModTime()); u > umurSesi || u < -time.Minute {
		os.Remove(j)
		return false
	}
	return true
}

func tutupSesi(dir, token string) { os.Remove(filepath.Join(folderSesi(dir), sidik(token))) }

// hakToken menentukan hak pemegang token saat berjalan sebagai service.
func hakToken(dir, tokenPegawai string) func(string) hak {
	return func(t string) hak {
		if subtle.ConstantTimeCompare([]byte(t), []byte(tokenPegawai)) == 1 {
			return hakPegawai
		}
		if sesiSah(dir, t) {
			return hakAdmin
		}
		return ""
	}
}

func hakPeminta(r *http.Request) hak { return hak(r.Header.Get(kepalaHak)) }

const kepalaHak = "X-Hak" // selalu ditimpa penjaga, jadi tidak bisa dikirim dari luar

var reDrive = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// jalurPegawai menolak alamat jaringan: service akan membukanya dengan identitas komputer ini.
func jalurPegawai(jalur []string) error {
	for _, j := range jalur {
		if runtime.GOOS == "windows" && !reDrive.MatchString(j) || !filepath.IsAbs(j) {
			return fmt.Errorf("hanya berkas dan folder di komputer ini yang bisa dipindai, mis. C:\\Users\\Nama\\Downloads")
		}
	}
	return nil
}
