package sistem

import "testing"

func TestProgramDituju(t *testing.T) {
	for _, k := range []struct {
		cmd, mau string
		skrip    bool
	}{
		{`C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe C:\Users\a\AppData\Local\Programs\Python\Python312\service.bat`, `C:\Users\a\AppData\Local\Programs\Python\Python312\service.bat`, true},
		{`"C:\Program Files\Python312\pythonw.exe" "D:\Skrip Saya\a.py" --x`, `D:\Skrip Saya\a.py`, true},
		{`cmd.exe /c start "" "C:\x\y.exe"`, `C:\x\y.exe`, true},
		{`powershell -enc AAAA`, `powershell`, true},
		{`"C:\Program Files\App\app.exe" C:\data\x.bat`, `C:\Program Files\App\app.exe`, false},
	} {
		if p, s := ProgramDituju(k.cmd); p != k.mau || s != k.skrip {
			t.Errorf("%s: %q %v", k.cmd, p, s)
		}
	}
}

func TestBawaanWindows(t *testing.T) {
	for _, k := range []struct {
		nama, cmd string
		mau       bool
	}{
		{`\Microsoft\Windows\Defrag\ScheduledDefrag`, `%windir%\system32\defrag.exe -c`, true},
		{`\Microsoft\Windows\Bluetooth\X`, `BthUdTask.exe $(Arg0)`, true},
		{`\Microsoft\Windows\Palsu`, `C:\Users\a\jahat.exe`, false},
		{`\Microsoft\Windows\Palsu2`, `C:\Windows\System32\cmd.exe /c C:\a.bat`, false},
		{`\ServicePython`, `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe x`, false},
		{`\WpsExternal_msi_startup`, jalurWPS + ` /wpscloudlaunch`, false},
	} {
		if tugasWindows(TugasJadwal{Nama: k.nama, Perintah: k.cmd}) != k.mau {
			t.Errorf("%s", k.nama)
		}
	}
	for cmd, mau := range map[string]bool{
		`%SystemRoot%\system32\svchost.exe -k netsvcs`: true,
		`\SystemRoot\System32\drivers\x.sys`:           true,
		`"C:\Windows\System32\lsass.exe"`:              true,
		`C:\Windows\Temp\x.exe`:                        false,
		`C:\Windows\System32\cmd.exe /c x`:             false,
		`"C:\Program Files\Tailscale\tailscaled.exe"`:  false,
	} {
		if serviceWindows(cmd) != mau {
			t.Errorf("%s", cmd)
		}
	}
	if x := temuanTugas(TugasJadwal{Nama: `\Def`, Perintah: `C:\ProgramData\Microsoft\Windows Defender\x\MpCmdRun.exe`, Aktif: true}); x.Bisa {
		t.Error("Defender bisa dimatikan")
	}
}
