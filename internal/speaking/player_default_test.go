//go:build !windows

package speaking

import "testing"

func TestDefaultOutputPlayerUsesFFmpegOutsideWindows(t *testing.T) {
	if _, ok := defaultOutputPlayer().(FFmpegPlayer); !ok {
		t.Fatalf("default output player = %T", defaultOutputPlayer())
	}
}
