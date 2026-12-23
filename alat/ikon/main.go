// Menulis ikon aplikasi (.ico) ke stdout; dipakai setup/buat.sh.
package main

import (
	"log"
	"os"

	"hanyajasa/antivirus/sistem"
)

func main() {
	if _, err := os.Stdout.Write(sistem.BerkasICO()); err != nil {
		log.Fatal(err)
	}
}
