package core

import "encoding/base64"

func base64Raw(value []byte) string { return base64.RawStdEncoding.EncodeToString(value) }
func decodeBase64Raw(value string) (string, error) {
	b, err := base64.RawStdEncoding.DecodeString(value)
	return string(b), err
}
