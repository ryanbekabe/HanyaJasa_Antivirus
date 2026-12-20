package sistem

import (
	"os"
	"testing"
)

func TestRegDanJalur(t *testing.T) {
	out := "\r\nHKEY_CURRENT_USER\\Software\\Microsoft\\Windows\\CurrentVersion\\Run\r\n" +
		"    OneDrive    REG_SZ    \"C:\\Users\\a\\AppData\\Local\\Microsoft\\OneDrive\\OneDrive.exe\" /background\r\n" +
		"    Updater    REG_EXPAND_SZ    %TEMPX%\\upd.exe -silent\r\n" +
		"    Jahat    REG_SZ    wscript.exe //B C:\\Users\\a\\AppData\\Roaming\\x.vbs\r\n\r\n"
	e := BacaRegQuery(`HKCU\Run`, out)
	if len(e) != 3 || e[0].Nama != "OneDrive" || e[0].Program != `C:\Users\a\AppData\Local\Microsoft\OneDrive\OneDrive.exe` {
		t.Fatalf("%+v", e)
	}
	os.Setenv("TEMPX", `C:\Tmp`)
	if p := JalurProgram(e[1].Perintah); p != `C:\Tmp\upd.exe` {
		t.Fatal(p)
	}
	if p := JalurProgram(e[2].Perintah); p != "wscript.exe" {
		t.Fatal(p)
	}
	if p := JalurProgram(`C:\Program Files\App Saya\app.exe --x`); p != `C:\Program Files\App Saya\app.exe` {
		t.Fatal(p)
	}
}
