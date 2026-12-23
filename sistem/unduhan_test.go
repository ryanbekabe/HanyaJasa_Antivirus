package sistem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAsalUnduhan(t *testing.T) {
	j := filepath.Join(t.TempDir(), "invoice.exe")
	os.WriteFile(j, []byte("MZ"), 0o600)
	if u := AsalUnduhan(j); u != nil || u.Teks() != "" {
		t.Fatalf("berkas lokal: %+v", u)
	}
	for _, k := range []struct{ isi, teks string }{
		{"[ZoneTransfer]\r\nZoneId=3\r\nReferrerUrl=https://contoh.id/a?sesi=rahasia\r\nHostUrl=https://u:sandi@unduh.contoh.id/x/invoice.exe?token=rahasia#b\r\n",
			"diunduh dari https://unduh.contoh.id/x/invoice.exe (lewat https://contoh.id/a)"},
		{"[ZoneTransfer]\r\nZoneId=3\r\nHostUrl=about:internet\r\n", "berasal dari internet"},
		{"[ZoneTransfer]\r\nZoneId=3\r\nReferrerUrl=C:\\Users\\Budi\\arsip.zip\r\n", "berasal dari internet"},
		{"[ZoneTransfer]\r\nZoneId=1\r\nHostUrl=https://contoh.id/\r\n", ""},
		{"\x00\xffsampah", ""},
	} {
		// di Windows ini aliran NTFS sungguhan; di sistem lain berkas biasa bernama sama
		if err := os.WriteFile(j+":Zone.Identifier", []byte(k.isi), 0o600); err != nil {
			t.Fatal(err)
		}
		if d := AsalUnduhan(j).Teks(); d != k.teks {
			t.Errorf("%q: dapat %q, mau %q", k.isi, d, k.teks)
		}
	}
}
