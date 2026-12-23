package sistem

import "os"

// Keadaan tanda tangan digital (Authenticode) sebuah berkas program.
const (
	TTSah    = "sah"             // isinya utuh dan penerbitnya dipercaya Windows
	TTTanpa  = "tanpa"           // tidak bertanda tangan
	TTRusak  = "rusak"           // isinya berubah setelah ditandatangani
	TTTolak  = "ditolak"         // sertifikatnya dicabut atau dilarang di komputer ini
	TTAsing  = "tidak tepercaya" // buatan sendiri, kedaluwarsa tanpa cap waktu, atau penerbit tidak dikenal Windows
	TTTakTau = ""                // tidak bisa diperiksa
)

// TandaTanganBerkas memeriksa tanda tangan berkas di jalur itu.
func TandaTanganBerkas(jalur string) (keadaan, penanda string) {
	f, err := os.Open(jalur)
	if err != nil {
		return TTTakTau, ""
	}
	defer f.Close()
	return TandaTangan(f)
}

// keadaanTT menerjemahkan jawaban WinVerifyTrust.
func keadaanTT(kode uint32) string {
	switch kode {
	case 0:
		return TTSah
	case 0x800B0100, 0x800B0001, 0x800B0003: // TRUST_E_NOSIGNATURE, _PROVIDER_UNKNOWN, _SUBJECT_FORM_UNKNOWN
		return TTTanpa
	case 0x80096010: // TRUST_E_BAD_DIGEST
		return TTRusak
	case 0x800B0111, 0x800B010C: // TRUST_E_EXPLICIT_DISTRUST, CERT_E_REVOKED
		return TTTolak
	}
	return TTAsing
}
