//go:build !linux

package clock

// Synced: di luar Linux (mesin pengembang) jam dianggap benar.
func Synced() bool { return true }
