//go:build !linux && !windows

package main

import "errors"

const petunjukLog, petunjukFirewall = "", ""

var errTidakAdaLayanan = errors.New("pemasangan sebagai layanan hanya tersedia di Windows dan Linux")

func folderLayanan() string                                      { return "" }
func exeLayanan() string                                         { return "" }
func layananAda() bool                                           { return false }
func berhakAdmin() bool                                          { return true }
func hentikanLayanan() error                                     { return errTidakAdaLayanan }
func nyalakanLayanan() error                                     { return errTidakAdaLayanan }
func siapkanLayanan() error                                      { return errTidakAdaLayanan }
func daftarkanLayanan(pengaturan) error                          { return errTidakAdaLayanan }
func lepasLayanan() error                                        { return errTidakAdaLayanan }
func jalankanLayanan(func(berhenti <-chan struct{}) error) error { return errTidakAdaLayanan }
func samakanPemilik(string) error                                { return nil }
