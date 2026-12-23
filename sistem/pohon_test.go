package sistem

import (
	"fmt"
	"os"
	"testing"
)

func TestPohonProses(t *testing.T) {
	t.Setenv("SystemRoot", `C:\Windows`)
	v := `C:\Users\u\virus.exe`
	semua := []Proses{
		{PID: 4}, {PID: 10, Jalur: `C:\Windows\explorer.exe`, Mulai: 1},
		{PID: 20, Induk: 10, Jalur: v, Mulai: 10},
		{PID: 21, Induk: 20, Jalur: `C:\Windows\System32\cmd.exe`, Mulai: 11},
		{PID: 22, Induk: 21, Jalur: `C:\x\anak.exe`, Mulai: 12},
		{PID: 23, Induk: 20, Jalur: `C:\lama\tua.exe`, Mulai: 5},            // induk aslinya sudah tiada, PID dipakai ulang
		{PID: 24, Induk: 20, Jalur: `C:\Windows\explorer.exe`, Mulai: 13},   // proses inti
		{PID: 25, Induk: 24, Jalur: `C:\x\milik-pengguna.exe`, Mulai: 14},   // jangan menembus explorer
		{PID: os.Getpid(), Induk: 20, Jalur: `C:\av\uji.exe`, Mulai: 15},    // aplikasi ini
		{PID: 27, Induk: 20, Jalur: `C:\AV\HanyaJasaAV.exe`, Mulai: 16},     // salinan lain aplikasi ini
		{PID: 30, Induk: 10, Jalur: `c:\users\U\VIRUS.exe`, Mulai: 20},      // huruf besar/kecil
		{PID: 31, Induk: 10, Jalur: `C:\Users\u\lain\virus.exe`, Mulai: 21}, // nama sama, berkas lain
	}
	f := func(anak bool) (s string) {
		for _, p := range PohonProses(semua, v, anak, `C:\av\hanyajasaav.exe`) {
			s += fmt.Sprint(p.PID, p.Anak, " ")
		}
		return
	}
	if s := f(false); s != "20 false 30 false " {
		t.Error(s)
	}
	if s := f(true); s != "20 false 30 false 21 true 22 true " {
		t.Error(s)
	}
	if d := PohonProses(semua, `C:\Windows\explorer.exe`, true, ""); len(d) != 0 {
		t.Error("proses inti ikut:", d)
	}
	if MilikWindows(`C:\Windows\Temp\svchost.exe`) || !MilikWindows(`C:\Windows\System32\cmd.exe`) ||
		!MilikWindows(`\\?\C:\WINDOWS\explorer.exe`) || MilikWindows(`C:\Windows.old\a.exe`) {
		t.Error("MilikWindows")
	}
}
