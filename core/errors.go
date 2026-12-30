package core

import "errors"

var (
	ErrUnknownEngine = errors.New("unknown engine")
	ErrInvalidName   = errors.New("invalid profile name")
	ErrExists        = errors.New("profile already exists")
	ErrNotFound      = errors.New("profile not found")
	ErrNoBinary      = errors.New("engine binary not set")
	ErrNoDomains     = errors.New("at least one domain is required")
	ErrKeyRequired   = errors.New("encryption key required for encrypted method")
	ErrBusy          = errors.New("another operation is running")
	ErrBadOverrides  = errors.New("overrides must be a JSON object")
	ErrInvalidMethod = errors.New("encryption method must be None, XOR, ChaCha20, AES-128-GCM, AES-192-GCM, AES-256-GCM or 0-5")
)
