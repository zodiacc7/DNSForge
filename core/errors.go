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
)
