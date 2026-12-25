//go:build windows

package sistem

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var procShellExecute = shell32.NewProc("ShellExecuteW")

const (
	namaFolder    = "HanyaJasa Antivirus"
	kunciCopot    = `HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall\HanyaJasaAV`
	teksMenu      = "Pindai dengan HanyaJasa Antivirus"
	kelasExplorer = `HKLM\Software\Classes\`
)

var jenisExplorer = []string{"*", "Directory", "Drive"}

// FolderPasang adalah satu-satunya lokasi pemasangan: C:\Program Files\HanyaJasa Antivirus.
// Folder ini hanya bisa ditulis Administrator, sehingga aman untuk tugas berhak admin.
func FolderPasang() string {
	d := os.Getenv("ProgramW6432") // tetap 64-bit walau aplikasinya 32-bit
	if d == "" {
		d = os.Getenv("ProgramFiles")
	}
	if d == "" {
		return ""
	}
	return filepath.Join(d, namaFolder)
}

func kotak(judul, pesan string, tanda uintptr) uintptr {
	j, _ := syscall.UTF16PtrFromString(judul)
	p, _ := syscall.UTF16PtrFromString(pesan)
	r, _, _ := kotakPesan.Call(0, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(j)), tanda|0x10000)
	return r
}

// Tanya menampilkan pertanyaan Ya/Tidak.
func Tanya(judul, pesan string) bool { return kotak(judul, pesan, 0x4|0x20) == 6 }

// PesanTunggu menampilkan kotak pesan dan menunggu ditutup.
func PesanTunggu(judul, pesan string) { kotak(judul, pesan, 0x40) }

// JalankanAdmin menjalankan program dengan hak Administrator (Windows menampilkan UAC bila perlu).
func JalankanAdmin(exe string, arg ...string) error {
	for i := range arg {
		arg[i] = syscall.EscapeArg(arg[i])
	}
	v, _ := syscall.UTF16PtrFromString("runas")
	f, _ := syscall.UTF16PtrFromString(exe)
	a, _ := syscall.UTF16PtrFromString(strings.Join(arg, " "))
	r, _, err := procShellExecute.Call(0, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(f)), uintptr(unsafe.Pointer(a)), 0, 1)
	if r > 32 {
		return nil
	}
	if err == syscall.Errno(1223) || r == 5 {
		return errors.New("izin Administrator tidak diberikan")
	}
	return fmt.Errorf("gagal meminta hak Administrator (kode %d)", r)
}

func jalan(nama string, arg ...string) error {
	if o, err := Perintah(nama, arg...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s %s: %w: %s", nama, arg[0], err, strings.TrimSpace(string(o)))
	}
	return nil
}

func regIsi(kunci, nama, jenis, isi string) error {
	a := []string{"add", kunci, "/v", nama, "/t", jenis, "/d", isi, "/f"}
	if nama == "" {
		a = []string{"add", kunci, "/ve", "/t", jenis, "/d", isi, "/f"}
	}
	return jalan("reg", a...)
}

func buatTugas(exe, pengguna string, nyala bool) error {
	f, err := os.CreateTemp("", "hjav-*.xml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	b := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(XMLTugas(exe, pengguna, nyala))) {
		b = append(b, byte(u), byte(u>>8))
	}
	_, err = f.Write(b)
	f.Close()
	if err != nil {
		return err
	}
	return jalan("schtasks", "/create", "/tn", NamaTugas, "/xml", f.Name(), "/f")
}

// TugasTerpasang memeriksa apakah tugas penyala berhak admin sudah ada.
func TugasTerpasang() bool { return Perintah("schtasks", "/query", "/tn", NamaTugas).Run() == nil }

// JalankanTugas menyalakan aplikasi terpasang dengan hak admin tanpa UAC.
func JalankanTugas() error { return jalan("schtasks", "/run", "/tn", NamaTugas) }

var rePemicuMati = regexp.MustCompile(`(?s)<LogonTrigger>.*?<Enabled>\s*false\s*</Enabled>.*?</LogonTrigger>`)

func autostartRegistri() bool {
	nilai, _ := regBaca(kunciAuto)
	for _, v := range nilai {
		if strings.EqualFold(v.Nama, namaAuto) {
			return true
		}
	}
	o, err := Perintah("schtasks", "/query", "/tn", NamaTugas, "/xml").Output()
	return err == nil && strings.Contains(string(o), "<LogonTrigger>") && !rePemicuMati.Match(o)
}

func pintasan() string {
	return filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs`, namaFolder+".lnk")
}

// PasangIntegrasi mendaftarkan aplikasi terpasang ke Windows: autostart berhak admin, menu klik kanan
// Explorer, menu Start, dan daftar "Aplikasi terpasang". pengguna kosong = tanpa autostart, karena dijalankan service.
func PasangIntegrasi(exe, pengguna, versi string) error {
	ikon := filepath.Join(filepath.Dir(exe), "ikon.ico")
	if err := os.WriteFile(ikon, BerkasICO(), 0o644); err != nil {
		return err
	}
	if pengguna != "" {
		if err := buatTugas(exe, pengguna, true); err != nil {
			return err
		}
	}
	for _, j := range jenisExplorer {
		k := kelasExplorer + j + `\shell\HanyaJasaAV`
		if err := errors.Join(regIsi(k, "", "REG_SZ", teksMenu), regIsi(k, "Icon", "REG_SZ", ikon),
			regIsi(k+`\command`, "", "REG_SZ", `"`+exe+`" menu "%1"`)); err != nil {
			return err
		}
	}
	for _, x := range [][3]string{{"DisplayName", "REG_SZ", namaFolder}, {"DisplayVersion", "REG_SZ", versi},
		{"Publisher", "REG_SZ", "HanyaJasa.Com"}, {"URLInfoAbout", "REG_SZ", "https://www.hanyajasa.com/"},
		{"DisplayIcon", "REG_SZ", ikon}, {"InstallLocation", "REG_SZ", filepath.Dir(exe)},
		{"UninstallString", "REG_SZ", `"` + exe + `" copot`},
		{"QuietUninstallString", "REG_SZ", `"` + exe + `" copot --yakin`}, {"NoModify", "REG_DWORD", "1"}, {"NoRepair", "REG_DWORD", "1"}} {
		if err := regIsi(kunciCopot, x[0], x[1], x[2]); err != nil {
			return err
		}
	}
	c := Perintah("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"$s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:HJ_LNK);$s.TargetPath=$env:HJ_EXE;$s.IconLocation=$env:HJ_ICO;$s.Save()")
	c.Env = append(os.Environ(), "HJ_LNK="+pintasan(), "HJ_EXE="+exe, "HJ_ICO="+ikon)
	if o, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("pintasan menu Start: %w: %s", err, strings.TrimSpace(string(o)))
	}
	return nil
}

// SelaraskanVersi memperbaiki versi di Settings → Apps setelah aplikasi memperbarui dirinya.
func SelaraskanVersi(versi string) {
	if Admin() && Perintah("reg", "query", kunciCopot, "/v", "DisplayVersion").Run() == nil {
		regIsi(kunciCopot, "DisplayVersion", "REG_SZ", versi)
	}
}

// LepasIntegrasi membatalkan PasangIntegrasi.
func LepasIntegrasi() []error {
	var g []error
	tambah := func(err error) {
		if err != nil {
			g = append(g, err)
		}
	}
	if TugasTerpasang() {
		tambah(jalan("schtasks", "/delete", "/tn", NamaTugas, "/f"))
	}
	kunci := []string{kunciCopot}
	for _, j := range jenisExplorer {
		kunci = append(kunci, kelasExplorer+j+`\shell\HanyaJasaAV`)
	}
	for _, k := range kunci {
		if Perintah("reg", "query", k).Run() == nil {
			tambah(jalan("reg", "delete", k, "/f"))
		}
	}
	if err := os.Remove(pintasan()); !os.IsNotExist(err) {
		tambah(err)
	}
	return g
}

// HapusDiriNanti menghapus .exe yang sedang berjalan beserta foldernya (bila kosong) setelah proses ini berakhir.
func HapusDiriNanti(exe string) error {
	c := Perintah(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
	c.SysProcAttr.CmdLine = `cmd.exe /d /s /c "ping -n 4 127.0.0.1 >nul & del /f /q "` + exe + `" & rmdir "` + filepath.Dir(exe) + `""`
	c.Dir = os.Getenv("SystemRoot") // folder kerja di dalam folder yang dihapus membuatnya terkunci
	return c.Start()
}
