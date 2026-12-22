package sistem

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Jenis sumber yang bisa menyalakan program.
const (
	JenisRegistri = "Registry"
	JenisFolder   = "Folder Startup"
	JenisService  = "Service"
	JenisTugas    = "Task Scheduler"
	JenisCOM      = "Ekstensi/COM"
	JenisWMI      = "WMI"
)

// Temuan adalah satu tempat yang memicu program berjalan.
type Temuan struct {
	Jenis     string `json:"jenis"`
	Lokasi    string `json:"lokasi"`
	Nama      string `json:"nama"`
	Perintah  string `json:"perintah"`
	Status    string `json:"status"`
	Aktif     bool   `json:"aktif"`
	Persis    bool   `json:"persis"`    // memanggil program itu sendiri (bukan program lain dari aplikasi yang sama)
	Bisa      bool   `json:"bisa"`      // bisa dimatikan dari dasbor
	ButuhHak  bool   `json:"butuh_hak"` // perlu Administrator
	Menghapus bool   `json:"menghapus"` // mematikan berarti menghapus entri
}

// ProsesJalan adalah proses yang sedang berjalan beserta asal-usulnya.
type ProsesJalan struct {
	PID      int      `json:"pid"`
	Nama     string   `json:"nama"`
	Jalur    string   `json:"jalur"`
	Mulai    string   `json:"mulai"`
	Rantai   []string `json:"rantai"` // induk, kakek, ...
	Petunjuk string   `json:"petunjuk"`
}

// HasilSumber adalah hasil pencarian sumber startup.
type HasilSumber struct {
	Program string        `json:"program"`
	Folder  string        `json:"folder,omitempty"`
	Admin   bool          `json:"admin"`
	Temuan  []Temuan      `json:"temuan"`
	Proses  []ProsesJalan `json:"proses"`
	Galat   []string      `json:"galat,omitempty"`
}

// Sasaran adalah kata kunci pencarian (huruf kecil).
type Sasaran struct {
	Berkas string // wpscloudsvr.exe
	Folder string // kingsoft\wps office\ ; kosong bila hanya nama yang diberikan
}

var reFolderApp = regexp.MustCompile(`(?i)\\(?:appdata\\(?:local|locallow|roaming)(?:\\programs)?|program files(?: \(x86\))?|programdata)\\(.+)$`)
var reVersi = regexp.MustCompile(`^v?\d+(\.\d+)+$`)

// BuatSasaran mengurai jalur atau nama program. Folder aplikasi diambil tanpa nomor versi,
// karena entri startup sering menunjuk versi lain atau program peluncur di folder yang sama.
func BuatSasaran(program string) (Sasaran, error) {
	p := strings.ToLower(strings.Trim(strings.TrimSpace(LuaskanEnv(program)), `"`))
	p = strings.ReplaceAll(p, "/", `\`)
	i := strings.LastIndexByte(p, '\\')
	s := Sasaran{Berkas: p[i+1:]}
	if len(s.Berkas) < 3 || strings.ContainsAny(s.Berkas, `"*?<>|`) {
		return s, fmt.Errorf("isi nama atau jalur lengkap program, mis. wpscloudsvr.exe")
	}
	if !strings.Contains(s.Berkas, ".") {
		s.Berkas += ".exe"
	}
	if m := reFolderApp.FindStringSubmatch(p); m != nil {
		b := strings.Split(m[1], `\`)
		b = b[:len(b)-1]
		n := 0
		for n < len(b) && n < 2 && !reVersi.MatchString(b[n]) {
			n++
		}
		// "Microsoft" atau "Common Files" saja terlalu umum
		if n == 2 || n == 1 && b[0] != "microsoft" && b[0] != "common files" && b[0] != "temp" {
			s.Folder = strings.Join(b[:n], `\`) + `\`
		}
	}
	return s, nil
}

// Cocok memeriksa sebuah perintah: persis = menyebut program itu, kena = program atau folder aplikasinya.
func (s Sasaran) Cocok(teks string) (kena, persis bool) {
	t := strings.ToLower(LuaskanEnv(teks))
	for i := 0; ; {
		j := strings.Index(t[i:], s.Berkas)
		if j < 0 {
			break
		}
		// "ps.exe" tidak boleh cocok dengan "wps.exe"
		if i += j; i == 0 || strings.IndexByte(`\/" '=,`, t[i-1]) >= 0 {
			return true, true
		}
		i++
	}
	return s.Folder != "" && strings.Contains(t, s.Folder), false
}

// NilaiReg adalah satu nilai registri.
type NilaiReg struct{ Kunci, Nama, Tipe, Data string }

var reNilai = regexp.MustCompile(`^    (.*?)    (REG_[A-Z_]+)(?:    (.*))?$`)

// BacaRegDalam mengurai keluaran "reg query <kunci> /s".
func BacaRegDalam(out string) []NilaiReg {
	var o []NilaiReg
	kunci := ""
	for _, b := range strings.Split(out, "\n") {
		b = strings.TrimRight(b, "\r")
		if strings.HasPrefix(b, "HKEY_") {
			kunci = b
		} else if m := reNilai.FindStringSubmatch(b); m != nil && kunci != "" {
			o = append(o, NilaiReg{kunci, m[1], m[2], strings.TrimSpace(m[3])})
		}
	}
	return o
}

// TugasJadwal adalah satu tugas Task Scheduler.
type TugasJadwal struct {
	Nama, Perintah string
	Aktif          bool
	Pemicu         []string
}

var (
	reTugas    = regexp.MustCompile(`(?s)<!--\s*(\\.*?)\s*-->\s*(?:<\?xml.*?\?>\s*)?(<Task[ >].*?</Task>)`)
	reExec     = regexp.MustCompile(`(?s)<Exec[ >].*?</Exec>`)
	reCommand  = regexp.MustCompile(`(?s)<Command>(.*?)</Command>`)
	reArgumen  = regexp.MustCompile(`(?s)<Arguments>(.*?)</Arguments>`)
	reSetelan  = regexp.MustCompile(`(?s)<Settings>.*?</Settings>`)
	reAktif    = regexp.MustCompile(`<Enabled>\s*false\s*</Enabled>`)
	rePemicu   = regexp.MustCompile(`<(Logon|Boot|Calendar|Time|Event|Idle|SessionStateChange|Registration)Trigger[ >/]`)
	reInterval = regexp.MustCompile(`<Interval>\s*(.*?)\s*</Interval>`)
	namaPemicu = map[string]string{"Logon": "saat login", "Boot": "saat Windows menyala", "Calendar": "terjadwal", "Time": "terjadwal",
		"Event": "saat peristiwa tertentu", "Idle": "saat komputer menganggur", "SessionStateChange": "saat layar dikunci/dibuka", "Registration": "saat tugas dibuat"}
)

// BacaTugas mengurai keluaran "schtasks /query /xml ONE" (sama di semua bahasa Windows).
func BacaTugas(out string) []TugasJadwal {
	var o []TugasJadwal
	for _, m := range reTugas.FindAllStringSubmatch(out, -1) {
		t := TugasJadwal{Nama: html.UnescapeString(m[1]), Aktif: !reAktif.MatchString(reSetelan.FindString(m[2]))}
		var p []string
		for _, e := range reExec.FindAllString(m[2], -1) {
			c := ""
			if x := reCommand.FindStringSubmatch(e); x != nil {
				c = strings.TrimSpace(html.UnescapeString(x[1]))
			}
			if x := reArgumen.FindStringSubmatch(e); x != nil {
				c += " " + strings.TrimSpace(html.UnescapeString(x[1]))
			}
			p = append(p, c)
		}
		t.Perintah = strings.Join(p, " ; ")
		sudah := map[string]bool{}
		for _, x := range rePemicu.FindAllStringSubmatch(m[2], -1) {
			if n := namaPemicu[x[1]]; !sudah[n] {
				sudah[n] = true
				t.Pemicu = append(t.Pemicu, n)
			}
		}
		if x := reInterval.FindStringSubmatch(m[2]); x != nil && len(t.Pemicu) > 0 {
			t.Pemicu = append(t.Pemicu, "berulang tiap "+strings.TrimPrefix(strings.TrimPrefix(x[1], "P"), "T"))
		}
		o = append(o, t)
	}
	return o
}

// teksKeluaran mengubah keluaran UTF-16 (sebagian alat Windows) menjadi UTF-8.
func teksKeluaran(b []byte) string {
	if bytes.HasPrefix(b, []byte{0xff, 0xfe}) || len(b) > 3 && b[1] == 0 && b[3] == 0 {
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[2*i:])
		}
		return strings.TrimPrefix(string(utf16.Decode(u)), "\ufeff")
	}
	return strings.TrimPrefix(string(b), "\ufeff")
}

func keluaran(nama string, arg ...string) (string, error) {
	c := Perintah(nama, arg...)
	var o bytes.Buffer
	c.Stdout = &o
	if err := c.Start(); err != nil {
		return "", err
	}
	t := time.AfterFunc(90*time.Second, func() { c.Process.Kill() })
	defer t.Stop()
	err := c.Wait()
	return teksKeluaran(o.Bytes()), err
}

type barisProses struct {
	I int    `json:"i"`
	P int    `json:"p"`
	N string `json:"n"`
	J string `json:"j"`
	C string `json:"c"`
	M string `json:"m"`
}

// SusunProses memilih proses sasaran dan menelusuri induknya.
func SusunProses(semua []barisProses, s Sasaran) []ProsesJalan {
	id := map[int]barisProses{}
	for _, p := range semua {
		id[p.I] = p
	}
	out := []ProsesJalan{}
	for _, p := range semua {
		if !strings.EqualFold(p.N, s.Berkas) {
			continue
		}
		h := ProsesJalan{PID: p.I, Nama: p.N, Jalur: p.J, Mulai: p.M, Rantai: []string{}}
		anak := p
		for i := 0; i < 8; i++ {
			q, ada := id[anak.P]
			// PID bisa dipakai ulang: induk harus lebih dulu berjalan daripada anaknya
			if !ada || q.I == anak.I || q.I == 0 || (q.M != "" && anak.M != "" && q.M > anak.M) {
				if i == 0 {
					h.Petunjuk = "Program yang menyalakannya sudah tertutup; lihat daftar sumber di bawah."
				}
				break
			}
			h.Rantai = append(h.Rantai, fmt.Sprintf("%s (PID %d)", q.N, q.I))
			if h.Petunjuk == "" && !strings.EqualFold(q.N, p.N) {
				h.Petunjuk = petunjukInduk(q)
			}
			anak = q
		}
		out = append(out, h)
	}
	return out
}

func petunjukInduk(q barisProses) string {
	switch strings.ToLower(q.N) {
	case "services.exe":
		return "Dinyalakan sebagai Service Windows."
	case "svchost.exe", "taskeng.exe":
		c := strings.ToLower(q.C)
		switch {
		case strings.Contains(c, "schedule") || strings.EqualFold(q.N, "taskeng.exe"):
			return "Dinyalakan oleh Task Scheduler."
		case strings.Contains(c, "dcomlaunch"):
			return "Dinyalakan oleh Windows atas permintaan program lain (COM)."
		}
		return "Dinyalakan oleh layanan Windows, biasanya Task Scheduler atau COM."
	case "explorer.exe":
		return "Dinyalakan dari sesi pengguna: Registry Run, folder Startup, atau diklik."
	case "winlogon.exe", "userinit.exe":
		return "Dinyalakan saat login Windows."
	}
	return "Dinyalakan oleh " + q.N + ". Cari juga sumber startup program itu."
}

const skripProses = `[Console]::OutputEncoding=New-Object Text.UTF8Encoding $false;` +
	`$p=@(Get-CimInstance Win32_Process|ForEach-Object{$m='';if($_.CreationDate){$m=$_.CreationDate.ToString('yyyy-MM-dd HH:mm:ss')};` +
	`[pscustomobject]@{i=$_.ProcessId;p=$_.ParentProcessId;n=$_.Name;j=$_.ExecutablePath;c=$_.CommandLine;m=$m}});` +
	`$w=@(Get-CimInstance -Namespace root/subscription -ClassName CommandLineEventConsumer -ErrorAction SilentlyContinue|` +
	`ForEach-Object{[pscustomobject]@{n=$_.Name;c=[string]$_.CommandLineTemplate+' '+[string]$_.ExecutablePath}});` +
	`ConvertTo-Json -InputObject @{p=$p;w=$w} -Depth 3 -Compress`

const (
	cv     = `Software\Microsoft\Windows\CurrentVersion`
	cvNT   = `Software\Microsoft\Windows NT\CurrentVersion`
	kunciS = `HKLM\SYSTEM\CurrentControlSet\Services`
)

// CariSumber mencari semua tempat yang membuat sebuah program berjalan otomatis.
func CariSumber(program string) (HasilSumber, error) {
	h := HasilSumber{Program: strings.TrimSpace(program), Admin: Admin(), Temuan: []Temuan{}, Proses: []ProsesJalan{}}
	s, err := BuatSasaran(program)
	if err != nil {
		return h, err
	}
	h.Folder = strings.TrimSuffix(s.Folder, `\`)
	if runtime.GOOS != "windows" {
		return h, fmt.Errorf("pencarian sumber startup hanya tersedia di Windows")
	}
	tambah := func(t Temuan, teks string) {
		if kena, persis := s.Cocok(teks); kena {
			t.Persis = persis
			h.Temuan = append(h.Temuan, t)
		}
	}

	// 1. Registry: kunci startup biasa
	for _, k := range []string{`HKCU\` + cv + `\Run`, `HKCU\` + cv + `\RunOnce`, `HKLM\` + cv + `\Run`, `HKLM\` + cv + `\RunOnce`,
		`HKLM\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`, `HKLM\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce`,
		`HKCU\` + cv + `\Policies\Explorer\Run`, `HKLM\` + cv + `\Policies\Explorer\Run`,
		`HKCU\` + cvNT + `\Windows`, `HKLM\` + cvNT + `\Windows`, `HKCU\` + cvNT + `\Winlogon`, `HKLM\` + cvNT + `\Winlogon`, `HKCU\Environment`} {
		out, err := keluaran("reg", "query", k)
		if err != nil {
			continue // kunci tidak ada
		}
		for _, v := range BacaRegDalam(out) {
			if strings.EqualFold(k, `HKCU\Environment`) && !strings.EqualFold(v.Nama, "UserInitMprLogonScript") {
				continue
			}
			t := Temuan{Jenis: JenisRegistri, Lokasi: k, Nama: v.Nama, Perintah: v.Data, Status: "aktif saat login", Aktif: true}
			for _, x := range KunciRun {
				if strings.EqualFold(x, k) {
					t.Lokasi, t.Bisa, t.Menghapus, t.ButuhHak = x, true, true, strings.HasPrefix(x, "HKLM")
				}
			}
			if dimatikan(k, v.Nama) {
				t.Aktif, t.Status = false, "dimatikan lewat Task Manager"
			}
			tambah(t, v.Data)
		}
	}

	// 2. Registry luas: reg.exe yang menyaring agar cepat
	cari := []string{s.Berkas}
	if s.Folder != "" {
		cari = append(cari, strings.TrimSuffix(s.Folder, `\`))
	}
	luas := func(k string, f func(v NilaiReg)) {
		sudah := map[NilaiReg]bool{}
		for _, c := range cari {
			out, _ := keluaran("reg", "query", k, "/s", "/d", "/f", c) // kode 1 = tidak ditemukan
			for _, v := range BacaRegDalam(out) {
				if !sudah[v] {
					sudah[v] = true
					f(v)
				}
			}
		}
	}
	for _, k := range []string{`HKLM\Software\Microsoft\Active Setup\Installed Components`, `HKLM\Software\WOW6432Node\Microsoft\Active Setup\Installed Components`} {
		luas(k, func(v NilaiReg) {
			if strings.EqualFold(v.Nama, "StubPath") {
				tambah(Temuan{Jenis: JenisRegistri, Lokasi: v.Kunci, Nama: v.Nama, Perintah: v.Data, Status: "Active Setup: sekali per pengguna saat login", Aktif: true}, v.Data)
			}
		})
	}
	luas(`HKLM\`+cvNT+`\Image File Execution Options`, func(v NilaiReg) {
		if strings.EqualFold(v.Nama, "Debugger") {
			tambah(Temuan{Jenis: JenisRegistri, Lokasi: v.Kunci, Nama: v.Nama, Perintah: v.Data, Status: "membajak program lain (IFEO), patut dicurigai", Aktif: true}, v.Data)
		}
	})
	for _, k := range []string{`HKCU\Software\Classes\CLSID`, `HKLM\Software\Classes\CLSID`, `HKLM\Software\Classes\WOW6432Node\CLSID`} {
		luas(k, func(v NilaiReg) {
			n := strings.ToLower(v.Kunci[strings.LastIndexByte(v.Kunci, '\\')+1:])
			if n == "localserver32" || n == "inprocserver32" {
				tambah(Temuan{Jenis: JenisCOM, Lokasi: v.Kunci, Nama: v.Nama, Perintah: v.Data, Status: "hanya bila dipanggil Explorer/program lain", Aktif: true}, v.Data)
			}
		})
	}

	// 3. Service
	luas(kunciS, func(v NilaiReg) {
		n := strings.ToLower(v.Nama)
		if n != "imagepath" && n != "servicedll" && n != "failurecommand" {
			return
		}
		sisa := v.Kunci[strings.Index(strings.ToLower(v.Kunci), `\services\`)+len(`\services\`):]
		nama, _, _ := strings.Cut(sisa, `\`)
		t := Temuan{Jenis: JenisService, Lokasi: kunciS + `\` + nama, Nama: nama, Perintah: v.Data, ButuhHak: true}
		t.Status, t.Aktif = statusService(t.Lokasi)
		t.Bisa = t.Aktif && !milikWindows(v.Data)
		tambah(t, v.Data)
	})

	// 4. Task Scheduler
	if out, err := keluaran("schtasks", "/query", "/xml", "ONE"); err != nil && out == "" {
		h.Galat = append(h.Galat, "Task Scheduler tidak bisa dibaca: "+err.Error())
	} else {
		for _, j := range BacaTugas(out) {
			t := Temuan{Jenis: JenisTugas, Lokasi: "Task Scheduler", Nama: j.Nama, Perintah: j.Perintah, Aktif: j.Aktif, Status: strings.Join(j.Pemicu, ", ")}
			if t.Status == "" {
				t.Status = "hanya bila dipanggil program lain"
			}
			if !j.Aktif {
				t.Status = "nonaktif"
			}
			t.Bisa = j.Aktif && !milikWindows(j.Perintah)
			tambah(t, j.Perintah)
		}
	}

	// 5. Folder Startup (pintasan .lnk menyimpan jalur tujuannya sebagai ANSI/UTF-16)
	for _, d := range FolderPenting()[4:] {
		m, _ := os.ReadDir(d)
		for _, x := range m {
			if x.IsDir() || strings.EqualFold(x.Name(), "desktop.ini") {
				continue
			}
			j := filepath.Join(d, x.Name())
			teks := `\` + x.Name()
			if st, err := x.Info(); err == nil && st.Size() < 1<<20 {
				b, _ := os.ReadFile(j)
				teks += " " + strings.ReplaceAll(string(b), "\x00", "")
			}
			t := Temuan{Jenis: JenisFolder, Lokasi: d, Nama: x.Name(), Perintah: j, Status: "aktif saat login", Aktif: true, Bisa: true, Menghapus: true}
			if dimatikan(d, x.Name()) {
				t.Aktif, t.Status = false, "dimatikan lewat Task Manager"
			}
			tambah(t, teks)
		}
	}

	// 6. Proses yang sedang berjalan & WMI
	out, err := keluaran("powershell", "-NoProfile", "-NonInteractive", "-Command", skripProses)
	var ps struct {
		P []barisProses           `json:"p"`
		W []struct{ N, C string } `json:"w"`
	}
	if err == nil {
		err = json.Unmarshal([]byte(strings.TrimSpace(out)), &ps)
	}
	if err != nil {
		h.Galat = append(h.Galat, "Daftar proses tidak bisa dibaca: "+err.Error())
	}
	h.Proses = SusunProses(ps.P, s)
	for _, w := range ps.W {
		tambah(Temuan{Jenis: JenisWMI, Lokasi: `root\subscription`, Nama: w.N, Perintah: strings.TrimSpace(w.C), Status: "dipicu peristiwa Windows, patut dicurigai", Aktif: true}, w.C)
	}
	return h, nil
}

func milikWindows(perintah string) bool {
	p := strings.ToLower(strings.TrimLeft(perintah, `"\? `))
	w := strings.ToLower(os.Getenv("SystemRoot"))
	return strings.HasPrefix(p, "system32") || strings.HasPrefix(p, "systemroot") || strings.HasPrefix(p, "%systemroot%") ||
		strings.HasPrefix(p, "%windir%") || (w != "" && strings.HasPrefix(p, w+`\`))
}

func statusService(kunci string) (string, bool) {
	out, _ := keluaran("reg", "query", kunci, "/v", "Start")
	mulai := int64(-1)
	for _, v := range BacaRegDalam(out) {
		mulai, _ = strconv.ParseInt(v.Data, 0, 32)
	}
	switch mulai {
	case 0, 1, 2:
		return "otomatis saat Windows menyala", true
	case 3:
		if _, err := keluaran("reg", "query", kunci+`\TriggerInfo`); err == nil {
			return "manual, tetapi dipicu peristiwa Windows", true
		}
		return "manual (bisa dinyalakan program lain)", true
	case 4:
		return "nonaktif", false
	}
	return "tidak diketahui", true
}

// dimatikan membaca tanda "Disabled" yang dibuat Task Manager (bita pertama ganjil).
func dimatikan(sumber, nama string) bool {
	akar, sub := "HKCU", "StartupFolder"
	l := strings.ToLower(sumber)
	if strings.HasPrefix(l, "hklm") || strings.HasPrefix(l, strings.ToLower(os.Getenv("ProgramData"))+`\`) {
		akar = "HKLM"
	}
	if strings.HasPrefix(l, "hk") {
		if !strings.HasSuffix(l, `\currentversion\run`) {
			return false
		}
		if sub = "Run"; strings.Contains(l, "wow6432node") {
			sub = "Run32"
		}
	}
	out, err := keluaran("reg", "query", akar+`\`+cv+`\Explorer\StartupApproved\`+sub, "/v", nama)
	if err != nil {
		return false
	}
	for _, v := range BacaRegDalam(out) {
		if len(v.Data) >= 2 {
			b, err := strconv.ParseUint(v.Data[:2], 16, 8)
			return err == nil && b&1 == 1
		}
	}
	return false
}

// MatikanSumber mematikan satu temuan. Service & tugas hanya dinonaktifkan (bisa dinyalakan lagi).
func MatikanSumber(t Temuan) (string, error) {
	if !t.Bisa {
		return "", fmt.Errorf("sumber ini tidak bisa dimatikan dari sini")
	}
	jalan := func(nama string, arg ...string) error {
		o, err := Perintah(nama, arg...).CombinedOutput()
		if err != nil {
			g := strings.TrimSpace(teksKeluaran(o))
			if t.ButuhHak && !Admin() || strings.Contains(strings.ToLower(g), "denied") || strings.Contains(strings.ToLower(g), "ditolak") {
				return fmt.Errorf("perlu Run as administrator (%s)", g)
			}
			return fmt.Errorf("gagal: %s", g)
		}
		return nil
	}
	switch t.Jenis {
	case JenisRegistri, JenisFolder:
		return "Entri startup dihapus: " + t.Nama, HapusStartup(t.Lokasi, t.Nama)
	case JenisService:
		if err := jalan("sc", "config", t.Nama, "start=", "disabled"); err != nil {
			return "", err
		}
		Perintah("sc", "stop", t.Nama).Run() // boleh gagal bila memang tidak berjalan
		return `Service dinonaktifkan. Untuk menyalakan lagi: sc config "` + t.Nama + `" start= demand`, nil
	case JenisTugas:
		return `Tugas dinonaktifkan. Untuk menyalakan lagi: schtasks /change /tn "` + t.Nama + `" /enable`,
			jalan("schtasks", "/change", "/tn", t.Nama, "/disable")
	}
	return "", fmt.Errorf("jenis sumber tidak dikenal")
}
