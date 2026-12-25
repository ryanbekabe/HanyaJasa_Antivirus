//go:build !windows

package sistem

import (
	"fmt"
	"os"
	"os/exec"
)

// Perintah membuat proses anak.
func Perintah(nama string, arg ...string) *exec.Cmd { return exec.Command(nama, arg...) }

// Admin mengembalikan true bila berjalan sebagai root.
func Admin() bool { return os.Geteuid() == 0 }

// FolderPintasan hanya dipakai di Windows.
var FolderPintasan string

// BukaURL membuka alamat di peramban (bila ada).
func BukaURL(u string) error { return exec.Command("xdg-open", u).Start() }

// Peringatan menulis peringatan ke stderr (di Windows muncul kotak pesan).
func Peringatan(judul, pesan string) {
	if Kabarkan != nil {
		Kabarkan(judul, pesan, true, true)
		return
	}
	fmt.Fprintln(os.Stderr, "["+judul+"]", pesan)
}
