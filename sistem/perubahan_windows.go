//go:build windows

package sistem

import (
	"context"
	"errors"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	procBuatPeristiwa = kernel32.NewProc("CreateEventW")
	procHasilTumpang  = kernel32.NewProc("GetOverlappedResult")
)

// PantauPerubahan memanggil lapor untuk setiap berkas yang dibuat, diubah, atau dipindahkan ke dalam folder dan
// subfoldernya, sampai ctx dibatalkan (hasilnya nil) atau foldernya tidak bisa dipantau lagi. siap dipanggil sekali
// saat pemantauan sudah berlaku. Jalur kosong berarti ada perubahan yang terlewat: folder perlu dipotret ulang.
func PantauPerubahan(ctx context.Context, folder string, siap func(), lapor func(jalur string, baru bool)) error {
	j, err := syscall.UTF16PtrFromString(folder)
	if err != nil {
		return err
	}
	// semua share diizinkan agar folder tetap bisa dihapus atau diganti nama
	h, err := syscall.CreateFile(j, syscall.FILE_LIST_DIRECTORY, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)
	e, _, err := procBuatPeristiwa.Call(0, 1, 0, 0)
	if e == 0 {
		return err
	}
	defer syscall.CloseHandle(syscall.Handle(e))

	const saring = syscall.FILE_NOTIFY_CHANGE_FILE_NAME | syscall.FILE_NOTIFY_CHANGE_DIR_NAME | syscall.FILE_NOTIFY_CHANGE_SIZE | syscall.FILE_NOTIFY_CHANGE_LAST_WRITE
	buf := make([]uint32, 16<<10) // 64 KB, batas untuk folder jaringan; uint32 agar rata
	for {
		ov := &syscall.Overlapped{HEvent: syscall.Handle(e)}
		if err := syscall.ReadDirectoryChanges(h, (*byte)(unsafe.Pointer(&buf[0])), uint32(len(buf)*4), true, saring, nil, ov, 0); err != nil {
			return err
		}
		if siap != nil {
			siap()
			siap = nil
		}
		for {
			s, err := syscall.WaitForSingleObject(syscall.Handle(e), 250)
			if s == syscall.WAIT_OBJECT_0 {
				break
			}
			if ctx.Err() != nil || s != syscall.WAIT_TIMEOUT {
				// penampung baru boleh dilepas setelah Windows selesai memakainya
				syscall.CancelIoEx(h, ov)
				var n uint32
				procHasilTumpang.Call(uintptr(h), uintptr(unsafe.Pointer(ov)), uintptr(unsafe.Pointer(&n)), 1)
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
		}
		var n uint32
		r, _, err := procHasilTumpang.Call(uintptr(h), uintptr(unsafe.Pointer(ov)), uintptr(unsafe.Pointer(&n)), 0)
		if r == 0 {
			if errors.Is(err, syscall.Errno(1022)) { // ERROR_NOTIFY_ENUM_DIR
				lapor("", false)
				continue
			}
			return err
		}
		if n == 0 { // terlalu banyak perubahan sekaligus
			lapor("", false)
			continue
		}
		b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), n)
		for {
			const kepala = 12
			if len(b) < kepala {
				break
			}
			i := (*syscall.FileNotifyInformation)(unsafe.Pointer(&b[0]))
			if uint64(kepala)+uint64(i.FileNameLength) > uint64(len(b)) {
				break
			}
			nama := syscall.UTF16ToString(unsafe.Slice(&i.FileName, i.FileNameLength/2))
			switch i.Action {
			case syscall.FILE_ACTION_ADDED, syscall.FILE_ACTION_RENAMED_NEW_NAME:
				lapor(filepath.Clean(folder)+`\`+nama, true)
			case syscall.FILE_ACTION_MODIFIED:
				lapor(filepath.Clean(folder)+`\`+nama, false)
			}
			if i.NextEntryOffset == 0 || uint64(i.NextEntryOffset) >= uint64(len(b)) {
				break
			}
			b = b[i.NextEntryOffset:]
		}
	}
}

// SedangDitulis bernilai benar selama ada program yang membuka berkas itu untuk ditulis.
func SedangDitulis(jalur string) bool {
	j, err := syscall.UTF16PtrFromString(jalur)
	if err != nil {
		return false
	}
	h, err := syscall.CreateFile(j, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return errors.Is(err, syscall.Errno(32)) // ERROR_SHARING_VIOLATION
	}
	syscall.CloseHandle(h)
	return false
}
