//go:build !darwin && !windows

package clipboardfiles

func platformClipboardSupported() bool {
	return false
}

func readPlatformClipboardPaths() ([]string, error) {
	return []string{}, nil
}
