// Paket tanda menyimpan basis tanda bawaan yang ikut tertanam di dalam program.
//
// tanda.txt ditanam dalam bentuk gzip (tanda.gz) agar teks pemicunya tidak terbaca
// di dalam .exe; kalau tidak, program terdeteksi oleh polanya sendiri.
// Setelah menyunting tanda.txt jalankan: go generate ./tanda
package tanda

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
)

//go:generate go run buat_gz.go

//go:embed tanda.gz
var terkemas []byte

// Aman berisi SHA-256 rilis resmi lama yang tidak boleh dianggap ancaman.
//
//go:embed aman.txt
var Aman string

// Bawaan mengembalikan isi tanda.txt.
func Bawaan() string {
	r, err := gzip.NewReader(bytes.NewReader(terkemas))
	if err != nil {
		panic("tanda.gz rusak: " + err.Error())
	}
	b, err := io.ReadAll(r)
	if err != nil {
		panic("tanda.gz rusak: " + err.Error())
	}
	return string(b)
}
