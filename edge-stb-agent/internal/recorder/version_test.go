package recorder

import "testing"

func TestCheckFFmpegVersion(t *testing.T) {
	for line, ok := range map[string]bool{
		"ffmpeg version 4.3.7-0+deb11u1 Copyright": false,
		"ffmpeg version 5.1.6-0+deb12u1 Copyright": true,
		"ffmpeg version n6.1.1 Copyright":          true,
		"ffmpeg version 9.0.1 Copyright":           true,
		"ffmpeg version N-118000-gabc Copyright":   true, // bangunan git
	} {
		err := CheckFFmpeg(t.Context(), script(t, "echo '"+line+"'"))
		if (err == nil) != ok {
			t.Errorf("%q: %v", line, err)
		}
	}
	if err := CheckFFmpeg(t.Context(), "/tidak/ada"); err == nil {
		t.Error("ffmpeg hilang harus dilaporkan")
	}
}
