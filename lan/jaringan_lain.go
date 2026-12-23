//go:build !windows

package lan

import "errors"

var errWindows = errors.New("LAN Security hanya tersedia di Windows")

func Baca() (*Keadaan, error)       { return nil, errWindows }
func netshTetangga(...string) error { return errWindows }
