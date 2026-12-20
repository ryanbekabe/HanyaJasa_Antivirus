package sistem

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Kunci registri program yang otomatis berjalan saat Windows menyala.
var KunciRun = []string{
	`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`,
	`HKCU\Software\Microsoft\Windows\CurrentVersion\RunOnce`,
	`HKLM\Software\Microsoft\Windows\CurrentVersion\Run`,
	`HKLM\Software\Microsoft\Windows\CurrentVersion\RunOnce`,
	`HKLM\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`,
}

// EntriStartup adalah satu program startup.
type EntriStartup struct {
	Sumber   string `json:"sumber"` // kunci registri atau folder
	Nama     string `json:"nama"`
	Perintah string `json:"perintah"`
	Program  string `json:"program"`
}

// BacaRegQuery mengurai keluaran "reg query <kunci>".
func BacaRegQuery(kunci, out string) []EntriStartup {
	var e []EntriStartup
	for _, b := range strings.Split(out, "\n") {
		b = strings.TrimRight(b, "\r")
		if !strings.HasPrefix(b, "    ") {
			continue
		}
		f := strings.SplitN(strings.TrimSpace(b), "    ", 3)
		if len(f) != 3 || !strings.HasPrefix(f[1], "REG_") {
			continue
		}
		v := strings.TrimSpace(f[2])
		e = append(e, EntriStartup{Sumber: kunci, Nama: f[0], Perintah: v, Program: JalurProgram(v)})
	}
	return e
}

// DaftarStartup mengumpulkan program startup dari registri dan folder Startup.
func DaftarStartup() []EntriStartup {
	if runtime.GOOS != "windows" {
		return nil
	}
	var semua []EntriStartup
	for _, k := range KunciRun {
		out, err := Perintah("reg", "query", k).Output()
		if err == nil {
			semua = append(semua, BacaRegQuery(k, string(out))...)
		}
	}
	for _, d := range FolderPenting()[4:] {
		m, _ := os.ReadDir(d)
		for _, x := range m {
			if x.IsDir() || strings.EqualFold(x.Name(), "desktop.ini") {
				continue
			}
			j := filepath.Join(d, x.Name())
			semua = append(semua, EntriStartup{Sumber: d, Nama: x.Name(), Perintah: j, Program: j})
		}
	}
	return semua
}

// HapusStartup mematikan satu entri startup (registri atau berkas di folder Startup).
func HapusStartup(sumber, nama string) error {
	for _, k := range KunciRun {
		if k == sumber {
			out, err := Perintah("reg", "delete", k, "/v", nama, "/f").CombinedOutput()
			if err != nil {
				return fmt.Errorf("gagal: %s", strings.TrimSpace(string(out)))
			}
			return nil
		}
	}
	for _, d := range FolderPenting()[4:] {
		if strings.EqualFold(d, sumber) && filepath.Base(nama) == nama {
			return os.Remove(filepath.Join(d, nama))
		}
	}
	return fmt.Errorf("sumber startup tidak dikenal")
}

const kunciAuto = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

// Autostart memasang/melepas HanyaJasa Antivirus agar berjalan saat login.
func Autostart(nyala bool) error {
	var c []string
	if nyala {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		c = []string{"add", kunciAuto, "/v", "HanyaJasaAV", "/t", "REG_SZ", "/d", `"` + exe + `" latar`, "/f"}
	} else {
		c = []string{"delete", kunciAuto, "/v", "HanyaJasaAV", "/f"}
	}
	out, err := Perintah("reg", c...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("reg gagal: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// AutostartAktif memeriksa apakah autostart terpasang.
func AutostartAktif() bool {
	if runtime.GOOS != "windows" {
		return false
	}
	return Perintah("reg", "query", kunciAuto, "/v", "HanyaJasaAV").Run() == nil
}
