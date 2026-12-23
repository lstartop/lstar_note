//go:build windows

package store

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// dataBlob mirrors the Win32 DATA_BLOB structure.
type dataBlob struct {
	cbData uint32
	pbData *byte
}

var (
	crypt32       = windows.NewLazySystemDLL("crypt32.dll")
	procProtect   = crypt32.NewProc("CryptProtectData")
	procUnprotect = crypt32.NewProc("CryptUnprotectData")
)

const cryptProtectUIForbidden = 0x1

func dpapiCall(proc *windows.LazyProc, data []byte) ([]byte, error) {
	var in dataBlob
	if len(data) > 0 {
		in = dataBlob{cbData: uint32(len(data)), pbData: &data[0]}
	}
	var out dataBlob
	ret, _, err := proc.Call(
		uintptr(unsafe.Pointer(&in)),
		0,
		0,
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if ret == 0 {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.pbData)))
	result := make([]byte, out.cbData)
	copy(result, unsafe.Slice(out.pbData, out.cbData))
	return result, nil
}

// protectMaster encrypts the master key with DPAPI (current user scope).
func protectMaster(key []byte) ([]byte, error) { return dpapiCall(procProtect, key) }

// unprotectMaster decrypts the DPAPI protected master key.
func unprotectMaster(data []byte) ([]byte, error) { return dpapiCall(procUnprotect, data) }

// secureStorageAvailable reports that the OS key chain (DPAPI) is in use.
func secureStorageAvailable() bool { return true }
