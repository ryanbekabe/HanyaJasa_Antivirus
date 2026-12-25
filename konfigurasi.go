package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"hanyajasa/antivirus/sistem"
)

// Sumber adalah umpan pembaruan: tanda virus, domain berbahaya, atau IP berbahaya.
type Sumber struct {
	Nama        string `json:"nama"`
	Jenis       string `json:"jenis"` // tanda | domain | ip
	URL         string `json:"url"`
	HeaderNama  string `json:"header_nama,omitempty"` // mis. Auth-Key untuk abuse.ch
	HeaderNilai string `json:"header_nilai,omitempty"`
	Aktif       bool   `json:"aktif"`
}

// AturanFW mencatat aturan firewall yang dibuat aplikasi ini.
type AturanFW struct {
	Nama   string `json:"nama"`
	Jenis  string `json:"jenis"` // program | ip | lan-port | lan-ip | lan-perangkap
	Target string `json:"target"`
	Waktu  string `json:"waktu"`
}

// Konfigurasi disimpan di <folder data>/konfigurasi.json.
type Konfigurasi struct {
	Port                  int        `json:"port"`
	PantauAktif           bool       `json:"pantau_aktif"`
	FolderPantau          []string   `json:"folder_pantau"`
	KarantinaOtomatis     bool       `json:"karantina_otomatis"`
	KarantinaMencurigakan bool       `json:"karantina_mencurigakan"`
	MaksUkuranMB          int        `json:"maks_ukuran_mb"`
	Pengecualian          []string   `json:"pengecualian"`
	HashDiizinkan         []string   `json:"hash_diizinkan"`
	DomainDiizinkan       []string   `json:"domain_diizinkan"`
	WebAktif              bool       `json:"web_aktif"`
	IPAktif               bool       `json:"ip_aktif"`
	PerbaruiOtomatisJam   int        `json:"perbarui_otomatis_jam"`
	Sumber                []Sumber   `json:"sumber"`
	AturanFirewall        []AturanFW `json:"aturan_firewall"`
	PembaruanTerakhir     string     `json:"pembaruan_terakhir"`
	PerbaruiAplikasi      bool       `json:"perbarui_aplikasi"`         // pasang versi baru aplikasi otomatis
	PindaiUSB             bool       `json:"pindai_usb"`                // pindai flashdisk saat dicolok
	CatatProgram          bool       `json:"catat_program"`             // catat hash program yang berjalan, hanya di komputer ini
	Perilaku              bool       `json:"perilaku"`                  // peringatkan rangkaian perintah khas serangan
	PerilakuBekukan       bool       `json:"perilaku_bekukan"`          // bekukan dulu yang kuat, lalu tanyakan
	PerilakuDiizinkan     []string   `json:"perilaku_diizinkan"`        // kunci perilaku yang diizinkan pengguna
	MatikanVirus          bool       `json:"matikan_virus"`             // hentikan virus yang sedang berjalan; Mencurigakan dibekukan lalu ditanyakan
	PantauSaja            bool       `json:"pantau_saja"`               // ancaman hanya dilaporkan, lihat Konfigurasi.tindakan
	LengkapTunda          []string   `json:"lengkap_tunda,omitempty"`   // diminta saat memasang tetapi belum menyala, lihat lengkap.go
	Statistik             string     `json:"statistik"`                 // persetujuan mengirim statistik: "" belum dijawab | ya | tidak
	StatistikID           string     `json:"statistik_id,omitempty"`    // pengenal acak; masih ada walau "tidak" = data di server belum terhapus
	StatistikTunda        string     `json:"statistik_tunda,omitempty"` // dimatikan tanpa menghapus data di server: "" | perlu (server belum diberi tahu) | sudah
	Ransomware            bool       `json:"ransomware"`                // perisai ransomware: pantau berkas umpan
	Umpan                 []string   `json:"umpan,omitempty"`           // berkas umpan yang dipasang
	UmpanSejak            string     `json:"umpan_sejak,omitempty"`
	AuditSemula           *uint32    `json:"audit_semula,omitempty"`     // kebijakan audit Windows sebelum pelacak dinyalakan
	RansomDiizinkan       []string   `json:"ransom_diizinkan,omitempty"` // SHA-256 program yang boleh mengubah umpan
	Darurat               string     `json:"darurat"`                    // laporan darurat otomatis: "" belum dijawab | ya | tidak
	Kontak                string     `json:"kontak"`                     // hanya dikirim bersama laporan darurat
	Jadwal                Jadwal     `json:"jadwal"`                     // pindai cepat terjadwal
	StatistikOS           bool       `json:"statistik_os"`               // persetujuan itu sudah mencakup versi Windows (sejak v0.5.1)
	StatistikIP           bool       `json:"statistik_ip"`               // ... dan penyimpanan alamat IP di server (sejak v0.6.1)
	Buronan               string     `json:"buronan"`                    // sampel yang diminta HanyaJasa: "" tanya tiap berkas | ya | tidak
	BuronanDijawab        []string   `json:"buronan_dijawab,omitempty"`  // SHA-256 yang sudah dikirim atau ditolak
	LANJaga               bool       `json:"lan_jaga"`                   // penjaga LAN: router palsu, percobaan masuk, penyebaran
	LANBaru               bool       `json:"lan_baru"`                   // kabari perangkat baru di jaringan
	LANPerangkap          bool       `json:"lan_perangkap"`              // port umpan (honeypot)
	LANPort               []int      `json:"lan_port"`                   // port yang dijadikan umpan
	LANLogin              bool       `json:"lan_login"`                  // awasi login gagal di log Windows
	LoginSemula           *uint32    `json:"login_semula,omitempty"`     // kebijakan audit login sebelum diawasi
	LANTutup              []string   `json:"lan_tutup,omitempty"`        // layanan yang ditutup Perisai LAN
	LANIzinIP             []string   `json:"lan_izin_ip,omitempty"`      // alamat yang tetap boleh memakai layanan itu
	LANDiizinkan          []string   `json:"lan_diizinkan,omitempty"`    // perangkat & program yang tidak diperingatkan
	VersiGagal            string     `json:"versi_gagal,omitempty"`
}

// URLTanda adalah lokasi basis tanda HanyaJasa (salinan tanda/tanda.txt di server www.hanyajasa.com).
const URLTanda = "https://www.hanyajasa.com/unduh/antivirus/tanda.txt"

// urlTandaLama dipakai v0.1.0; tidak bisa diakses karena repo GitHub privat.
const urlTandaLama = "https://raw.githubusercontent.com/ryanbekabe/HanyaJasa_Antivirus/main/tanda/tanda.txt"

// migrasi memperbarui konfigurasi lama yang tersimpan di komputer pengguna.
func migrasi(k *Konfigurasi) {
	for i := range k.Sumber {
		if k.Sumber[i].URL == urlTandaLama {
			k.Sumber[i].URL = URLTanda
		}
	}
}

func konfigurasiBawaan() Konfigurasi {
	return Konfigurasi{
		Port:                47110,
		PantauAktif:         true,
		FolderPantau:        sistem.FolderPenting(),
		KarantinaOtomatis:   true,
		MaksUkuranMB:        200,
		PerbaruiOtomatisJam: 24,
		PerbaruiAplikasi:    true,
		PindaiUSB:           true,
		CatatProgram:        true,
		MatikanVirus:        true,
		Perilaku:            true,
		LANPort:             []int{23, 111, 1433, 5900},
		Jadwal:              Jadwal{Jam: 12, Hari: 5},
		Sumber: []Sumber{
			{Nama: "tanda-hanyajasa", Jenis: "tanda", Aktif: true,
				URL: URLTanda},
			{Nama: "malwarebazaar", Jenis: "tanda", Aktif: false, HeaderNama: "Auth-Key",
				URL: ""}, // isi URL ekspor SHA-256 & Auth-Key gratis dari https://auth.abuse.ch/
			{Nama: "urlhaus-malware", Jenis: "domain", Aktif: true,
				URL: "https://malware-filter.gitlab.io/malware-filter/urlhaus-filter-hosts.txt"},
			{Nama: "phishing", Jenis: "domain", Aktif: true,
				URL: "https://malware-filter.gitlab.io/malware-filter/phishing-filter-hosts.txt"},
			{Nama: "feodo-botnet-c2", Jenis: "ip", Aktif: true,
				URL: "https://feodotracker.abuse.ch/downloads/ipblocklist.txt"},
			{Nama: "spamhaus-drop", Jenis: "ip", Aktif: true,
				URL: "https://www.spamhaus.org/drop/drop.txt"},
		},
	}
}

// Penyimpan menjaga konfigurasi agar aman dipakai bersamaan.
type Penyimpan struct {
	mu    sync.Mutex
	jalur string
	k     Konfigurasi
}

func bukaKonfigurasi(dir string) (*Penyimpan, error) {
	p := &Penyimpan{jalur: filepath.Join(dir, "konfigurasi.json"), k: konfigurasiBawaan()}
	b, err := os.ReadFile(p.jalur)
	if err == nil {
		if err := json.Unmarshal(b, &p.k); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if p.k.Port == 0 {
		p.k.Port = 47110
	}
	if p.k.MaksUkuranMB <= 0 {
		p.k.MaksUkuranMB = 200
	}
	migrasi(&p.k)
	return p, p.simpanKunci()
}

func (p *Penyimpan) simpanKunci() error {
	b, _ := json.MarshalIndent(p.k, "", "  ")
	tmp := p.jalur + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p.jalur)
}

// Ambil mengembalikan salinan konfigurasi.
func (p *Penyimpan) Ambil() Konfigurasi {
	p.mu.Lock()
	defer p.mu.Unlock()
	k := p.k
	k.FolderPantau = append([]string(nil), p.k.FolderPantau...)
	k.Pengecualian = append([]string(nil), p.k.Pengecualian...)
	k.PerilakuDiizinkan = append([]string(nil), p.k.PerilakuDiizinkan...)
	k.HashDiizinkan = append([]string(nil), p.k.HashDiizinkan...)
	k.DomainDiizinkan = append([]string(nil), p.k.DomainDiizinkan...)
	k.BuronanDijawab = append([]string(nil), p.k.BuronanDijawab...)
	k.Sumber = append([]Sumber(nil), p.k.Sumber...)
	k.AturanFirewall = append([]AturanFW(nil), p.k.AturanFirewall...)
	k.Umpan = append([]string(nil), p.k.Umpan...)
	k.LengkapTunda = append([]string(nil), p.k.LengkapTunda...)
	k.RansomDiizinkan = append([]string(nil), p.k.RansomDiizinkan...)
	k.LANPort = append([]int{}, p.k.LANPort...)
	k.LANTutup = append([]string{}, p.k.LANTutup...)
	k.LANIzinIP = append([]string{}, p.k.LANIzinIP...)
	k.LANDiizinkan = append([]string{}, p.k.LANDiizinkan...)
	return k
}

// Ubah menjalankan fungsi pengubah lalu menyimpan ke disk.
func (p *Penyimpan) Ubah(f func(k *Konfigurasi)) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	f(&p.k)
	return p.simpanKunci()
}

// folderData: %APPDATA%\HanyaJasaAV di Windows (bisa diganti dengan HJAV_DATA), atau folder terkunci milik service.
func folderData() (string, error) {
	if modeService {
		return sistem.FolderService(), nil
	}
	return folderPengguna()
}

func folderPengguna() (string, error) {
	d := os.Getenv("HJAV_DATA")
	if d == "" {
		c, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		d = filepath.Join(c, "HanyaJasaAV")
	}
	return d, os.MkdirAll(d, 0o700)
}
