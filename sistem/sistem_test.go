package sistem

import (
	"os"
	"testing"
)

func TestRegDanJalur(t *testing.T) {
	os.Setenv("TEMPX", `C:\Tmp`)
	for cmd, mau := range map[string]string{
		`"C:\Users\a\AppData\Local\Microsoft\OneDrive\OneDrive.exe" /background`: `C:\Users\a\AppData\Local\Microsoft\OneDrive\OneDrive.exe`,
		`%TEMPX%\upd.exe -silent`:             `C:\Tmp\upd.exe`,
		`wscript.exe //B C:\Users\a\x.vbs`:    "wscript.exe",
		`C:\Users\Иван Петров\アプリ\起動.exe --x`: `C:\Users\Иван Петров\アプリ\起動.exe`,
	} {
		if p := JalurProgram(cmd); p != mau {
			t.Errorf("%s: %s", cmd, p)
		}
	}
	if p := JalurProgram(`C:\Program Files\App Saya\app.exe --x`); p != `C:\Program Files\App Saya\app.exe` {
		t.Fatal(p)
	}
}
