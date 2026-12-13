//go:build windows

package winpaths

import (
	"syscall"
	"unsafe"
)

var (
	hkcu = syscall.Handle(syscall.HKEY_CURRENT_USER)
	hklm = syscall.Handle(syscall.HKEY_LOCAL_MACHINE)
)

// regString reads a string value from the registry ("" when missing).
func regString(root syscall.Handle, path, name string) string {
	var h syscall.Handle
	p, _ := syscall.UTF16PtrFromString(path)
	if syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ, &h) != nil {
		return ""
	}
	defer syscall.RegCloseKey(h)
	n, _ := syscall.UTF16PtrFromString(name)
	var typ, size uint32
	if syscall.RegQueryValueEx(h, n, nil, &typ, nil, &size) != nil || size == 0 {
		return ""
	}
	buf := make([]uint16, size/2+1)
	if syscall.RegQueryValueEx(h, n, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
