//go:build windows

package sistem

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestTandaTanganWindows memakai program, katalog, dan sertifikat Windows sungguhan.
func TestTandaTanganWindows(t *testing.T) {
	cek := func(jalur, mau string) string {
		t.Helper()
		k, p := TandaTanganBerkas(jalur)
		t.Logf("%s: %q oleh %q", jalur, k, p)
		if k != mau {
			t.Errorf("%s: dapat %q, mau %q", jalur, k, mau)
		}
		return p
	}
	sys := filepath.Join(os.Getenv("SystemRoot"), "System32")
	if p := cek(filepath.Join(sys, "cmd.exe"), TTSah); !strings.Contains(p, "Microsoft") { // lewat katalog
		t.Errorf("penanda cmd.exe %q", p)
	}
	cek(`\\?\`+filepath.Join(sys, "cmd.exe"), TTSah) // bentuk jalur yang dipakai pemindai

	diri, _ := os.Executable()
	cek(diri, TTTanpa)
	cek(filepath.Join(t.TempDir(), "tidakada.exe"), TTTakTau)

	d := t.TempDir()
	pwsh, err := exec.LookPath("pwsh.exe")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("pwsh.exe tidak ada di mesin uji")
		}
		t.Skip("pwsh.exe tidak ada; uji tanda tangan tertanam dilewati")
	}
	if p := cek(pwsh, TTSah); !strings.Contains(p, "Microsoft") { // tertanam
		t.Errorf("penanda pwsh.exe %q", p)
	}
	isi, err := os.ReadFile(pwsh)
	if err != nil {
		t.Fatal(err)
	}
	salinan := filepath.Join(d, "utuh.exe")
	os.WriteFile(salinan, isi, 0o600)
	cek(salinan, TTSah)
	isi[len(isi)/2] ^= 0xFF
	ubah := filepath.Join(d, "diubah.exe")
	os.WriteFile(ubah, isi, 0o600)
	cek(ubah, TTRusak)

	// sertifikat buatan sendiri yang mengaku sebagai Microsoft
	palsu := filepath.Join(d, "palsu.exe")
	b, err := os.ReadFile(diri)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(palsu, b, 0o600)
	out, err := exec.Command(pwsh, "-NoProfile", "-NonInteractive", "-Command",
		`$ErrorActionPreference='Stop'; $c=New-SelfSignedCertificate -Type CodeSigningCert -Subject 'CN=Microsoft Palsu Uji' -CertStoreLocation Cert:\CurrentUser\My; `+
			`try { Set-AuthenticodeSignature -FilePath '`+palsu+`' -Certificate $c -HashAlgorithm SHA256 | Out-Null } finally { Remove-Item "Cert:\CurrentUser\My\$($c.Thumbprint)" }`).CombinedOutput()
	if err != nil {
		t.Fatalf("menandatangani: %v %s", err, out)
	}
	if p := cek(palsu, TTAsing); !strings.Contains(p, "Palsu") {
		t.Errorf("penanda palsu %q", p)
	}
}
