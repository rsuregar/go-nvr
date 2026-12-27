package clock

import "syscall"

const timeError = 5 // TIME_ERROR: kernel belum disinkronkan NTP

// Synced bertanya ke kernel. Bila tidak bisa ditanya, jam dianggap benar.
func Synced() bool {
	var t syscall.Timex
	state, err := syscall.Adjtimex(&t)
	return err != nil || state != timeError
}
