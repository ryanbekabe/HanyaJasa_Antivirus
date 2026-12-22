package mesin

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/rand"
	"hash/crc32"
	"io"
)

// SandiSampel adalah kata sandi umum untuk ZIP sampel malware. Tujuannya bukan kerahasiaan, tetapi agar
// sampel tidak terbuka tanpa sengaja dan tidak dihapus pemindai di tengah jalan.
const SandiSampel = "infected"

type kunciZip [3]uint32

func (k *kunciZip) maju(b byte) {
	k[0] = crc32.IEEETable[byte(k[0])^b] ^ k[0]>>8
	k[1] = (k[1]+k[0]&0xff)*134775813 + 1
	k[2] = crc32.IEEETable[byte(k[2])^byte(k[1]>>24)] ^ k[2]>>8
}

func (k *kunciZip) sandikan(b []byte) {
	for i, c := range b {
		t := k[2] | 2
		b[i] = c ^ byte(t*(t^1)>>8)
		k.maju(c)
	}
}

// ZipSandi membungkus satu berkas menjadi ZIP berkata sandi (ZipCrypto, bisa dibuka 7-Zip/WinRAR/unzip).
func ZipSandi(nama string, isi []byte, sandi string) ([]byte, error) {
	var padat bytes.Buffer
	padat.Write(make([]byte, 12))
	f, _ := flate.NewWriter(&padat, flate.DefaultCompression)
	if _, err := f.Write(isi); err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	b := padat.Bytes()
	crc := crc32.ChecksumIEEE(isi)
	if _, err := rand.Read(b[:11]); err != nil {
		return nil, err
	}
	b[11] = byte(crc >> 24) // bita pemeriksa kata sandi
	k := kunciZip{0x12345678, 0x23456789, 0x34567890}
	for i := 0; i < len(sandi); i++ {
		k.maju(sandi[i])
	}
	k.sandikan(b)

	var out bytes.Buffer
	w := zip.NewWriter(&out)
	e, err := w.CreateRaw(&zip.FileHeader{Name: nama, Method: zip.Deflate, Flags: 0x1 | 0x800, CRC32: crc,
		CompressedSize64: uint64(len(b)), UncompressedSize64: uint64(len(isi)), CreatorVersion: 20, ReaderVersion: 20})
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(e, bytes.NewReader(b)); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
