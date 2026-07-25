//go:build !windows

package speaking

func defaultOutputPlayer() OutputPlayer {
	return FFmpegPlayer{}
}
