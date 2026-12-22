package sistem

import (
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// VersiOS mis. "Windows 11 24H2 (build 26100) x64": cukup untuk tahu OS mana yang terdampak,
// tanpa edisi, nama komputer, atau pengenal lain.
func VersiOS() string {
	nilai := map[string]string{}
	d, _ := regBaca(`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion`)
	for _, v := range d {
		nilai[v.Nama] = v.Data
	}
	ars := os.Getenv("PROCESSOR_ARCHITEW6432") // terisi bila aplikasi 32-bit berjalan di Windows 64-bit
	if ars == "" {
		ars = os.Getenv("PROCESSOR_ARCHITECTURE")
	}
	return namaOS(nilai, ars)
}

var polaWindows = regexp.MustCompile(`^Windows (Server \d+( R2)?|\d+(\.\d+)?)`)

func namaOS(nilai map[string]string, ars string) string {
	n := polaWindows.FindString(nilai["ProductName"])
	if n == "" && nilai["CurrentBuildNumber"] == "" {
		return runtime.GOOS + " " + runtime.GOARCH
	}
	if n == "" {
		n = "Windows"
	}
	build, _ := strconv.Atoi(nilai["CurrentBuildNumber"])
	if n == "Windows 10" && build >= 22000 { // registri Windows 11 tetap bertuliskan "Windows 10"
		n = "Windows 11"
	}
	rilis := nilai["DisplayVersion"]
	if rilis == "" {
		rilis = nilai["ReleaseId"]
	}
	if rilis != "" {
		n += " " + rilis
	}
	if build > 0 {
		n += " (build " + strconv.Itoa(build) + ")"
	}
	if a := map[string]string{"AMD64": "x64", "ARM64": "ARM64", "X86": "x86"}[strings.ToUpper(ars)]; a != "" {
		n += " " + a
	}
	return n
}
