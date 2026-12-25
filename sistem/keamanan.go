package sistem

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Status butir pemeriksaan keamanan.
const (
	AmanBaik      = "baik"
	AmanPerhatian = "perhatian"
	AmanBahaya    = "bahaya"
	AmanTakTahu   = "tidak diketahui"
)

// ButirAman adalah satu hasil pemeriksaan pengaturan Windows. Pemeriksaan hanya membaca, tidak mengubah.
type ButirAman struct {
	Nama   string `json:"nama"`
	Status string `json:"status"`
	Ket    string `json:"ket"`
	Saran  string `json:"saran,omitempty"`
}

// ProdukAV adalah antivirus yang terdaftar di Windows Security Center.
type ProdukAV struct {
	Nama  string `json:"displayName"`
	State uint32 `json:"productState"`
}

func (p ProdukAV) aktif() bool   { return p.State>>12&0xf == 1 }
func (p ProdukAV) terbaru() bool { return p.State>>4&0xf == 0 }

const skripAV = `[Console]::OutputEncoding=New-Object Text.UTF8Encoding $false;$ErrorActionPreference='Stop';` +
	`$a=@(Get-CimInstance -Namespace root/SecurityCenter2 -ClassName AntiVirusProduct|Select-Object displayName,productState);` +
	`[Console]::Out.Write((ConvertTo-Json -Compress -InputObject $a))`

func daftarAV() ([]ProdukAV, error) {
	out, err := keluaran("powershell", "-NoProfile", "-NonInteractive", "-Command", skripAV)
	if err != nil {
		return nil, err
	}
	var d []ProdukAV
	return d, json.Unmarshal([]byte(out), &d)
}

// PeriksaKeamanan memeriksa pengaturan keamanan Windows di komputer ini.
func PeriksaKeamanan() ([]ButirAman, error) {
	if !regAda(`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion`) {
		return nil, errors.New("pemeriksaan keamanan hanya tersedia di Windows")
	}
	av, err := daftarAV()
	return nilaiKeamanan(regBaca, av, err), nil
}

func nilaiKeamanan(baca func(string) ([]NilaiReg, error), av []ProdukAV, errAV error) []ButirAman {
	teks := func(kunci, nama string) (string, bool) {
		d, _ := baca(kunci)
		for _, v := range d {
			if strings.EqualFold(v.Nama, nama) {
				return v.Data, true
			}
		}
		return "", false
	}
	angka := func(kunci, nama string) (int64, bool) {
		t, ada := teks(kunci, nama)
		n, err := strconv.ParseInt(t, 0, 64)
		return n, ada && err == nil
	}
	var o []ButirAman
	tambah := func(nama, status, ket, saran string) { o = append(o, ButirAman{nama, status, ket, saran}) }

	const nt = `HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	jenis, _ := teks(nt, "InstallationType")
	server := strings.Contains(jenis, "Server") // Server tidak mengisi daftar Security Center

	// Antivirus utama
	var nyala, usang, padam []string
	for _, p := range av {
		if !p.aktif() {
			padam = append(padam, p.Nama)
		} else {
			nyala = append(nyala, p.Nama)
			if !p.terbaru() {
				usang = append(usang, p.Nama)
			}
		}
	}
	switch {
	case errAV != nil || server && len(av) == 0:
		tambah("Antivirus utama", AmanTakTahu, "Windows Security Center tidak bisa dibaca (wajar di Windows Server).", "")
	case len(nyala) == 0:
		ket := "Tidak ada antivirus aktif yang terdaftar di Windows."
		if len(padam) > 0 {
			ket = strings.Join(padam, ", ") + " terpasang, tetapi perlindungannya tidak aktif."
		}
		tambah("Antivirus utama", AmanBahaya, ket, "Buka Windows Security → Virus & threat protection, lalu nyalakan Real-time protection.")
	case len(usang) == len(nyala):
		tambah("Antivirus utama", AmanPerhatian, strings.Join(usang, ", ")+" aktif, tetapi basis virusnya usang.", "Jalankan pembaruan di antivirus tersebut atau lewat Windows Update.")
	default:
		tambah("Antivirus utama", AmanBaik, strings.Join(nyala, ", ")+" aktif.", "")
	}

	// Firewall
	const fw, fwP = `HKLM\SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\`, `HKLM\SOFTWARE\Policies\Microsoft\WindowsFirewall\`
	var mati []string
	tahu := 0
	for _, p := range [][2]string{{"DomainProfile", "domain"}, {"StandardProfile", "privat"}, {"PublicProfile", "publik"}} {
		n, ada := angka(fwP+p[0], "EnableFirewall") // kebijakan organisasi didahulukan
		if !ada {
			n, ada = angka(fw+p[0], "EnableFirewall")
		}
		if ada {
			tahu++
			if n == 0 {
				mati = append(mati, p[1])
			}
		}
	}
	switch {
	case len(mati) > 0:
		tambah("Windows Firewall", AmanBahaya, "Mati untuk jaringan: "+strings.Join(mati, ", ")+".", "Buka Windows Security → Firewall & network protection, lalu nyalakan. Abaikan bila firewall lain memang menggantikannya. Fitur Blokir IP dan Firewall per program juga membutuhkannya.")
	case tahu < 3:
		tambah("Windows Firewall", AmanTakTahu, "Pengaturannya tidak bisa dibaca.", "")
	default:
		tambah("Windows Firewall", AmanBaik, "Aktif untuk semua jenis jaringan.", "")
	}

	// Versi Windows
	b, _ := teks(nt, "CurrentBuildNumber")
	build, _ := strconv.Atoi(b)
	switch {
	case build == 0:
		tambah("Versi Windows", AmanTakTahu, "Versi Windows tidak bisa dibaca.", "")
	case server:
		tambah("Versi Windows", AmanTakTahu, fmt.Sprintf("Windows Server build %d; masa dukungannya tidak diperiksa.", build), "")
	case build < 10240:
		tambah("Versi Windows", AmanBahaya, "Versi Windows ini sudah tidak menerima perbaikan keamanan.", "Pindah ke Windows 11, atau jangan hubungkan komputer ini ke internet.")
	case build < 22000:
		tambah("Versi Windows", AmanPerhatian, "Dukungan umum Windows 10 berakhir 14 Oktober 2025; hanya edisi LTSC dan peserta ESU yang masih mendapat perbaikan.", "Pindah ke Windows 11 bila perangkatnya mendukung, atau daftarkan ESU di Windows Update.")
	default:
		tambah("Versi Windows", AmanBaik, fmt.Sprintf("Windows 11 build %d. Pastikan pembaruan terbarunya terpasang.", build), "")
	}

	// Windows Update
	au, _ := angka(`HKLM\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU`, "NoAutoUpdate")
	mulai, ada := angka(`HKLM\SYSTEM\CurrentControlSet\Services\wuauserv`, "Start")
	switch {
	case mulai == 4 || au == 1:
		tambah("Windows Update", AmanBahaya, "Pembaruan otomatis Windows dimatikan.", "Nyalakan lagi service Windows Update (services.msc) atau cabut kebijakan yang mematikannya.")
	case !ada:
		tambah("Windows Update", AmanTakTahu, "Pengaturannya tidak bisa dibaca.", "")
	default:
		tambah("Windows Update", AmanBaik, "Pembaruan otomatis tidak dimatikan.", "")
	}

	// UAC
	switch n, ada := angka(`HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, "EnableLUA"); {
	case !ada:
		tambah("Izin Administrator (UAC)", AmanTakTahu, "Pengaturannya tidak bisa dibaca.", "")
	case n == 0:
		tambah("Izin Administrator (UAC)", AmanBahaya, "UAC mati: program apa pun bisa berhak admin tanpa bertanya.", "Cari \"User Account Control\" di menu Start, naikkan penggesernya, lalu mulai ulang.")
	default:
		tambah("Izin Administrator (UAC)", AmanBaik, "Aktif.", "")
	}

	// SmartScreen
	s, _ := teks(`HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer`, "SmartScreenEnabled")
	pol, adaPol := angka(`HKLM\SOFTWARE\Policies\Microsoft\Windows\System`, "EnableSmartScreen")
	if adaPol && pol == 0 || !adaPol && strings.EqualFold(s, "Off") {
		tambah("SmartScreen", AmanPerhatian, "Pemeriksaan reputasi program unduhan mati.", "Windows Security → App & browser control → Reputation-based protection.")
	} else {
		tambah("SmartScreen", AmanBaik, "Tidak dimatikan.", "")
	}

	// Remote Desktop
	const ts = `HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server`
	tolak, ada := angka(ts, "fDenyTSConnections")
	nla, adaNLA := angka(ts+`\WinStations\RDP-Tcp`, "UserAuthentication")
	switch {
	case !ada:
		tambah("Remote Desktop", AmanTakTahu, "Pengaturannya tidak bisa dibaca.", "")
	case tolak != 0:
		tambah("Remote Desktop", AmanBaik, "Mati.", "")
	case adaNLA && nla == 0:
		tambah("Remote Desktop", AmanBahaya, "Menyala tanpa Network Level Authentication.", "Settings → System → Remote Desktop: wajibkan NLA, atau matikan bila tidak dipakai.")
	default:
		tambah("Remote Desktop", AmanPerhatian, "Menyala. Remote Desktop yang terbuka ke internet adalah jalan masuk utama ransomware.", "Matikan bila tidak dipakai. Bila dipakai, akses lewat VPN dan gunakan kata sandi kuat.")
	}

	// SMB1
	smb, _ := angka(`HKLM\SYSTEM\CurrentControlSet\Services\LanmanServer\Parameters`, "SMB1")
	klien, adaKlien := angka(`HKLM\SYSTEM\CurrentControlSet\Services\mrxsmb10`, "Start")
	if smb == 1 || adaKlien && klien != 4 {
		tambah("Berbagi berkas SMB1", AmanPerhatian, "Protokol lama SMB1 (jalan masuk WannaCry) masih terpasang.", "Turn Windows features on or off → hapus centang SMB 1.0. Periksa dulu apakah NAS atau printer lama masih membutuhkannya.")
	} else {
		tambah("Berbagi berkas SMB1", AmanBaik, "Tidak terpasang.", "")
	}

	// Login otomatis: isi kata sandinya tidak pernah ditampilkan.
	const wl = `HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`
	oto, _ := teks(wl, "AutoAdminLogon")
	sandi, _ := teks(wl, "DefaultPassword")
	switch {
	case sandi != "":
		tambah("Login otomatis", AmanBahaya, "Kata sandi Windows tersimpan sebagai teks biasa di Registry.", "Matikan login otomatis, hapus nilai DefaultPassword di kunci Winlogon, lalu ganti kata sandinya.")
	case oto == "1":
		tambah("Login otomatis", AmanPerhatian, "Windows masuk tanpa meminta kata sandi.", "Matikan login otomatis bila komputer bisa dijangkau orang lain.")
	default:
		tambah("Login otomatis", AmanBaik, "Mati.", "")
	}

	// Proxy
	const ie = `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	px, _ := angka(ie, "ProxyEnable")
	alamat, _ := teks(ie, "ProxyServer")
	pac, _ := teks(ie, "AutoConfigURL")
	if px == 1 && alamat != "" || pac != "" {
		if px != 1 || alamat == "" {
			alamat = pac
		}
		tambah("Proxy internet", AmanPerhatian, "Lalu lintas peramban dialihkan lewat "+alamat+".", "Wajar bila diatur kantor atau aplikasi VPN. Bila tidak Anda kenal, matikan di Settings → Network & internet → Proxy; adware sering memasangnya.")
	} else {
		tambah("Proxy internet", AmanBaik, "Tidak ada pengalihan.", "")
	}

	// Ekstensi berkas
	if n, ada := angka(`HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`, "HideFileExt"); !ada || n != 0 {
		tambah("Ekstensi nama berkas", AmanPerhatian, "Disembunyikan, sehingga Faktur.pdf.exe tampak sebagai Faktur.pdf.", "File Explorer → View → Show → centang File name extensions.")
	} else {
		tambah("Ekstensi nama berkas", AmanBaik, "Ditampilkan.", "")
	}
	return o
}
