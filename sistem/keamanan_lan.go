package sistem

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

// AksesBerbagi adalah izin satu akun pada folder berbagi.
type AksesBerbagi struct {
	Akun  string `json:"akun"`
	SID   string `json:"sid"`
	Hak   string `json:"hak"` // Full | Change | Read
	Tolak bool   `json:"tolak"`
}

// Berbagi adalah folder komputer ini yang bisa dibuka lewat jaringan.
type Berbagi struct {
	Nama  string         `json:"nama"`
	Jalur string         `json:"jalur"`
	Akses []AksesBerbagi `json:"akses"`
}

// Umum: hak terluas untuk siapa saja (Everyone, Anonymous, Guests, atau akun Guest). Kosong bila tidak ada.
func (b Berbagi) Umum() string {
	hak := ""
	for _, a := range b.Akses {
		siapaSaja := a.SID == "S-1-1-0" || a.SID == "S-1-5-7" || a.SID == "S-1-5-32-546" || strings.HasPrefix(a.SID, "S-1-5-21-") && strings.HasSuffix(a.SID, "-501")
		if !siapaSaja || a.Tolak {
			continue
		}
		if a.Hak == "Full" || a.Hak == "Change" {
			return "ubah"
		}
		hak = "baca"
	}
	return hak
}

// ProfilJaringan adalah jenis jaringan menurut Windows.
type ProfilJaringan struct {
	Nama  string `json:"nama"`
	Jenis string `json:"jenis"` // Public | Private | DomainAuthenticated
}

type dataLAN struct {
	Berbagi []Berbagi        `json:"berbagi"`
	Profil  []ProfilJaringan `json:"profil"`
}

const skripLAN = `[Console]::OutputEncoding=New-Object Text.UTF8Encoding $false;$ErrorActionPreference='Stop';` +
	`$b=@(Get-SmbShare|Where-Object{-not $_.Special}|ForEach-Object{$s=$_;` +
	`$a=@(Get-SmbShareAccess -InputObject $s|ForEach-Object{$x=$_;$i='';try{$i=(New-Object Security.Principal.NTAccount $x.AccountName).Translate([Security.Principal.SecurityIdentifier]).Value}catch{};` +
	`[pscustomobject]@{akun="$($x.AccountName)";sid=$i;hak="$($x.AccessRight)";tolak=("$($x.AccessControlType)" -eq 'Deny')}});` +
	`[pscustomobject]@{nama="$($s.Name)";jalur="$($s.Path)";akses=$a}});` +
	`$p=@();try{$p=@(Get-NetConnectionProfile|ForEach-Object{[pscustomobject]@{nama="$($_.Name)";jenis="$($_.NetworkCategory)"}})}catch{};` +
	`[Console]::Out.Write((ConvertTo-Json -Compress -Depth 5 -InputObject ([pscustomobject]@{berbagi=$b;profil=$p})))`

// PeriksaLAN memeriksa folder berbagi dan pengaturan Windows yang memudahkan serangan dari dalam jaringan.
func PeriksaLAN() ([]ButirAman, []Berbagi, error) {
	if !regAda(`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion`) {
		return nil, nil, fmt.Errorf("pemeriksaan LAN hanya tersedia di Windows")
	}
	var d dataLAN
	out, err := keluaran("powershell", "-NoProfile", "-NonInteractive", "-Command", skripLAN)
	if err == nil {
		err = json.Unmarshal([]byte(out), &d)
	}
	return nilaiLAN(regBaca, d, err), d.Berbagi, nil
}

// PortRDP membaca port Remote Desktop, yang bisa diubah dari 3389.
func PortRDP() int {
	d, _ := regBaca(`HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server\WinStations\RDP-Tcp`)
	for _, v := range d {
		if n, err := strconv.ParseInt(v.Data, 0, 32); strings.EqualFold(v.Nama, "PortNumber") && err == nil && n > 0 && n < 65536 {
			return int(n)
		}
	}
	return 3389
}

// HentikanBerbagi mencabut satu folder berbagi. Folder dan isinya tidak dihapus.
func HentikanBerbagi(nama string) error {
	_, d, err := PeriksaLAN()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(d, func(b Berbagi) bool { return b.Nama == nama }) {
		return fmt.Errorf("folder berbagi tidak ditemukan: %s", nama)
	}
	// Nama lewat variabel lingkungan supaya tidak pernah dibaca sebagai perintah.
	c := Perintah("powershell", "-NoProfile", "-NonInteractive", "-Command",
		`$ErrorActionPreference='Stop';Get-SmbShare|Where-Object{-not $_.Special -and $_.Name -eq $env:HJAV_BERBAGI}|Remove-SmbShare -Force`)
	c.Env = append(os.Environ(), "HJAV_BERBAGI="+nama)
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("gagal berhenti berbagi (perlu Administrator?): %s", strings.TrimSpace(teksKeluaran(out)))
	}
	return nil
}

func nilaiLAN(baca func(string) ([]NilaiReg, error), l dataLAN, galat error) []ButirAman {
	angka := func(kunci, nama string) (int64, bool) {
		d, _ := baca(kunci)
		for _, v := range d {
			if strings.EqualFold(v.Nama, nama) {
				n, err := strconv.ParseInt(v.Data, 0, 64)
				return n, err == nil
			}
		}
		return 0, false
	}
	var o []ButirAman
	tambah := func(nama, status, ket, saran string) { o = append(o, ButirAman{nama, status, ket, saran}) }

	if galat != nil {
		tambah("Folder berbagi", AmanTakTahu, "Daftarnya tidak bisa dibaca.", "")
	} else {
		var ubah, bacaSaja []string
		for _, b := range l.Berbagi {
			switch b.Umum() {
			case "ubah":
				ubah = append(ubah, b.Nama)
			case "baca":
				bacaSaja = append(bacaSaja, b.Nama)
			}
		}
		const saran = "Beri izin hanya kepada akun yang perlu, atau berhenti berbagi lewat daftar di bawah. Izin berkas (tab Security) tetap membatasi siapa yang benar-benar bisa masuk."
		switch {
		case len(ubah) > 0:
			tambah("Folder berbagi", AmanPerhatian, "Izin berbagi mengubah isi diberikan kepada siapa saja: "+strings.Join(ubah, ", ")+". Ransomware di komputer lain bisa ikut mengunci isinya.", saran)
		case len(bacaSaja) > 0:
			tambah("Folder berbagi", AmanPerhatian, "Izin berbagi membaca diberikan kepada siapa saja: "+strings.Join(bacaSaja, ", ")+".", saran)
		case len(l.Berbagi) == 0:
			tambah("Folder berbagi", AmanBaik, "Tidak ada folder yang dibagikan.", "")
		default:
			tambah("Folder berbagi", AmanBaik, fmt.Sprintf("%d folder dibagikan, semuanya terbatas pada akun tertentu.", len(l.Berbagi)), "")
		}
		var pribadi []string
		for _, p := range l.Profil {
			if p.Jenis == "Private" {
				pribadi = append(pribadi, p.Nama)
			}
		}
		switch {
		case len(l.Profil) == 0:
			tambah("Jenis jaringan", AmanTakTahu, "Tidak ada jaringan yang terbaca.", "")
		case len(pribadi) > 0:
			tambah("Jenis jaringan", AmanBaik, "Dianggap jaringan pribadi: "+strings.Join(pribadi, ", ")+". Di Wi-Fi umum (kafe, hotel), pilih Public di Settings → Network & internet.", "")
		default:
			tambah("Jenis jaringan", AmanBaik, "Public atau domain; Windows membatasi akses dari perangkat lain.", "")
		}
	}

	const lsa = `HKLM\SYSTEM\CurrentControlSet\Control\Lsa`
	if n, ada := angka(lsa, "LimitBlankPasswordUse"); ada && n == 0 {
		tambah("Akun tanpa kata sandi", AmanBahaya, "Akun tanpa kata sandi boleh masuk lewat jaringan.", "Beri kata sandi pada semua akun, lalu nyalakan lagi kebijakan \"Limit local account use of blank passwords\".")
	} else {
		tambah("Akun tanpa kata sandi", AmanBaik, "Tidak bisa dipakai masuk lewat jaringan.", "")
	}
	if n, _ := angka(lsa, "EveryoneIncludesAnonymous"); n == 1 {
		tambah("Akses anonim", AmanBahaya, "Pengunjung tanpa akun disamakan dengan Everyone.", "Kembalikan kebijakan \"Let Everyone permissions apply to anonymous users\" ke Disabled.")
	} else {
		tambah("Akses anonim", AmanBaik, "Dibatasi.", "")
	}

	tamu, ada := angka(`HKLM\SOFTWARE\Policies\Microsoft\Windows\LanmanWorkstation`, "AllowInsecureGuestAuth")
	if !ada {
		tamu, ada = angka(`HKLM\SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters`, "AllowInsecureGuestAuth")
	}
	switch {
	case !ada:
		tambah("Login tamu ke server berkas", AmanTakTahu, "Mengikuti bawaan edisi Windows ini.", "")
	case tamu != 0:
		tambah("Login tamu ke server berkas", AmanPerhatian, "Komputer ini mau terhubung ke server berkas tanpa kata sandi, sehingga server palsu mudah menyamar.", "Gunakan akun berkata sandi di NAS, lalu matikan \"Enable insecure guest logons\".")
	default:
		tambah("Login tamu ke server berkas", AmanBaik, "Ditolak.", "")
	}
	if n, _ := angka(`HKLM\SYSTEM\CurrentControlSet\Services\LanmanServer\Parameters`, "RequireSecuritySignature"); n == 1 {
		tambah("Tanda tangan SMB", AmanBaik, "Diwajibkan.", "")
	} else {
		tambah("Tanda tangan SMB", AmanPerhatian, "Tidak diwajibkan, sehingga login berbagi berkas bisa dibajak perangkat lain (serangan relay).", "PowerShell admin: Set-SmbServerConfiguration -RequireSecuritySignature $true. Uji dulu dengan NAS, printer, dan komputer lama.")
	}
	if n, ada := angka(`HKLM\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient`, "EnableMulticast"); ada && n == 0 {
		tambah("Pencarian nama LLMNR", AmanBaik, "Dimatikan.", "")
	} else {
		tambah("Pencarian nama LLMNR", AmanPerhatian, "Menyala (bawaan Windows). Perangkat jahat bisa menjawab nama palsu untuk mencuri hash kata sandi.", "Kebijakan DNS Client → Turn off multicast name resolution → Enabled. Pastikan komputer lain tetap bisa dibuka lewat nama atau alamat IP-nya.")
	}
	return o
}
