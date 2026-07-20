//go:build windows

package cloudnode

import "os"

func validateCredentialFilePermissions(os.FileInfo) error {
	return nil
}
