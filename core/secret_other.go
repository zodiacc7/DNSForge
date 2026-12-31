//go:build !windows

package core

import (
	"errors"
	"strings"
)

// Non-Windows builds are not released. Secrets are stored unencrypted here ("plain:"
// prefix); DPAPI on Windows is the only protection the product relies on.
func protectSecret(value string) (string, error) {
	return "plain:" + value, nil
}

func unprotectSecret(value string) (string, error) {
	if strings.HasPrefix(value, "dpapi:") {
		return "", errors.New("this password was protected on Windows and cannot be decrypted on this platform")
	}
	return strings.TrimPrefix(value, "plain:"), nil
}
