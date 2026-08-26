//go:build darwin && !cgo

package clipboardfiles

func platformClipboardSupported() bool {
	return false
}

func readPlatformClipboardPaths() ([]string, error) {
	return []string{}, nil
}
