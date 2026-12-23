//go:build !windows

package main

import (
	"fmt"
	"os"
)

func jalankan(pilihan) int {
	fmt.Fprintln(os.Stderr, judul, Versi, "hanya bisa dipasang di Windows")
	return kodeGagal
}
