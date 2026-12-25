//go:build windows

package sistem

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	procDispatcher  = advapi32.NewProc("StartServiceCtrlDispatcherW")
	procDaftarKendi = advapi32.NewProc("RegisterServiceCtrlHandlerExW")
	procAturStatus  = advapi32.NewProc("SetServiceStatus")
	procBukaSCM     = advapi32.NewProc("OpenSCManagerW")
	procBukaSvc     = advapi32.NewProc("OpenServiceW")
	procTutupSvc    = advapi32.NewProc("CloseServiceHandle")
	procTanyaSvc    = advapi32.NewProc("QueryServiceStatus")
	procMulaiSvc    = advapi32.NewProc("StartServiceW")
	procKendaliSvc  = advapi32.NewProc("ControlService")
	procHapusSvc    = advapi32.NewProc("DeleteService")
	procPemilik     = advapi32.NewProc("GetNamedSecurityInfoW")

	wtsapi32      = syscall.NewLazyDLL("wtsapi32.dll")
	procSesi      = wtsapi32.NewProc("WTSEnumerateSessionsW")
	procTokenSesi = wtsapi32.NewProc("WTSQueryUserToken")
	procBebasWTS  = wtsapi32.NewProc("WTSFreeMemory")
	userenv       = syscall.NewLazyDLL("userenv.dll")
	procBuatEnv   = userenv.NewProc("CreateEnvironmentBlock")
	procHapusEnv  = userenv.NewProc("DestroyEnvironmentBlock")
	procSesiPID   = kernel32.NewProc("ProcessIdToSessionId")
	procBukaMutex = kernel32.NewProc("CreateMutexW")
)

// statusSvc = SERVICE_STATUS
type statusSvc struct {
	Jenis, Keadaan, Terima, Keluar, KeluarKhusus, Cek, Tunggu uint32
}

var layananSvc struct {
	kerja    func(berhenti <-chan struct{})
	berhenti chan struct{}
	h        uintptr
	nama     *uint16
}

func lapor(keadaan, terima, tunggu uint32) {
	s := statusSvc{Jenis: 0x10, Keadaan: keadaan, Terima: terima, Tunggu: tunggu} // SERVICE_WIN32_OWN_PROCESS
	procAturStatus.Call(layananSvc.h, uintptr(unsafe.Pointer(&s)))
}

func kendaliService(perintah, _, _, _ uintptr) uintptr {
	switch perintah {
	case 1, 5: // SERVICE_CONTROL_STOP, SERVICE_CONTROL_SHUTDOWN
		lapor(3, 0, 20000)
		select {
		case <-layananSvc.berhenti:
		default:
			close(layananSvc.berhenti)
		}
		return 0
	case 4: // SERVICE_CONTROL_INTERROGATE
		return 0
	}
	return 120 // ERROR_CALL_NOT_IMPLEMENTED
}

func utamaService(_, _ uintptr) uintptr {
	layananSvc.h, _, _ = procDaftarKendi.Call(uintptr(unsafe.Pointer(layananSvc.nama)), syscall.NewCallback(kendaliService), 0)
	if layananSvc.h == 0 {
		return 0
	}
	lapor(2, 0, 20000)
	lapor(uint32(SvcBerjalan), 1|4, 0) // SERVICE_ACCEPT_STOP | SERVICE_ACCEPT_SHUTDOWN
	layananSvc.kerja(layananSvc.berhenti)
	lapor(uint32(SvcBerhenti), 0, 0)
	return 0
}

// Jalankan menyerahkan proses ini ke pengelola service Windows. kerja harus kembali setelah berhenti ditutup.
func (l LayananWindows) Jalankan(kerja func(berhenti <-chan struct{})) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	layananSvc.kerja, layananSvc.berhenti = kerja, make(chan struct{})
	layananSvc.nama, _ = syscall.UTF16PtrFromString(string(l))
	tabel := [2]struct {
		nama *uint16
		proc uintptr
	}{{layananSvc.nama, syscall.NewCallback(utamaService)}}
	if r, _, err := procDispatcher.Call(uintptr(unsafe.Pointer(&tabel[0]))); r == 0 {
		if err == syscall.Errno(1063) { // ERROR_FAILED_SERVICE_CONTROLLER_CONNECT
			return ErrBukanService
		}
		return err
	}
	return nil
}

func (l LayananWindows) dengan(hak uintptr, f func(h uintptr) error) error {
	m, _, err := procBukaSCM.Call(0, 0, 1) // SC_MANAGER_CONNECT
	if m == 0 {
		return err
	}
	defer procTutupSvc.Call(m)
	n, _ := syscall.UTF16PtrFromString(string(l))
	h, _, err := procBukaSvc.Call(m, uintptr(unsafe.Pointer(n)), hak)
	if h == 0 {
		return err
	}
	defer procTutupSvc.Call(h)
	return f(h)
}

const galatTanpaService = syscall.Errno(1060) // ERROR_SERVICE_DOES_NOT_EXIST

// Keadaan bisa ditanyakan akun biasa.
func (l LayananWindows) Keadaan() (KeadaanSvc, error) {
	var s statusSvc
	err := l.dengan(4, func(h uintptr) error { // SERVICE_QUERY_STATUS
		if r, _, err := procTanyaSvc.Call(h, uintptr(unsafe.Pointer(&s))); r == 0 {
			return err
		}
		return nil
	})
	if errors.Is(err, galatTanpaService) {
		return SvcTidakAda, nil
	}
	return KeadaanSvc(s.Keadaan), err
}

// Terpasang memeriksa apakah perlindungan komputer ini dijalankan sebagai service.
func (l LayananWindows) Terpasang() bool {
	k, err := l.Keadaan()
	return err == nil && k != SvcTidakAda || err != nil && regAda(`HKLM\SYSTEM\CurrentControlSet\Services\`+string(l))
}

func (l LayananWindows) tunggu(mau KeadaanSvc, lama time.Duration) error {
	for batas := time.Now().Add(lama); ; time.Sleep(200 * time.Millisecond) {
		k, err := l.Keadaan()
		if err == nil && k == mau {
			return nil
		}
		if time.Now().After(batas) {
			return errors.Join(fmt.Errorf("service %s tidak mencapai keadaan yang diminta (sekarang %d)", string(l), k), err)
		}
	}
}

func (l LayananWindows) Mulai() error {
	err := l.dengan(0x10, func(h uintptr) error { // SERVICE_START
		if r, _, err := procMulaiSvc.Call(h, 0, 0); r == 0 && err != syscall.Errno(1056) { // sudah berjalan
			return err
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("service tidak bisa dinyalakan: %w", err)
	}
	return l.tunggu(SvcBerjalan, 30*time.Second)
}

// Hentikan menunggu sampai service benar-benar berhenti. Tidak terpasang = tidak ada yang dihentikan.
func (l LayananWindows) Hentikan() error {
	err := l.dengan(0x20, func(h uintptr) error { // SERVICE_STOP
		var s statusSvc
		r, _, err := procKendaliSvc.Call(h, 1, uintptr(unsafe.Pointer(&s)))
		if r == 0 && err != syscall.Errno(1062) && err != syscall.Errno(1061) { // tidak berjalan; sedang berhenti
			return err
		}
		return nil
	})
	if errors.Is(err, galatTanpaService) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("service tidak bisa dihentikan: %w", err)
	}
	return l.tunggu(SvcBerhenti, 40*time.Second)
}

// Pasang mendaftarkan sebuah program sebagai service yang menyala sebelum siapa pun masuk, dan dinyalakan lagi oleh
// Windows bila berakhir tidak wajar. Akun biasa tidak bisa menghentikannya.
func (l LayananWindows) Pasang(exe, perintah, akun, tampil, ket string) error {
	jalur := `"` + exe + `" ` + perintah // tanda kutip wajib: jalurnya mengandung spasi
	aksi, n := "create", string(l)
	if l.Terpasang() {
		aksi = "config"
	}
	return errors.Join(
		jalan("sc", aksi, n, "binPath=", jalur, "start=", "auto", "obj=", akun, "DisplayName=", tampil),
		jalan("sc", "description", n, ket),
		jalan("sc", "failure", n, "reset=", "86400", "actions=", "restart/3000/restart/10000/restart/60000"),
		jalan("sc", "failureflag", n, "1"))
}

func JalankanService(kerja func(berhenti <-chan struct{})) error { return utama.Jalankan(kerja) }
func KeadaanService() (KeadaanSvc, error)                        { return utama.Keadaan() }
func ServiceTerpasang() bool                                     { return utama.Terpasang() }
func MulaiService() error                                        { return utama.Mulai() }
func HentikanService() error                                     { return utama.Hentikan() }
func HapusService() error                                        { return utama.Hapus() }

func PasangService(exe string) error {
	return utama.Pasang(exe, "service-jalan", "LocalSystem", namaFolder, "Perlindungan HanyaJasa Antivirus untuk semua akun di komputer ini.")
}

func (l LayananWindows) Hapus() error {
	if err := l.Hentikan(); err != nil {
		return err
	}
	err := l.dengan(0x10000, func(h uintptr) error { // DELETE
		if r, _, err := procHapusSvc.Call(h); r == 0 && err != syscall.Errno(1072) { // sudah ditandai untuk dihapus
			return err
		}
		return nil
	})
	if err != nil && !errors.Is(err, galatTanpaService) {
		return fmt.Errorf("service tidak bisa dihapus: %w", err)
	}
	return nil
}

// HapusTugas mencabut tugas penyala saat login; service menggantikannya.
func HapusTugas() error {
	if !TugasTerpasang() {
		return nil
	}
	return jalan("schtasks", "/delete", "/tn", NamaTugas, "/f")
}

// PasangTugas memasang lagi tugas penyala saat login untuk satu akun.
func PasangTugas(exe, pengguna string) error { return buatTugas(exe, pengguna, true) }

// ---------- Folder data ----------

const (
	hakTerkunci = "O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)" // hanya SYSTEM dan Administrator
	hakUmum     = hakTerkunci + "(A;OICI;0x1200a9;;;BU)"    // akun biasa hanya membaca
)

var procFolderKhusus = shell32.NewProc("SHGetFolderPathW")

// FolderService adalah folder data saat berjalan sebagai service. Ditanyakan ke Windows, bukan ke variabel
// lingkungan, karena variabel itu bisa diubah akun biasa.
func FolderService() string { return FolderDataUmum("HanyaJasaAV") }

// FolderDataUmum mengembalikan folder bernama itu di ProgramData.
func FolderDataUmum(nama string) string {
	b := make([]uint16, syscall.MAX_PATH)
	d := `C:\ProgramData`
	if r, _, _ := procFolderKhusus.Call(0, 0x23, 0, 0, uintptr(unsafe.Pointer(&b[0]))); r == 0 { // CSIDL_COMMON_APPDATA
		d = syscall.UTF16ToString(b)
	}
	return filepath.Join(d, nama)
}

func buatFolder(j, hak string) error {
	p, err := syscall.UTF16PtrFromString(j)
	if err != nil {
		return err
	}
	h, _ := syscall.UTF16PtrFromString(hak)
	var sd uintptr
	if r, _, err := procSDDL.Call(uintptr(unsafe.Pointer(h)), 1, uintptr(unsafe.Pointer(&sd)), 0); r == 0 {
		return err
	}
	defer syscall.LocalFree(syscall.Handle(sd))
	a := syscall.SecurityAttributes{SecurityDescriptor: sd}
	a.Length = uint32(unsafe.Sizeof(a))
	return syscall.CreateDirectory(p, &a) // haknya berlaku sejak folder lahir, tanpa jeda yang bisa disusupi
}

// milikAdmin memeriksa bahwa folder asli (bukan tautan) dan pemiliknya SYSTEM atau Administrators.
func milikAdmin(j string) bool {
	st, err := os.Lstat(j)
	if err != nil || !st.IsDir() || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return false
	}
	p, err := syscall.UTF16PtrFromString(j)
	if err != nil {
		return false
	}
	var pemilik *syscall.SID
	var sd uintptr
	if r, _, _ := procPemilik.Call(uintptr(unsafe.Pointer(p)), 1, 1, uintptr(unsafe.Pointer(&pemilik)), 0, 0, 0, uintptr(unsafe.Pointer(&sd))); r != 0 {
		return false
	}
	defer syscall.LocalFree(syscall.Handle(sd))
	s, err := pemilik.String()
	return err == nil && (s == "S-1-5-18" || s == "S-1-5-32-544")
}

// SiapkanFolderService membuat folder data yang tidak bisa dibaca atau diubah akun biasa. Siapa pun boleh membuat
// folder di ProgramData, jadi folder bernama sama yang sudah disiapkan orang lain disingkirkan, tidak dipakai.
func SiapkanFolderService() error {
	d := FolderService()
	return siapkanFolder([2]string{d, hakTerkunci}, [2]string{filepath.Join(d, "umum"), hakUmum})
}

// SiapkanFolderAkun membuat folder yang hanya bisa dibuka Administrator dan satu service berakun NT SERVICE.
func SiapkanFolderAkun(d string, l LayananWindows) error {
	return siapkanFolder([2]string{d, hakTerkunci + "(A;OICI;FA;;;" + l.SID() + ")"})
}

func siapkanFolder(folder ...[2]string) error {
	for _, x := range folder {
		if _, err := os.Lstat(x[0]); err == nil && !milikAdmin(x[0]) {
			if err := os.Rename(x[0], x[0]+".asing-"+time.Now().Format("20060102-150405")); err != nil {
				return fmt.Errorf("folder %s bukan milik Administrator dan tidak bisa disingkirkan: %w", x[0], err)
			}
		}
		if err := buatFolder(x[0], x[1]); err != nil && !(errors.Is(err, os.ErrExist) && milikAdmin(x[0])) {
			return fmt.Errorf("folder data %s tidak bisa dibuat: %w", x[0], err)
		}
	}
	return nil
}

// ---------- Ikon di setiap sesi pengguna ----------

// SesiPengguna mengembalikan nomor sesi yang sedang dipakai seseorang. Hanya berisi bila berjalan sebagai SYSTEM.
func SesiPengguna() []uint32 {
	type info struct {
		id      uint32
		nama    *uint16
		keadaan uint32
	}
	var d *info
	var n uint32
	if r, _, _ := procSesi.Call(0, 0, 1, uintptr(unsafe.Pointer(&d)), uintptr(unsafe.Pointer(&n))); r == 0 || d == nil {
		return nil
	}
	defer procBebasWTS.Call(uintptr(unsafe.Pointer(d)))
	var o []uint32
	for _, x := range unsafe.Slice(d, n) {
		if x.keadaan != 0 { // WTSActive
			continue
		}
		var t syscall.Token
		if r, _, _ := procTokenSesi.Call(uintptr(x.id), uintptr(unsafe.Pointer(&t))); r != 0 {
			t.Close()
			o = append(o, x.id)
		}
	}
	return o
}

// JalankanDiSesi menyalakan program sebagai pengguna sesi itu, dengan hak biasa. Hanya bisa dilakukan SYSTEM.
func JalankanDiSesi(sesi uint32, exe string, arg ...string) error {
	var t syscall.Token
	if r, _, err := procTokenSesi.Call(uintptr(sesi), uintptr(unsafe.Pointer(&t))); r == 0 {
		return err
	}
	defer t.Close()
	var env *uint16
	if r, _, err := procBuatEnv.Call(uintptr(unsafe.Pointer(&env)), uintptr(t), 0); r == 0 {
		return err
	}
	defer procHapusEnv.Call(uintptr(unsafe.Pointer(env)))
	p, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	b := []string{syscall.EscapeArg(exe)}
	for _, a := range arg {
		b = append(b, syscall.EscapeArg(a))
	}
	baris, err := syscall.UTF16PtrFromString(strings.Join(b, " "))
	if err != nil {
		return err
	}
	dir, _ := syscall.UTF16PtrFromString(filepath.Dir(exe))
	si := syscall.StartupInfo{}
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Desktop, _ = syscall.UTF16PtrFromString(`winsta0\default`)
	var pi syscall.ProcessInformation
	if err := syscall.CreateProcessAsUser(t, p, baris, nil, nil, false, 0x400|0x08000000, env, dir, &si, &pi); err != nil { // CREATE_UNICODE_ENVIRONMENT, CREATE_NO_WINDOW
		return err
	}
	syscall.CloseHandle(pi.Thread)
	syscall.CloseHandle(pi.Process)
	return nil
}

// SesiIni adalah nomor sesi proses ini.
func SesiIni() uint32 {
	var s uint32
	procSesiPID.Call(uintptr(os.Getpid()), uintptr(unsafe.Pointer(&s)))
	return s
}

var kunciIkon syscall.Handle

// KunciIkon memastikan hanya ada satu ikon di dekat jam per sesi.
func KunciIkon() bool {
	n, _ := syscall.UTF16PtrFromString(`Local\HanyaJasaAntivirusIkon`)
	h, _, err := procBukaMutex.Call(0, 0, uintptr(unsafe.Pointer(n)))
	if h == 0 {
		return false
	}
	if err == errSudahAda {
		syscall.CloseHandle(syscall.Handle(h))
		return false
	}
	kunciIkon = syscall.Handle(h)
	return true
}

func LepasKunciIkon() {
	if kunciIkon != 0 {
		syscall.CloseHandle(kunciIkon)
		kunciIkon = 0
	}
}

// sidMasuk mengembalikan akun yang registrinya sedang dimuat Windows.
func sidMasuk() []string {
	var o []string
	var nama [256]uint16
	for i := uint32(0); ; i++ {
		n := uint32(len(nama))
		if syscall.RegEnumKeyEx(syscall.HKEY_USERS, i, &nama[0], &n, nil, nil, nil, nil) != nil {
			return o
		}
		if s := syscall.UTF16ToString(nama[:n]); reSIDPengguna.MatchString(s) {
			o = append(o, s)
		}
	}
}

// ---------- Menghapus tepat berkas yang diperiksa ----------

var procInfoBerkas = kernel32.NewProc("SetFileInformationByHandle")

// BukaUntukHapus membuka berkas untuk dibaca lalu dihapus lewat pegangan yang sama, sehingga folder yang ditukar
// di tengah jalan tidak bisa mengalihkan penghapusan ke berkas lain. Tautan simbolik tidak diikuti.
func BukaUntukHapus(j string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(j)
	if err != nil {
		return nil, err
	}
	const hak = syscall.GENERIC_READ | 0x10000 | 0x100 // DELETE, FILE_WRITE_ATTRIBUTES
	h, err := syscall.CreateFile(p, hak, 1|2|4, nil, syscall.OPEN_EXISTING, 0x200000, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: j, Err: err}
	}
	return os.NewFile(uintptr(h), j), nil
}

// HapusTerbuka menghapus berkas dari BukaUntukHapus.
func HapusTerbuka(f *os.File) error {
	dasar := struct {
		waktu [4]int64
		atr   uint32
		_     uint32
	}{atr: 0x80} // FILE_ATTRIBUTE_NORMAL: berkas hanya-baca menolak dihapus
	procInfoBerkas.Call(f.Fd(), 0, uintptr(unsafe.Pointer(&dasar)), unsafe.Sizeof(dasar))
	hapus := byte(1)
	if r, _, err := procInfoBerkas.Call(f.Fd(), 4, uintptr(unsafe.Pointer(&hapus)), 1); r == 0 {
		return &os.PathError{Op: "remove", Path: f.Name(), Err: err}
	}
	return nil
}
