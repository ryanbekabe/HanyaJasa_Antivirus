// Paket protokol berisi yang dipakai bersama oleh HanyaJasa Antivirus dan HanyaJasa Pusat.
//
// Arahnya satu: komputer melapor, Pusat mencatat. Jawaban Pusat hanya tanda terima; tidak ada bagian protokol ini yang
// bisa menyuruh komputer melakukan sesuatu.
package protokol

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// JedaLapor adalah jarak antarlaporan. Komputer dianggap luring setelah beberapa laporan terlewat.
const JedaLapor = time.Minute

// Batas satu laporan.
const (
	MaksKejadian = 100
	MaksIsi      = 128 << 10
)

// Laporan tidak pernah memuat nama berkas, jalur, nama akun, atau alamat web: di kantor, nama berkas pun bisa
// berisi data pelanggan. Bidang baru harus memenuhi syarat yang sama.
type Laporan struct {
	Nama            string     `json:"nama"` // nama komputer
	OS              string     `json:"os"`
	Versi           string     `json:"versi"`
	Service         bool       `json:"service"`
	Pantau          bool       `json:"pantau"`
	PantauSaja      bool       `json:"pantau_saja"`
	Ransomware      bool       `json:"ransomware"`
	Web             bool       `json:"web"`
	IP              bool       `json:"ip"`
	WindowsMati     []string   `json:"windows_mati"`
	Tanda           int        `json:"tanda"`
	UsiaTandaJam    int        `json:"usia_tanda_jam"` // -1 = belum pernah diperbarui
	Karantina       int        `json:"karantina"`
	AlarmRansomware bool       `json:"alarm_ransomware"`
	AlarmLAN        int        `json:"alarm_lan"`
	VirusMenunggu   int        `json:"virus_menunggu"` // program terdeteksi yang belum diputuskan
	Kejadian        []Kejadian `json:"kejadian"`
}

// Kejadian adalah satu ancaman yang ditemukan. Yang berulang digabung ke Kali.
type Kejadian struct {
	ID       string    `json:"id"`
	Waktu    time.Time `json:"waktu"`
	Sumber   string    `json:"sumber"`
	Tingkat  string    `json:"tingkat"`
	Nama     string    `json:"nama"`
	Tindakan string    `json:"tindakan"`
	Kali     int       `json:"kali"`
}

type Daftar struct {
	Rahasia string `json:"rahasia"`
	Nama    string `json:"nama"`
}

type Terdaftar struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

type Tanda struct {
	Diterima []string `json:"diterima"` // ID kejadian yang sudah tersimpan
}

var reNama = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/!-]{0,79}$`)

// NamaAncaman menyisakan nama yang aman dikirim. Mesin menambahkan nama berkas untuk isi ZIP, dan tanda buatan sendiri
// memuat teks yang diketik pengguna; keduanya dibuang.
func NamaAncaman(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), " ")
	if strings.HasPrefix(s, "Saya.") {
		return "Saya"
	}
	if !reNama.MatchString(s) {
		return "Lainnya"
	}
	return s
}

// Rapi membuang karakter kendali dan memotong teks yang datang dari luar.
func Rapi(s string, maks int) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	if r := []rune(s); len(r) > maks {
		s = string(r[:maks])
	}
	return strings.TrimSpace(s)
}

// Kode pendaftaran membawa alamat Pusat, sidik SHA-256 sertifikatnya, dan rahasia yang jumlah pakainya terbatas.
// Karena sidik ikut di dalamnya, komputer tidak bisa diarahkan ke Pusat palsu di jaringan yang sama.
type Kode struct {
	Alamat  string
	Sidik   string // heksadesimal
	Rahasia string // heksadesimal
}

const (
	awalanKode   = "HJP1-"
	panjangSidik = sha256.Size
	panjangRhs   = 16
	panjangCek   = 4
)

var errKode = errors.New("kode pendaftaran salah atau tidak lengkap; salin seluruhnya dari HanyaJasa Pusat")

func (k Kode) String() string {
	s, _ := hex.DecodeString(k.Sidik)
	r, _ := hex.DecodeString(k.Rahasia)
	b := append(append(append([]byte{}, s...), r...), k.Alamat...)
	c := sha256.Sum256(b)
	return awalanKode + base64.RawURLEncoding.EncodeToString(append(b, c[:panjangCek]...))
}

func BacaKode(s string) (k Kode, err error) {
	s, ada := strings.CutPrefix(strings.Join(strings.Fields(s), ""), awalanKode)
	b, err := base64.RawURLEncoding.DecodeString(s)
	if !ada || err != nil || len(b) <= panjangSidik+panjangRhs+panjangCek {
		return k, errKode
	}
	b, cek := b[:len(b)-panjangCek], b[len(b)-panjangCek:]
	if c := sha256.Sum256(b); string(c[:panjangCek]) != string(cek) {
		return k, errKode
	}
	k = Kode{Sidik: hex.EncodeToString(b[:panjangSidik]), Rahasia: hex.EncodeToString(b[panjangSidik : panjangSidik+panjangRhs]), Alamat: string(b[panjangSidik+panjangRhs:])}
	if host, port, err := net.SplitHostPort(k.Alamat); err != nil || host == "" || port == "" {
		return k, errKode
	}
	return k, nil
}

func Sidik(sertifikat []byte) string {
	s := sha256.Sum256(sertifikat)
	return hex.EncodeToString(s[:])
}

var ErrSidik = errors.New("sertifikat HanyaJasa Pusat tidak cocok dengan kode pendaftaran")

// Klien hanya mau berbicara dengan pemegang sertifikat yang sidiknya cocok. Proxy dan pengalihan diabaikan.
func Klien(sidik string) *http.Client {
	return &http.Client{
		Timeout:       20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			DisableKeepAlives:   true,
			TLSHandshakeTimeout: 10 * time.Second,
			TLSClientConfig: &tls.Config{
				MinVersion:         tls.VersionTLS13,
				InsecureSkipVerify: true, // rantai CA diganti pencocokan sidik di bawah
				VerifyConnection: func(k tls.ConnectionState) error {
					var s *x509.Certificate
					if len(k.PeerCertificates) > 0 {
						s = k.PeerCertificates[0]
					}
					if s == nil || sidik == "" || Sidik(s.Raw) != sidik {
						return ErrSidik
					}
					return nil
				},
			},
		},
	}
}
