//go:build ignore

// Mengemas tanda.txt menjadi tanda.gz (dipanggil lewat go generate ./tanda).
package main

import (
	"bytes"
	"compress/gzip"
	"log"
	"os"
)

func main() {
	b, err := os.ReadFile("tanda.txt")
	if err != nil {
		log.Fatal(err)
	}
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	var o bytes.Buffer
	w, _ := gzip.NewWriterLevel(&o, gzip.BestCompression)
	if _, err = w.Write(b); err == nil {
		err = w.Close()
	}
	if err == nil {
		err = os.WriteFile("tanda.gz", o.Bytes(), 0o644)
	}
	if err != nil {
		log.Fatal(err)
	}
}
