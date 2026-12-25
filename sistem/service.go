package sistem

import (
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// NamaService adalah Service Windows yang menjalankan perlindungan untuk semua akun di komputer ini.
const NamaService = "HanyaJasaAV"

// LayananWindows adalah nama sebuah Service Windows.
type LayananWindows string

const utama = LayananWindows(NamaService)

// Akun adalah akun khusus milik service itu, yang haknya hanya sedikit di atas akun biasa.
func (l LayananWindows) Akun() string { return `NT SERVICE\` + string(l) }

// SID akun itu dihitung Windows dari nama servicenya, jadi sudah diketahui sebelum servicenya dibuat.
func (l LayananWindows) SID() string {
	h := sha1.New()
	for _, c := range utf16.Encode([]rune(strings.ToUpper(string(l)))) {
		h.Write([]byte{byte(c), byte(c >> 8)})
	}
	s, b := "S-1-5-80", h.Sum(nil)
	for ; len(b) > 0; b = b[4:] {
		s += "-" + strconv.FormatUint(uint64(binary.LittleEndian.Uint32(b)), 10)
	}
	return s
}

// KeadaanSvc sama dengan nilai dwCurrentState milik Windows.
type KeadaanSvc uint32

const (
	SvcTidakAda KeadaanSvc = 0
	SvcBerhenti KeadaanSvc = 1
	SvcBerjalan KeadaanSvc = 4
)

var ErrBukanService = errors.New("perintah ini hanya dijalankan oleh Windows")

// Kabarkan menampung pemberitahuan saat berjalan sebagai service, yang tidak punya layar. nil = tampilkan sendiri.
var Kabarkan func(judul, pesan string, penting, kotak bool)

// SemuaPengguna dinyalakan saat berjalan sebagai service: folder dan registri setiap akun ikut diperiksa,
// bukan hanya milik akun yang menjalankan proses ini.
var SemuaPengguna bool

// Profil adalah satu akun yang pernah masuk ke komputer ini.
type Profil struct{ SID, Folder string }

var reSIDPengguna = regexp.MustCompile(`^S-1-(5-21|12-1)(-\d+)+$`) // akun lokal/domain dan akun Microsoft Entra

// susunProfil membaca nilai ProfileImagePath dari ProfileList. Akun bawaan Windows (SYSTEM dan lainnya) dilewati.
func susunProfil(nilai []NilaiReg) []Profil {
	var o []Profil
	for _, v := range nilai {
		sid := v.Kunci[strings.LastIndexByte(v.Kunci, '\\')+1:]
		if strings.EqualFold(v.Nama, "ProfileImagePath") && reSIDPengguna.MatchString(sid) && v.Data != "" {
			o = append(o, Profil{sid, filepath.Clean(LuaskanEnv(v.Data))})
		}
	}
	return o
}

var ingatanProfil struct {
	sync.Mutex
	kapan time.Time
	d     []Profil
}

// DaftarProfil mengembalikan semua akun; diingat semenit karena ditanyakan untuk setiap berkas baru.
func DaftarProfil() []Profil {
	ingatanProfil.Lock()
	defer ingatanProfil.Unlock()
	if ingatanProfil.kapan.IsZero() || time.Since(ingatanProfil.kapan) > time.Minute {
		var n []NilaiReg
		regTelusuri(`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList`, func(v NilaiReg) { n = append(n, v) })
		ingatanProfil.d, ingatanProfil.kapan = susunProfil(n), time.Now()
	}
	return ingatanProfil.d
}

// rumah mengembalikan folder profil yang harus dilindungi.
func rumah() []string {
	if !SemuaPengguna {
		h, _ := os.UserHomeDir()
		return []string{h}
	}
	var o []string
	for _, p := range DaftarProfil() {
		o = append(o, p.Folder)
	}
	return o
}

// kunciPengguna meluaskan kunci HKCU menjadi milik setiap akun yang sedang masuk. Registri akun yang belum masuk
// tidak dimuat Windows, jadi tidak terlihat.
func kunciPengguna(k string) []string {
	sisa, ok := strings.CutPrefix(k, `HKCU\`)
	if !SemuaPengguna || !ok {
		return []string{k}
	}
	var o []string
	for _, s := range sidMasuk() {
		o = append(o, `HKU\`+s+`\`+sisa)
	}
	return o
}

func kunciSemua(d []string) []string {
	var o []string
	for _, k := range d {
		o = append(o, kunciPengguna(k)...)
	}
	return o
}

// akarPengguna menentukan registri akun pemilik sebuah kunci atau folder Startup.
func akarPengguna(sumber string) string {
	if !SemuaPengguna {
		return "HKCU"
	}
	if b := strings.SplitN(sumber, `\`, 3); strings.EqualFold(b[0], "HKU") && len(b) == 3 {
		return b[0] + `\` + b[1]
	}
	for _, p := range DaftarProfil() {
		if strings.HasPrefix(strings.ToLower(sumber), strings.ToLower(p.Folder)+`\`) {
			return `HKU\` + p.SID
		}
	}
	return "HKCU"
}

// folderStartup adalah folder Startup setiap akun ditambah milik bersama.
func folderStartup() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	const s = `Microsoft\Windows\Start Menu\Programs\Startup`
	var f []string
	if SemuaPengguna {
		for _, h := range rumah() {
			f = append(f, filepath.Join(h, `AppData\Roaming`, s))
		}
	} else if a := os.Getenv("APPDATA"); a != "" {
		f = append(f, filepath.Join(a, s))
	}
	if a := os.Getenv("ProgramData"); a != "" {
		f = append(f, filepath.Join(a, `Microsoft\Windows\Start Menu\Programs\StartUp`))
	}
	return f
}
