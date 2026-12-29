//go:build windows

package core

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func protectSecret(value string) (string, error) {
	if value == "" { return "", nil }
	input := windows.DataBlob{Size:uint32(len(value)), Data:(*byte)(unsafe.Pointer(unsafe.StringData(value)))}
	var output windows.DataBlob
	if err := windows.CryptProtectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output); err != nil {
		return "", err
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(output.Data))))
	encoded := make([]byte, output.Size)
	copy(encoded, unsafe.Slice(output.Data, output.Size))
	return "dpapi:" + base64Raw(encoded), nil
}

func unprotectSecret(value string) (string, error) {
	if strings.HasPrefix(value, "base64:") { return decodeBase64Raw(strings.TrimPrefix(value, "base64:")) }
	if !strings.HasPrefix(value, "dpapi:") { return "", fmt.Errorf("unknown protected secret format") }
	encrypted, err := decodeBase64Raw(strings.TrimPrefix(value, "dpapi:"))
	if err != nil { return "", err }
	if len(encrypted) == 0 { return "", fmt.Errorf("empty protected secret") }
	encryptedBytes := []byte(encrypted)
	input := windows.DataBlob{Size:uint32(len(encryptedBytes)), Data:&encryptedBytes[0]}
	var output windows.DataBlob
	if err := windows.CryptUnprotectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output); err != nil {
		return "", err
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(output.Data))))
	return string(unsafe.Slice(output.Data, output.Size)), nil
}
