// Paket sistem membungkus fungsi Windows: proses tanpa jendela, hak admin,
// folder penting, program startup, dan autostart.
package sistem

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// FolderPenting mengembalikan folder yang paling sering menjadi pintu masuk malware.
func FolderPenting() []string {
	var f []string
	for _, home := range rumah() {
		f = append(f, filepath.Join(home, "Downloads"), filepath.Join(home, "Desktop"), filepath.Join(home, "Documents"))
		if SemuaPengguna {
			f = append(f, filepath.Join(home, `AppData\Local\Temp`))
		}
	}
	return append(append(f, os.TempDir()), folderStartup()...)
}

// FolderCepat adalah target pemindaian cepat.
func FolderCepat() []string {
	f := FolderPenting()
	for _, p := range FolderPindahan() {
		if n := filepath.Base(p.Asal); n != "Pictures" {
			f = append(f, p.Kini)
		}
	}
	if SemuaPengguna {
		for _, h := range rumah() { // folder Temp sudah termasuk di atas
			f = append(f, filepath.Join(h, `AppData\Roaming`))
		}
	} else if runtime.GOOS == "windows" {
		if a := os.Getenv("APPDATA"); a != "" {
			f = append(f, a)
		}
		if a := os.Getenv("LOCALAPPDATA"); a != "" {
			f = append(f, filepath.Join(a, "Temp"))
		}
	}
	return f
}

// SemuaDrive mengembalikan drive yang ada (Windows) atau "/" (lainnya).
func SemuaDrive() []string {
	if runtime.GOOS != "windows" {
		return []string{"/"}
	}
	var d []string
	for c := 'C'; c <= 'Z'; c++ {
		p := string(c) + `:\`
		if _, err := os.Stat(p); err == nil {
			d = append(d, p)
		}
	}
	return d
}

var rePersen = regexp.MustCompile(`%([A-Za-z0-9_()]+)%`)

// LuaskanEnv mengganti %VARIABEL% gaya Windows.
func LuaskanEnv(s string) string {
	return rePersen.ReplaceAllStringFunc(s, func(m string) string {
		if v := os.Getenv(m[1 : len(m)-1]); v != "" {
			return v
		}
		return m
	})
}

var reExe = regexp.MustCompile(`(?i)^(.+?\.(exe|com|bat|cmd|vbs|vbe|js|jse|wsf|hta|ps1|scr|dll|lnk))(\s|,|$)`)

// JalurProgram mengambil jalur program dari sebuah baris perintah startup.
func JalurProgram(cmd string) string {
	cmd = strings.TrimSpace(LuaskanEnv(cmd))
	if strings.HasPrefix(cmd, `"`) {
		if i := strings.Index(cmd[1:], `"`); i >= 0 {
			return cmd[1 : i+1]
		}
		return strings.Trim(cmd, `"`)
	}
	if m := reExe.FindStringSubmatch(cmd); m != nil {
		return m[1]
	}
	if i := strings.IndexByte(cmd, ' '); i > 0 {
		return cmd[:i]
	}
	return cmd
}
