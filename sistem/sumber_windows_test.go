//go:build windows

package sistem

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Memasang pemicu sungguhan (Run, Service, Task Scheduler, folder Startup) lalu mencarinya.
func TestCariSumberWindows(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("mengubah registri & service; hanya dijalankan di GitHub Actions")
	}
	for _, akhir := range []string{"", "ПускД日本ꦲ"} {
		t.Run("nama"+akhir, func(t *testing.T) {
			ujiCariSumber(t, fmt.Sprintf("hjavuji%d%s", os.Getpid(), akhir), "Aplikasi Uji"+akhir)
		})
	}
}

// buatPintasan membuat .lnk sungguhan lewat Shell.Application (WScript.Shell merusak Unicode).
func buatPintasan(t *testing.T, nama, tujuan, argumen string) string {
	t.Helper()
	d := folderStartup()[0]
	os.MkdirAll(d, 0o755)
	sementara := filepath.Join(d, fmt.Sprintf("hjavtmp%d.lnk", os.Getpid()))
	c := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", `$ErrorActionPreference='Stop';`+
		`$s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:HJ_L);$s.TargetPath=$env:SystemRoot+'\notepad.exe';$s.Save();`+
		`$i=(New-Object -ComObject Shell.Application).NameSpace((Split-Path $env:HJ_L)).ParseName((Split-Path -Leaf $env:HJ_L));`+
		`$l=$i.GetLink;$l.Path=$env:HJ_T;$l.Arguments=$env:HJ_A;$l.Save()`)
	c.Env = append(os.Environ(), "HJ_L="+sementara, "HJ_T="+tujuan, "HJ_A="+argumen)
	if o, err := c.CombinedOutput(); err != nil {
		t.Fatalf("buat pintasan: %v %s", err, o)
	}
	j := filepath.Join(d, nama)
	if err := os.Rename(sementara, j); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(j) })
	return j
}

func ujiCariSumber(t *testing.T, nama, folder string) {
	d := filepath.Join(os.Getenv("LOCALAPPDATA"), "HanyaJasaUji", folder, "1.2.3")
	os.MkdirAll(d, 0o755)
	exe := filepath.Join(d, nama+".exe")
	cmd, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "ping.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, cmd, 0o755); err != nil {
		t.Fatal(err)
	}
	jalan := func(n string, a ...string) {
		t.Helper()
		if o, err := exec.Command(n, a...).CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v %s", n, a, err, o)
		}
	}
	run := `HKCU\` + cv + `\Run`
	jalan("reg", "add", run, "/v", nama, "/t", "REG_SZ", "/d", `"`+exe+`" -x`, "/f")
	t.Cleanup(func() { exec.Command("reg", "delete", run, "/v", nama, "/f").Run() })
	jalan("sc", "create", nama, "binPath=", exe, "start=", "auto")
	t.Cleanup(func() { exec.Command("sc", "delete", nama).Run() })
	jalan("schtasks", "/create", "/tn", nama, "/tr", filepath.Join(d, "peluncur.exe"), "/sc", "ONLOGON", "/f")
	t.Cleanup(func() { exec.Command("schtasks", "/delete", "/tn", nama, "/f").Run() })
	lnk := filepath.Join(FolderPenting()[4], nama+".cmd")
	os.MkdirAll(filepath.Dir(lnk), 0o755)
	os.WriteFile(lnk, []byte("start \"\" \""+exe+"\"\r\n"), 0o644)
	t.Cleanup(func() { os.Remove(lnk) })
	pintas := buatPintasan(t, nama+"p.lnk", exe, "-n 1 日本")
	p := exec.Command(exe, "-n", "120", "127.0.0.1")
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Process.Kill(); p.Wait() })

	cari := func() map[string]Temuan {
		h, err := CariSumber(exe)
		if err != nil || len(h.Galat) > 0 {
			t.Fatalf("%v %v", err, h.Galat)
		}
		if len(h.Proses) != 1 || h.Proses[0].PID != p.Process.Pid || len(h.Proses[0].Rantai) == 0 {
			t.Errorf("proses: %+v", h.Proses)
		}
		o := map[string]Temuan{}
		for _, x := range h.Temuan {
			t.Logf("%+v", x)
			if x.Pintasan != "" {
				o["pintasan"] = x
			} else {
				o[x.Jenis] = x
			}
		}
		return o
	}
	o := cari()
	for _, j := range []string{JenisRegistri, JenisService, JenisTugas, JenisFolder, "pintasan"} {
		if x, ada := o[j]; !ada || !x.Aktif || !x.Bisa || x.Persis == (j == JenisTugas) {
			t.Errorf("%s: ada=%v %+v", j, ada, x)
		}
	}
	skrip := nama + "skrip"
	bat := `C:\UjiSkrip\` + folder + `\service.bat` // di luar folder aplikasi agar tidak ikut terjaring cari()
	jalan("schtasks", "/create", "/tn", skrip, "/tr", "powershell.exe '"+bat+"'", "/sc", "ONLOGON", "/f")
	t.Cleanup(func() { exec.Command("schtasks", "/delete", "/tn", skrip, "/f").Run() })
	daftar, galat := DaftarOtomatis()
	if len(galat) > 0 {
		t.Error(galat)
	}
	ada := map[string]bool{}
	pintasAda := false
	for _, x := range daftar {
		if x.Nama == nama+"p.lnk" {
			if p, _ := ProgramDituju(x.Perintah); !strings.EqualFold(p, exe) || x.Pintasan != pintas || !strings.HasSuffix(x.Perintah, "-n 1 日本") {
				t.Errorf("tujuan pintasan: %+v", x)
			}
			if p := TujuanStartup(pintas); !strings.EqualFold(p, exe) {
				t.Errorf("TujuanStartup %q", p)
			}
			pintasAda = true
			continue
		}
		if strings.Contains(x.Nama, nama) {
			ada[x.Jenis+x.Nama] = x.Aktif && x.Bisa
			if x.Jenis == JenisRegistri || x.Jenis == JenisService {
				if p, _ := ProgramDituju(x.Perintah); !strings.EqualFold(p, exe) {
					t.Errorf("%s: jalur program rusak: %q, mau %q", x.Jenis, p, exe)
				} else if _, err := os.Stat(p); err != nil {
					t.Error(err)
				}
			}
		}
		if p, s := ProgramDituju(x.Perintah); strings.Contains(x.Nama, skrip) && (!s || !strings.EqualFold(p, bat)) {
			t.Errorf("tujuan skrip salah: %q %v", p, s)
		}
	}
	if !pintasAda {
		t.Error("pintasan tidak ada di daftar otomatis")
	}
	for _, k := range []string{JenisRegistri + nama, JenisService + nama, JenisTugas + `\` + nama, JenisTugas + `\` + skrip, JenisFolder + nama + ".cmd"} {
		if !ada[k] {
			t.Errorf("%s tidak ada di daftar otomatis: %v", k, ada)
		}
	}
	for _, x := range o {
		if _, err := MatikanSumber(x); err != nil {
			t.Errorf("matikan %s: %v", x.Jenis, err)
		}
	}
	o = cari()
	if _, ada := o[JenisRegistri]; ada {
		t.Error("Run masih ada")
	}
	if _, ada := o["pintasan"]; ada {
		t.Error("pintasan masih ada")
	}
	if _, ada := o[JenisFolder]; ada {
		t.Error("folder Startup masih ada")
	}
	if o[JenisService].Aktif || o[JenisTugas].Aktif {
		t.Errorf("masih aktif: %+v", o)
	}
}
