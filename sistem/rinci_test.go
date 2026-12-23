package sistem

import (
	"fmt"
	"testing"
)

func TestSusunPohon(t *testing.T) {
	d := []ProsesRinci{
		{PID: 9640, Induk: 10316, Nama: "pythonw.exe", Mulai: 40},
		{PID: 22996, Induk: 777, Nama: "powershell.exe", Mulai: 10}, // induknya sudah berakhir
		{PID: 10316, Induk: 22996, Nama: "cmd.exe", Mulai: 30},
		{PID: 21888, Induk: 22996, Nama: "conhost.exe", Mulai: 11},
		{PID: 50, Induk: 9640, Nama: "tua.exe", Mulai: 5}, // PID induk dipakai ulang
		{PID: 4, Induk: 0, Nama: "System"},
		{PID: 60, Induk: 61}, {PID: 61, Induk: 60}, // melingkar, waktu tidak terbaca
	}
	s := ""
	for _, p := range SusunPohon(d) {
		s += fmt.Sprint(p.PID, ":", p.Dalam, " ")
	}
	if s != "4:0 50:0 22996:0 21888:1 10316:1 9640:2 60:0 61:1 " {
		t.Error(s)
	}
}
