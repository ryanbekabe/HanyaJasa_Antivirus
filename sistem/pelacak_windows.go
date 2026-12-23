//go:build windows

package sistem

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	ntdll           = syscall.NewLazyDLL("ntdll.dll")
	procBekukan     = ntdll.NewProc("NtSuspendProcess")
	procLanjutkan   = ntdll.NewProc("NtResumeProcess")
	procAturProses  = ntdll.NewProc("NtSetInformationProcess")
	procKritis      = kernel32.NewProc("IsProcessCritical")
	procPindah      = kernel32.NewProc("MoveFileExW")
	procTanyaAudit  = advapi32.NewProc("AuditQuerySystemPolicy")
	procAturAudit   = advapi32.NewProc("AuditSetSystemPolicy")
	procBebasAudit  = advapi32.NewProc("AuditFree")
	procHak         = advapi32.NewProc("LookupPrivilegeValueW")
	procAturHak     = advapi32.NewProc("AdjustTokenPrivileges")
	procSDDL        = advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	procAturBerkas  = advapi32.NewProc("SetFileSecurityW")
	guidLogin       = syscall.GUID{Data1: 0x0CCE9215, Data2: 0x69AE, Data3: 0x11D9, Data4: [8]byte{0xBE, 0xD3, 0x50, 0x50, 0x54, 0x50, 0x30, 0x30}} // Logon/Logoff → Logon
	guidSistemBerks = syscall.GUID{Data1: 0x0CCE921D, Data2: 0x69AE, Data3: 0x11D9, Data4: [8]byte{0xBE, 0xD3, 0x50, 0x50, 0x54, 0x50, 0x30, 0x30}} // Object Access → File System
)

// AUDIT_POLICY_INFORMATION
type infoAudit struct {
	Sub      syscall.GUID
	Isi      uint32
	Kategori syscall.GUID
}

func galatWin(r uintptr, err error) error {
	if r != 0 {
		return nil
	}
	if e, ok := err.(syscall.Errno); ok && e != 0 {
		return e
	}
	return errors.New("Windows menolak permintaan")
}

// nyalakanHak mengaktifkan hak istimewa yang sudah dimiliki Administrator tetapi mati secara bawaan.
func nyalakanHak(nama string) error {
	var t syscall.Token
	p, _ := syscall.GetCurrentProcess()
	if err := syscall.OpenProcessToken(p, syscall.TOKEN_ADJUST_PRIVILEGES|syscall.TOKEN_QUERY, &t); err != nil {
		return err
	}
	defer t.Close()
	hak := struct {
		N    uint32
		Luid [2]uint32
		Attr uint32
	}{N: 1, Attr: 2} // SE_PRIVILEGE_ENABLED
	n, _ := syscall.UTF16PtrFromString(nama)
	if r, _, err := procHak.Call(0, uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(&hak.Luid))); r == 0 {
		return err
	}
	// Berhasil walau haknya tidak dimiliki; kode galatnya yang membedakan (ERROR_NOT_ALL_ASSIGNED).
	r, _, err := procAturHak.Call(uintptr(t), 0, uintptr(unsafe.Pointer(&hak)), 0, 0, 0)
	if e, ok := err.(syscall.Errno); r == 0 || ok && e != 0 {
		return fmt.Errorf("perlu Run as administrator (%w)", err)
	}
	return nil
}

// AuditBerkas membaca kebijakan audit "File System" yang berlaku.
func AuditBerkas() (uint32, error) { return bacaAudit(&guidSistemBerks) }

// AuditLogin membaca kebijakan audit "Logon" yang berlaku.
func AuditLogin() (uint32, error) { return bacaAudit(&guidLogin) }

func bacaAudit(sub *syscall.GUID) (uint32, error) {
	if err := nyalakanHak("SeSecurityPrivilege"); err != nil {
		return 0, err
	}
	var p *infoAudit
	r, _, err := procTanyaAudit.Call(uintptr(unsafe.Pointer(sub)), 1, uintptr(unsafe.Pointer(&p)))
	if err := galatWin(r&0xff, err); err != nil {
		return 0, err
	}
	defer procBebasAudit.Call(uintptr(unsafe.Pointer(p)))
	return p.Isi, nil
}

// AturAudit menetapkan kebijakan audit "File System".
func AturAudit(isi uint32) error { return tulisAudit(guidSistemBerks, isi) }

// AturAuditLogin menetapkan kebijakan audit "Logon".
func AturAuditLogin(isi uint32) error { return tulisAudit(guidLogin, isi) }

func tulisAudit(sub syscall.GUID, isi uint32) error {
	if err := nyalakanHak("SeSecurityPrivilege"); err != nil {
		return err
	}
	isi &^= auditKosong
	kini, err := bacaAudit(&sub)
	if err != nil {
		return err
	}
	tulis := func(n uint32) error {
		a := infoAudit{Sub: sub, Isi: n}
		r, _, err := procAturAudit.Call(uintptr(unsafe.Pointer(&a)), 1)
		return galatWin(r&0xff, err)
	}
	// Windows hanya menambahkan jenis yang disebut; untuk menguranginya, kosongkan dulu.
	if isi == 0 || kini&^auditKosong&^isi != 0 {
		if err := tulis(auditKosong); err != nil || isi == 0 {
			return err
		}
	}
	return tulis(isi)
}

// TandaiLacak meminta Windows mencatat siapa pun yang menulis, menghapus, atau mengganti nama berkas ini.
func TandaiLacak(j string) error {
	if err := nyalakanHak("SeSecurityPrivilege"); err != nil {
		return err
	}
	s, _ := syscall.UTF16PtrFromString("S:(AU;SA;0x10006;;;WD)")
	var sd uintptr
	if r, _, err := procSDDL.Call(uintptr(unsafe.Pointer(s)), 1, uintptr(unsafe.Pointer(&sd)), 0); r == 0 {
		return err
	}
	defer syscall.LocalFree(syscall.Handle(sd))
	p, err := syscall.UTF16PtrFromString(j)
	if err != nil {
		return err
	}
	r, _, err := procAturBerkas.Call(uintptr(unsafe.Pointer(p)), 8, sd) // SACL_SECURITY_INFORMATION
	return galatWin(r, err)
}

// JejakUmpan membaca perubahan pada berkas-berkas itu dari log Security.
func JejakUmpan(berkas []string, sejak time.Time) ([]JejakTulis, error) {
	ms := max(time.Since(sejak).Milliseconds(), 1000)
	out, err := keluaran("wevtutil", "qe", "Security", "/rd:true", "/c:3000", "/f:xml", "/uni:true",
		fmt.Sprintf("/q:*[System[(EventID=4663) and TimeCreated[timediff(@SystemTime) <= %d]]]", ms))
	if err != nil {
		return nil, fmt.Errorf("log Security tidak bisa dibaca: %w", err)
	}
	return BacaJejak(out, func(b string) bool { return samaBerkas(b, berkas) }), nil
}

// LoginGagal membaca percobaan login lewat jaringan yang ditolak Windows (event 4625).
func LoginGagal(lama time.Duration) ([]GagalLogin, error) {
	out, err := keluaran("wevtutil", "qe", "Security", "/rd:true", "/c:3000", "/f:xml", "/uni:true",
		fmt.Sprintf("/q:*[System[(EventID=4625) and TimeCreated[timediff(@SystemTime) <= %d]]]", lama.Milliseconds()))
	if err != nil {
		return nil, fmt.Errorf("log Security tidak bisa dibaca: %w", err)
	}
	return BacaLoginGagal(out), nil
}

const hakProses = 0x1 | 0x800 | 0x1000 | 0x100000 // TERMINATE | SUSPEND_RESUME | QUERY_LIMITED | SYNCHRONIZE

// bukaProses membuka proses dan memastikan itu proses yang dimaksud, bukan proses lain yang memakai ulang PID-nya.
// mulai 0 = belum diketahui; proses cukup harus sudah berjalan pada waktu sebelum.
func bukaProses(pid int, jalur string, mulai int64, sebelum time.Time) (syscall.Handle, int64, error) {
	nyalakanHak("SeDebugPrivilege") // proses milik akun lain; tanpa hak ini proses biasa tetap bisa dibuka
	h, err := syscall.OpenProcess(hakProses, false, uint32(pid))
	if err != nil {
		if err == syscall.Errno(87) { // ERROR_INVALID_PARAMETER: PID tidak ada
			return 0, 0, ErrProsesBerakhir
		}
		return 0, 0, err
	}
	tolak := func(err error) (syscall.Handle, int64, error) { syscall.CloseHandle(h); return 0, 0, err }
	if s, _ := syscall.WaitForSingleObject(h, 0); s == 0 {
		return tolak(ErrProsesBerakhir)
	}
	b := make([]uint16, 32768)
	n := uint32(len(b))
	if r, _, err := procNamaProses.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return tolak(err)
	}
	asli := syscall.UTF16ToString(b[:n])
	var c, x, k, u syscall.Filetime
	if err := syscall.GetProcessTimes(h, &c, &x, &k, &u); err != nil {
		return tolak(err)
	}
	lahir := c.Nanoseconds()
	if !strings.EqualFold(namaBerkas(asli), namaBerkas(jalur)) || mulai != 0 && mulai != lahir ||
		!sebelum.IsZero() && lahir > sebelum.Add(time.Second).UnixNano() {
		return tolak(ErrProsesBerakhir)
	}
	if ProsesInti(pid, asli) {
		return tolak(errors.New("proses inti Windows tidak boleh dihentikan"))
	}
	return h, lahir, nil
}

// BekukanProses menghentikan sementara semua thread proses. Hasilnya waktu lahir proses, penanda untuk langkah berikutnya.
func BekukanProses(pid int, jalur string, sebelum time.Time) (int64, error) {
	h, lahir, err := bukaProses(pid, jalur, 0, sebelum)
	if err != nil {
		return 0, err
	}
	defer syscall.CloseHandle(h)
	if r, _, _ := procBekukan.Call(uintptr(h)); int32(r) < 0 {
		return lahir, fmt.Errorf("NTSTATUS 0x%x", uint32(r))
	}
	return lahir, nil
}

// LanjutkanProses menjalankan lagi proses yang dibekukan.
func LanjutkanProses(pid int, jalur string, mulai int64) error {
	h, _, err := bukaProses(pid, jalur, mulai, time.Time{})
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)
	if r, _, _ := procLanjutkan.Call(uintptr(h)); int32(r) < 0 {
		return fmt.Errorf("NTSTATUS 0x%x", uint32(r))
	}
	return nil
}

func kritis(h syscall.Handle) bool {
	var k int32
	return procKritis.Find() == nil && func() bool { r, _, _ := procKritis.Call(uintptr(h), uintptr(unsafe.Pointer(&k))); return r != 0 }() && k != 0
}

// lepasKritis mencabut tanda "kritis" yang dipasang malware agar Windows bluescreen saat prosesnya dimatikan.
// Proses inti Windows tidak pernah sampai ke sini (ditolak bukaProses).
func lepasKritis(pid int, h syscall.Handle) error {
	if !kritis(h) {
		return nil
	}
	x, err := syscall.OpenProcess(0x200, false, uint32(pid)) // PROCESS_SET_INFORMATION; h masih terbuka, jadi PID-nya tidak bisa dipakai ulang
	if err != nil {
		return ErrProsesKritis
	}
	defer syscall.CloseHandle(x)
	var mati uint32
	procAturProses.Call(uintptr(x), 29, uintptr(unsafe.Pointer(&mati)), 4) // ProcessBreakOnTermination
	if kritis(h) {
		return ErrProsesKritis
	}
	return nil
}

// HapusSaatNyala meminta Windows menghapus berkas saat komputer dinyalakan ulang. Butuh Administrator.
func HapusSaatNyala(j string) error {
	p, err := syscall.UTF16PtrFromString(j)
	if err != nil {
		return err
	}
	r, _, err := procPindah.Call(uintptr(unsafe.Pointer(p)), 0, 4) // MOVEFILE_DELAY_UNTIL_REBOOT
	return galatWin(r, err)
}

// MatikanProses mengakhiri proses dan menunggu sampai benar-benar berhenti.
func MatikanProses(pid int, jalur string, mulai int64) error {
	h, _, err := bukaProses(pid, jalur, mulai, time.Time{})
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)
	if err := lepasKritis(pid, h); err != nil {
		return err
	}
	if err := syscall.TerminateProcess(h, 1); err != nil {
		return err
	}
	if s, _ := syscall.WaitForSingleObject(h, 5000); s != 0 {
		return errors.New("proses belum berhenti")
	}
	return nil
}
