//go:build windows

package dllkbl

import (
	"syscall"
	"unsafe"
)

// SystemRegistry reads HKLM\SYSTEM\CurrentControlSet\Control\Keyboard Layouts of this machine, read-only
// (inst §3.2, kbl D286).
func SystemRegistry() Registry { return readKeyboardLayouts }

const keyboardLayouts = `SYSTEM\CurrentControlSet\Control\Keyboard Layouts`

// errNoMoreItems is ERROR_NO_MORE_ITEMS (259, Microsoft Learn "System Error Codes (0-499)"): the end of RegEnumKeyEx.
const errNoMoreItems syscall.Errno = 259

func readKeyboardLayouts() ([]KeyboardLayout, error) {
	root, err := openKey(syscall.HKEY_LOCAL_MACHINE, keyboardLayouts)
	if err != nil {
		return nil, err
	}
	defer syscall.RegCloseKey(root)
	var out []KeyboardLayout
	for i := uint32(0); ; i++ {
		buf := make([]uint16, 256)
		n := uint32(len(buf))
		err := syscall.RegEnumKeyEx(root, i, &buf[0], &n, nil, nil, nil, nil)
		if err == errNoMoreItems {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		name := syscall.UTF16ToString(buf[:n])
		k, err := openKey(root, name)
		if err != nil {
			continue
		}
		out = append(out, KeyboardLayout{KLID: name, LayoutFile: stringValue(k, "Layout File"), LayoutText: stringValue(k, "Layout Text"),
			LocaleName: stringValue(k, "Layout Locale Name"), CustomLanguageName: stringValue(k, "Custom Language Name")})
		syscall.RegCloseKey(k)
	}
}

func openKey(parent syscall.Handle, path string) (syscall.Handle, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var k syscall.Handle
	if err := syscall.RegOpenKeyEx(parent, p, 0, syscall.KEY_READ, &k); err != nil {
		return 0, err
	}
	return k, nil
}

// stringValue is a REG_SZ or REG_EXPAND_SZ value as stored (not expanded), or "".
func stringValue(k syscall.Handle, name string) string {
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return ""
	}
	var typ, size uint32
	if syscall.RegQueryValueEx(k, p, nil, &typ, nil, &size) != nil || (typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ) || size < 2 || size > 1<<16 {
		return ""
	}
	buf := make([]uint16, (size+1)/2)
	if syscall.RegQueryValueEx(k, p, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
