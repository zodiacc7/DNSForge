//go:build !windows

package main

import (
	"log"
	"os"
	"path/filepath"
	"syscall"
)

var instanceLockFile *os.File

func acquireSingleInstance() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	dir := filepath.Join(filepath.Dir(exe), "DNSForge_Data")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false
	}
	f, err := os.OpenFile(filepath.Join(dir, "instance.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return false
	}
	instanceLockFile = f
	return true
}

func releaseSingleInstance() {
	if instanceLockFile != nil {
		_ = syscall.Flock(int(instanceLockFile.Fd()), syscall.LOCK_UN)
		_ = instanceLockFile.Close()
		instanceLockFile = nil
	}
}

func notifyAlreadyRunning() {
	log.Println("DNSForge is already running")
}
