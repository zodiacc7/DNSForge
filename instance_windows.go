//go:build windows

package main

import (
	"golang.org/x/sys/windows"
)

var instanceMutex windows.Handle

func acquireSingleInstance() bool {
	name, err := windows.UTF16PtrFromString("Local\\DNSForge.Desktop.Instance")
	if err != nil {
		return false
	}
	h, err := windows.CreateMutex(nil, true, name)
	if err != nil && err != windows.ERROR_ALREADY_EXISTS {
		return false
	}
	if err == windows.ERROR_ALREADY_EXISTS {
		_ = windows.CloseHandle(h)
		return false
	}
	instanceMutex = h
	return true
}

func releaseSingleInstance() {
	if instanceMutex != 0 {
		_ = windows.ReleaseMutex(instanceMutex)
		_ = windows.CloseHandle(instanceMutex)
		instanceMutex = 0
	}
}

// notifyAlreadyRunning tells the user why a second copy exited. The exe is a GUI
// app, so there is no console to print to.
func notifyAlreadyRunning() {
	text, _ := windows.UTF16PtrFromString("DNSForge is already running.\nدی‌ان‌اس‌فورج در حال اجراست.")
	caption, _ := windows.UTF16PtrFromString("DNSForge")
	_, _ = windows.MessageBox(0, text, caption, windows.MB_OK|windows.MB_ICONINFORMATION)
}
