package sistem

import (
	"html"
	"strconv"
	"strings"
)

// NamaTugas adalah tugas Task Scheduler yang menyalakan aplikasi terpasang dengan hak admin.
const NamaTugas = "HanyaJasa Antivirus"

// XMLTugas menyusun definisi tugas. Tugas tetap ada walau autostart mati (nyala=false) karena
// juga dipakai membuka aplikasi dengan hak admin tanpa pertanyaan UAC. IgnoreNew = satu proses.
func XMLTugas(exe, pengguna string, nyala bool) string {
	e := html.EscapeString
	return strings.Join([]string{`<?xml version="1.0" encoding="UTF-16"?>`,
		`<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">`,
		`<RegistrationInfo><Description>Menyalakan perlindungan HanyaJasa Antivirus saat login.</Description></RegistrationInfo>`,
		`<Triggers><LogonTrigger><Enabled>` + strconv.FormatBool(nyala) + `</Enabled><UserId>` + e(pengguna) + `</UserId></LogonTrigger></Triggers>`,
		`<Principals><Principal id="Author"><UserId>` + e(pengguna) + `</UserId><LogonType>InteractiveToken</LogonType><RunLevel>HighestAvailable</RunLevel></Principal></Principals>`,
		`<Settings><MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy><DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>`,
		`<StopIfGoingOnBatteries>false</StopIfGoingOnBatteries><AllowStartOnDemand>true</AllowStartOnDemand><Enabled>true</Enabled>`,
		`<ExecutionTimeLimit>PT0S</ExecutionTimeLimit><Priority>6</Priority></Settings>`,
		`<Actions Context="Author"><Exec><Command>` + e(exe) + `</Command><Arguments>latar</Arguments></Exec></Actions>`,
		`</Task>`}, "\r\n")
}
