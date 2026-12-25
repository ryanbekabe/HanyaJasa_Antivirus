//go:build windows

package sistem

import (
	"io/fs"
	"syscall"
)

// HanyaDiAwan bernilai benar bila isi berkas belum ada di komputer ini (OneDrive "Tersedia saat online"): membacanya
// akan mengunduhnya. Atribut OFFLINE sengaja tidak dipakai karena bisa dipasang program apa pun pada dirinya sendiri.
func HanyaDiAwan(i fs.FileInfo) bool {
	const saatDibuka, saatDibaca = 0x40000, 0x400000 // FILE_ATTRIBUTE_RECALL_ON_OPEN, FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS
	a, ok := i.Sys().(*syscall.Win32FileAttributeData)
	return ok && a.FileAttributes&(saatDibuka|saatDibaca) != 0
}
