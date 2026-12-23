//go:build !isi

package main

// Tanpa tag "isi" (go vet, go test) pemasangnya tidak berisi aplikasi.
var isi []byte
