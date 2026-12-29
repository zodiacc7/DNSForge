//go:build !windows

package core

import (
	"errors"
	"strings"
)

func protectSecret(value string) (string, error) {
	return "plain:" + value, nil
}

func unprotectSecret(value string) (string, error) {
	if strings.HasPrefix(value, "dpapi:") {
		return "", errors.New("this password was protected on Windows and cannot be decrypted on this platform")
	}
	return strings.TrimPrefix(value, "plain:"), nil
}
