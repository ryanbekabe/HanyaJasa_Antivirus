package sistem

import "strings"

// EntriAkar adalah berkas/folder di folder teratas flashdisk.
type EntriAkar struct {
	Nama        string
	Tersembunyi bool
}

// KorbanShortcut memilih data asli yang disembunyikan virus shortcut: folder/berkas tersembunyi
// yang mempunyai pintasan .lnk bernama sama, atau folder yang namanya hanya spasi.
func KorbanShortcut(e []EntriAkar) []string {
	lnk := map[string]bool{}
	for _, x := range e {
		if n := strings.ToLower(x.Nama); strings.HasSuffix(n, ".lnk") {
			lnk[strings.TrimSuffix(n, ".lnk")] = true
		}
	}
	var o []string
	for _, x := range e {
		n := strings.ToLower(x.Nama)
		if !x.Tersembunyi || strings.HasSuffix(n, ".lnk") {
			continue
		}
		tanpaExt := n
		if i := strings.LastIndexByte(n, '.'); i > 0 {
			tanpaExt = n[:i]
		}
		if lnk[n] || lnk[tanpaExt] || strings.Trim(n, " \u00a0\u2000\u2002\u2003\u200b\u3000") == "" {
			o = append(o, x.Nama)
		}
	}
	return o
}
