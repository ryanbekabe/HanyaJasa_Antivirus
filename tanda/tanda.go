// Paket tanda menyimpan basis tanda bawaan yang ikut tertanam di dalam program.
package tanda

import _ "embed"

//go:embed tanda.txt
var Bawaan string
