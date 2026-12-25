package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"hanyajasa/antivirus/pembaruan"
	"hanyajasa/antivirus/sistem"
)

var (
	procShellExecuteEx = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteExW")
	procCreateMutex    = syscall.NewLazyDLL("kernel32.dll").NewProc("CreateMutexW")
)

const (
	galatDiskPenuh  = syscall.Errno(112)  // ERROR_DISK_FULL
	galatSudahAda   = syscall.Errno(183)  // ERROR_ALREADY_EXISTS
	galatDibatalkan = syscall.Errno(1223) // ERROR_CANCELLED: UAC ditolak
)

func jalankan(p pilihan) int {
	kabari := func(s string) {
		fmt.Fprintln(os.Stderr, s)
		if !p.senyap {
			sistem.PesanTunggu(judul, s)
		}
	}
	if p.kerja {
		k, err := kerjakan(p.dir, p.pengguna, p.opsi())
		if err != nil {
			kabari(err.Error())
		}
		return k
	}
	terpasang := filepath.Join(sistem.FolderPasang(), "HanyaJasaAV.exe")
	ada := versi(terpasang)
	if pembaruan.LebihBaru(ada, Versi) {
		kabari(fmt.Sprintf("Versi yang lebih baru (%s) sudah terpasang.", ada))
		return kodeLebihBaruAda
	}
	if !p.senyap && !sistem.Tanya(judul, fmt.Sprintf("Pasang HanyaJasa Antivirus %s ke\n%s?\n\nAntivirus akan menyala otomatis saat login. "+
		"Dasbornya terbuka di peramban setelah selesai, biasanya kurang dari satu menit.", Versi, sistem.FolderPasang())) {
		return kodeDibatalkan
	}
	c, err := os.UserConfigDir()
	if err != nil {
		kabari(err.Error())
		return kodeGagal
	}
	u, err := user.Current()
	if err != nil {
		kabari(err.Error())
		return kodeGagal
	}
	dir := filepath.Join(c, "HanyaJasaAV")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		kabari(err.Error())
		return kodeGagal
	}
	var k int
	if sistem.Admin() {
		if k, err = kerjakan(dir, u.Username, p.opsi()); err != nil {
			kabari(err.Error())
		}
	} else {
		exe, err := os.Executable()
		if err != nil {
			kabari(err.Error())
			return kodeGagal
		}
		arg := []string{"/kerja", dir, u.Username}
		if p.senyap {
			arg = append(arg, "/S")
		}
		if p.service {
			arg = append(arg, "/SERVICE")
		}
		if p.pantauSaja {
			arg = append(arg, "/PANTAU-SAJA")
		}
		if p.lengkap {
			arg = append(arg, "/LENGKAP")
		}
		if k, err = jalankanAdmin(exe, arg...); err == galatDibatalkan {
			kabari("Pemasangan dibatalkan: izin Administrator tidak diberikan.")
			return kodeDibatalkan
		} else if err != nil {
			kabari("Gagal meminta izin Administrator: " + err.Error())
			return kodeGagal
		}
	}
	if k == kodeSukses && !p.senyap {
		sistem.Perintah(terpasang).Start() // membuka dasbor
	}
	return k
}

// versi menanyakan versi aplikasi terpasang; kosong bila belum ada.
func versi(exe string) string {
	o, err := sistem.Perintah(exe, "versi").Output()
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(string(o)), judul+" ")
}

// opsi adalah pilihan yang diteruskan ke perintah "pasang".
func (p pilihan) opsi() (o []string) {
	if p.service {
		o = append(o, "--service")
	}
	if p.pantauSaja {
		o = append(o, "--pantau-saja")
	}
	if p.lengkap {
		o = append(o, "--lengkap")
	}
	return o
}

// kerjakan memasang aplikasi (butuh admin).
func kerjakan(dir, pengguna string, opsi []string) (int, error) {
	n, _ := syscall.UTF16PtrFromString(`Global\HanyaJasaAntivirusSetup`)
	h, _, err := procCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(n)))
	if h == 0 || err == galatSudahAda {
		return kodeSedangPasang, errors.New("Pemasangan lain masih berjalan. Tunggu sampai selesai.")
	}
	defer syscall.CloseHandle(syscall.Handle(h))

	// Bukan di %TEMP%: folder itu bisa ditulis program biasa, sehingga .exe-nya bisa ditukar sebelum
	// dijalankan dengan hak admin. Isi Program Files hanya bisa diubah Administrator.
	sem, err := os.MkdirTemp(filepath.Dir(sistem.FolderPasang()), "HanyaJasaAV-setup-")
	if err != nil {
		return kodeUntuk(err), fmt.Errorf("Pemasangan gagal: %w", err)
	}
	defer hapus(sem)
	if err := ekstrak(isi, sem); err != nil {
		return kodeUntuk(err), fmt.Errorf("Pemasangan gagal: %w", err)
	}
	c := sistem.Perintah(filepath.Join(sem, "HanyaJasaAV.exe"), append([]string{"pasang", dir, pengguna}, opsi...)...)
	c.Env = append(os.Environ(), "HJAV_DIAM=1") // pesannya ditampilkan pemasang ini
	c.WaitDelay = 5 * time.Second
	o, err := c.CombinedOutput()
	var ke *exec.ExitError
	if err != nil && !errors.As(err, &ke) && !errors.Is(err, exec.ErrWaitDelay) {
		return kodeUntuk(err), fmt.Errorf("Pemasangan gagal: %w", err)
	}
	k := kodeDari(c.ProcessState.ExitCode())
	if k != kodeSukses {
		return k, errors.New(strings.TrimPrefix(strings.TrimSpace(string(o)), "Galat: "))
	}
	return k, nil
}

func kodeUntuk(err error) int {
	if errors.Is(err, galatDiskPenuh) {
		return kodeDiskPenuh
	}
	return kodeGagal
}

// ekstrak hanya menerima dua nama berkas yang dikenal.
func ekstrak(b []byte, ke string) error {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return fmt.Errorf("isi pemasang rusak: %w", err)
	}
	for _, n := range []string{"HanyaJasaAV.exe", "hjav.exe"} {
		f, err := z.Open(n)
		if err != nil {
			return fmt.Errorf("isi pemasang rusak: %w", err)
		}
		d, err := io.ReadAll(f) // CRC ikut diperiksa
		f.Close()
		if err != nil {
			return fmt.Errorf("isi pemasang rusak: %w", err)
		}
		if err := os.WriteFile(filepath.Join(ke, n), d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func hapus(d string) {
	for i := 0; i < 20 && os.RemoveAll(d) != nil; i++ { // antivirus lain kadang masih membacanya
		time.Sleep(250 * time.Millisecond)
	}
}

// infoShell = SHELLEXECUTEINFOW.
type infoShell struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       syscall.Handle
}

// jalankanAdmin menjalankan program lewat UAC, menunggunya, dan mengembalikan kode keluarnya.
func jalankanAdmin(exe string, arg ...string) (int, error) {
	a := make([]string, len(arg))
	for i := range arg {
		a[i] = syscall.EscapeArg(arg[i])
	}
	i := infoShell{fMask: 0x40 | 0x100 | 0x400, nShow: 1} // NOCLOSEPROCESS, NOASYNC, FLAG_NO_UI
	i.cbSize = uint32(unsafe.Sizeof(i))
	i.lpVerb, _ = syscall.UTF16PtrFromString("runas")
	var err error
	if i.lpFile, err = syscall.UTF16PtrFromString(exe); err != nil {
		return 0, err
	}
	if i.lpParameters, err = syscall.UTF16PtrFromString(strings.Join(a, " ")); err != nil {
		return 0, err
	}
	if r, _, err := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&i))); r == 0 {
		return 0, err
	}
	if i.hProcess == 0 {
		return 0, errors.New("proses pemasang tidak didapat")
	}
	defer syscall.CloseHandle(i.hProcess)
	if _, err := syscall.WaitForSingleObject(i.hProcess, syscall.INFINITE); err != nil {
		return 0, err
	}
	var k uint32
	err = syscall.GetExitCodeProcess(i.hProcess, &k)
	return int(k), err
}
