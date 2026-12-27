package recorder

import "regexp"

// userinfo mengambil semua sebelum '@' terakhir, karena password boleh berisi '@' dan '/'.
var userinfo = regexp.MustCompile(`(?i)(rtsps?://)[^\s'"]*@`)

// Redact menghapus nama user dan password dari URL RTSP di dalam teks.
func Redact(s string) string { return userinfo.ReplaceAllString(s, "${1}***@") }
