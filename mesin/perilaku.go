package mesin

import (
	"encoding/base64"
	"regexp"
	"strings"
	"unicode/utf16"
)

// Langkah adalah satu proses dalam rantai: dirinya, lalu induk, kakek, dan seterusnya.
type Langkah struct {
	PID      int
	Nama     string // nama berkas
	Jalur    string // kosong bila prosesnya sudah berakhir sebelum terbaca
	Perintah string
	Windows  bool // berada di folder Windows
}

// Perilaku adalah kesimpulan dari apa yang dijalankan, bukan dari isi berkasnya.
type Perilaku struct {
	Kode   string
	Ket    string
	Kuat   bool // hampir tidak pernah dilakukan program biasa; boleh dibekukan bila pengguna mengizinkan
	Pelaku int  // letak di rantai: proses yang patut ditindak
}

func himpun(s string) map[string]bool {
	m := map[string]bool{}
	for _, x := range strings.Fields(s) {
		m[x] = true
	}
	return m
}

var (
	progOffice   = himpun("winword.exe excel.exe powerpnt.exe outlook.exe msaccess.exe mspub.exe onenote.exe visio.exe acrord32.exe acrobat.exe")
	progSkrip    = himpun("powershell.exe pwsh.exe cmd.exe wscript.exe cscript.exe mshta.exe regsvr32.exe certutil.exe bitsadmin.exe msbuild.exe installutil.exe")
	progPS       = himpun("powershell.exe pwsh.exe")
	progCangkang = himpun("powershell.exe pwsh.exe cmd.exe")
	progWSH      = himpun("wscript.exe cscript.exe mshta.exe")
	progInti     = himpun("svchost.exe lsass.exe csrss.exe services.exe winlogon.exe wininit.exe smss.exe spoolsv.exe taskhostw.exe dwm.exe")

	reSpasi      = regexp.MustCompile(`\s+`)
	reEnkode     = regexp.MustCompile(`\s[-/–]e(?:c|n|nc|nco[a-z]*)?\s+([a-z0-9+/=]{16,})`)
	reSembunyi   = regexp.MustCompile(`\s[-/–]w(?:i[a-z]*)?\s+(?:h[a-z]*|1)\b`)
	reUnduh      = regexp.MustCompile(`downloadstring|downloadfile|downloaddata|net\.webclient|invoke-webrequest|invoke-restmethod|start-bitstransfer|\b(?:iwr|irm|curl|wget)\b`)
	reJalankan   = regexp.MustCompile(`\biex\b|invoke-expression|start-process|\bsaps\b|reflection\.assembly|scriptblock\]::create`)
	reHapusWMI   = regexp.MustCompile(`shadowcopy\b.*\bdelete\b`)
	reHapusPS    = regexp.MustCompile(`win32_shadowcopy\b.*(?:delete|remove-)`)
	rePemulihan  = regexp.MustCompile(`recoveryenabled\s+(?:no|off|0)\b|bootstatuspolicy\s+ignoreallfailures`)
	reMatiDef    = regexp.MustCompile(`set-mppreference\b.*-disable(?:realtimemonitoring|behaviormonitoring|ioavprotection|scriptscanning)[\s:]+(?:\$true|1)`)
	reLayananDef = regexp.MustCompile(`\b(?:stop|delete|config)\s+(?:windefend|wdnissvc|sense|mpssvc)\b`)
	reLog        = regexp.MustCompile(`\b(?:cl|clear-log)\s+(?:security|system)\b`)
)

// rapikan menyeragamkan baris perintah: huruf kecil, tanpa tanda kutip dan karakter penyela yang diabaikan cmd/PowerShell.
func rapikan(s string) string {
	return strings.TrimSpace(reSpasi.ReplaceAllString(strings.NewReplacer(`"`, "", "'", "", "^", "", "`", "").Replace(strings.ToLower(s)), " "))
}

// isiEnkode membuka -EncodedCommand (Base64 dari UTF-16LE).
func isiEnkode(asli string) string {
	r := strings.NewReplacer(`"`, "", "'", "", "^", "").Replace(asli)
	m := reEnkode.FindStringSubmatchIndex(strings.ToLower(r))
	if m == nil || m[3] > len(r) {
		return ""
	}
	b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(r[m[2]:m[3]], "="))
	if err != nil {
		return ""
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return rapikan(string(utf16.Decode(u)))
}

// NilaiPerilaku memeriksa proses yang baru lahir; nil bila biasa saja.
func NilaiPerilaku(r []Langkah) *Perilaku {
	if len(r) == 0 {
		return nil
	}
	p := r[0]
	nama, cmd := strings.ToLower(p.Nama), rapikan(p.Perintah)
	ada := func(s ...string) bool {
		for _, x := range s {
			if !strings.Contains(cmd, x) {
				return false
			}
		}
		return true
	}
	// lewat cangkang: "cmd /c vssadmin ..." sudah terlihat sebelum vssadmin sendiri lahir
	alat := func(n string) bool { return nama == n+".exe" || progCangkang[nama] && strings.Contains(cmd, n) }
	pelaku := func() int { // program bukan milik Windows yang memerintahkannya
		for i, x := range r {
			if x.Jalur != "" && !x.Windows {
				return i
			}
		}
		return 0
	}

	if progInti[nama] && p.Jalur != "" && !p.Windows {
		return &Perilaku{"Perilaku.MeniruWindows", "program di luar folder Windows memakai nama proses inti Windows", true, 0}
	}

	enkode := ""
	if progPS[nama] {
		enkode = isiEnkode(p.Perintah)
		if enkode != "" {
			cmd += " " + enkode
		}
	}
	switch {
	case alat("vssadmin") && ada("delete", "shadows") && !ada("/oldest"),
		alat("wmic") && reHapusWMI.MatchString(cmd),
		alat("wbadmin") && ada("delete") && (ada("catalog") || ada("systemstatebackup") || ada("delete backup")) && !ada("keepversions"),
		progPS[nama] && reHapusPS.MatchString(cmd):
		return &Perilaku{"Perilaku.HapusCadangan", "menghapus cadangan Windows (shadow copy), langkah khas ransomware sebelum mengunci berkas", true, pelaku()}
	case alat("bcdedit") && rePemulihan.MatchString(cmd):
		return &Perilaku{"Perilaku.MatikanPemulihan", "mematikan pemulihan otomatis Windows, langkah khas ransomware", true, pelaku()}
	case progPS[nama] && reMatiDef.MatchString(cmd),
		(alat("sc") || alat("net") || alat("net1")) && reLayananDef.MatchString(cmd):
		return &Perilaku{"Perilaku.MatikanPelindung", "mematikan Microsoft Defender atau firewall", true, pelaku()}
	}

	if len(r) > 1 {
		induk := strings.ToLower(r[1].Nama)
		if induk == "eqnedt32.exe" {
			return &Perilaku{"Perilaku.CelahOffice", "Equation Editor menjalankan program lain, ciri dokumen yang memanfaatkan celah keamanan lama", true, 0}
		}
		if progOffice[induk] && progSkrip[nama] {
			return &Perilaku{"Perilaku.DokumenMenjalankanSkrip", r[1].Nama + " menjalankan " + p.Nama + ", ciri dokumen dengan makro berbahaya", true, 0}
		}
	}
	unduhJalan := reUnduh.MatchString(cmd) && reJalankan.MatchString(cmd)
	tersamar := enkode != "" || reSembunyi.MatchString(" "+cmd)
	switch {
	case progPS[nama] && unduhJalan:
		return &Perilaku{"Perilaku.UnduhJalankan", "PowerShell mengunduh lalu langsung menjalankan isi dari internet", tersamar, 0}
	case progPS[nama] && tersamar && len(r) > 1 && progWSH[strings.ToLower(r[1].Nama)]:
		return &Perilaku{"Perilaku.SkripBerantai", r[1].Nama + " menjalankan PowerShell secara tersembunyi", true, 0}
	case nama == "mshta.exe" && (ada("http:") || ada("https:") || ada("javascript:") || ada("vbscript:")):
		return &Perilaku{"Perilaku.MshtaJarakJauh", "mshta menjalankan skrip dari internet atau dari baris perintah", true, 0}
	case nama == "regsvr32.exe" && ada("scrobj") && ada("/i:http"):
		return &Perilaku{"Perilaku.Regsvr32JarakJauh", "regsvr32 menjalankan skrip dari internet", true, 0}
	case nama == "certutil.exe" && (ada("urlcache") || ada("verifyctl")) && ada("http"),
		nama == "bitsadmin.exe" && ada("/transfer", "http"):
		return &Perilaku{"Perilaku.UnduhLewatAlatWindows", p.Nama + " dipakai mengunduh berkas dari internet", false, pelaku()}
	case nama == "wevtutil.exe" && reLog.MatchString(cmd):
		return &Perilaku{"Perilaku.HapusJejak", "menghapus catatan kejadian Windows", false, pelaku()}
	case progPS[nama] && ada("add-mppreference", "-exclusion"):
		return &Perilaku{"Perilaku.PengecualianDefender", "menambah pengecualian Microsoft Defender", false, pelaku()}
	}
	return nil
}
