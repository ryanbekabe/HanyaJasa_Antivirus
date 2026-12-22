package tanda

import (
	"os"
	"strings"
	"testing"
)

func TestTandaGzSamaDenganTxt(t *testing.T) {
	b, err := os.ReadFile("tanda.txt")
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(b), "\r\n", "\n") != Bawaan() {
		t.Fatal("tanda.gz tidak sama dengan tanda.txt; jalankan: go generate ./tanda")
	}
}
