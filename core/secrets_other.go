//go:build !windows

package core

import "fmt"

func protectSecret(value string) (string, error) {
	if value == "" { return "", nil }
	return "base64:" + base64Raw([]byte(value)), nil
}

func unprotectSecret(value string) (string, error) {
	if len(value) < 7 || value[:7] != "base64:" { return "", fmt.Errorf("unsupported protected secret format") }
	return decodeBase64Raw(value[7:])
}
