//go:build windows

package core

import (
	"encoding/base64"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func protectSecret(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	raw := []byte(value)
	in := windows.DataBlob{Size: uint32(len(raw)), Data: &raw[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, 1, &out); err != nil {
		return "", err
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(out.Data))))
	encrypted := append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...)
	runtime.KeepAlive(raw)
	return "dpapi:" + base64.StdEncoding.EncodeToString(encrypted), nil
}

func unprotectSecret(value string) (string, error) {
	if strings.HasPrefix(value, "plain:") {
		return strings.TrimPrefix(value, "plain:"), nil
	}
	if !strings.HasPrefix(value, "dpapi:") {
		return value, nil
	}
	encrypted, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, "dpapi:"))
	if err != nil {
		return "", err
	}
	if len(encrypted) == 0 {
		return "", nil
	}
	in := windows.DataBlob{Size: uint32(len(encrypted)), Data: &encrypted[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, 1, &out); err != nil {
		return "", fmt.Errorf("Windows DPAPI: %w", err)
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(out.Data))))
	raw := append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...)
	runtime.KeepAlive(encrypted)
	return string(raw), nil
}
