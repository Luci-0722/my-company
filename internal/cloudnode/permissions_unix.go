//go:build !windows

package cloudnode

import (
	"errors"
	"os"
)

func validateCredentialFilePermissions(info os.FileInfo) error {
	if info.Mode().Perm()&0o077 != 0 {
		return errors.New("节点凭据文件权限不安全")
	}
	return nil
}
