//go:build isi

package main

import _ "embed"

// isi adalah ZIP berisi HanyaJasaAV.exe dan hjav.exe, disiapkan setup/buat.sh.
//
//go:embed isi.zip
var isi []byte
