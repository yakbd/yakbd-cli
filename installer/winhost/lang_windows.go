//go:build windows

package winhost

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// The session user's input language and Windows' names of languages (kbl targets/windows-install.md §6.1).
// Microsoft Learn: GetForegroundWindow (may be NULL), GetWindowThreadProcessId (0 for an invalid window),
// GetKeyboardLayout (the low word of the HKL is the input language's LANGID; thread 0 is the current thread),
// LCIDToLocaleName, GetLocaleInfoEx with LOCALE_SLOCALIZEDDISPLAYNAME (Windows 7 and later: the locale's full
// name in the user interface language).
var (
	pGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	pGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	pGetKeyboardLayout        = user32.NewProc("GetKeyboardLayout")
	pLCIDToLocaleName         = kernel32.NewProc("LCIDToLocaleName")
	pGetLocaleInfoEx          = kernel32.NewProc("GetLocaleInfoEx")
)

// localeSLocalizedDisplayName is LOCALE_SLOCALIZEDDISPLAYNAME (value 2, from the windows-sys crate's metadata,
// NOTICE).
const localeSLocalizedDisplayName = 2

// KeyboardLanguage returns the LANGID of the current input language of the foreground window's thread (the window
// the user started the installer from: Explorer, a console), or of this thread when there is no foreground window.
// Call it before this process creates any window. how says which, for the log.
func (h *Host) KeyboardLanguage() (uint16, string, error) {
	how := "GetKeyboardLayout of the foreground window's thread"
	var tid uintptr
	if w, _, _ := pGetForegroundWindow.Call(); w != 0 {
		var pid uint32
		tid, _, _ = pGetWindowThreadProcessId.Call(w, uintptr(unsafe.Pointer(&pid)))
		how = fmt.Sprintf("%s (window %#x, process %d, thread %d)", how, w, pid, tid)
	}
	if tid == 0 {
		how = "GetKeyboardLayout of this thread (no foreground window)"
	}
	hkl, _, _ := pGetKeyboardLayout.Call(tid)
	own, _, _ := pGetKeyboardLayout.Call(0)
	how = fmt.Sprintf("%s: HKL %08x; this thread's HKL %08x", how, uint32(hkl), uint32(own))
	if hkl == 0 && tid != 0 {
		hkl = own // the foreground thread's layout cannot be read: this process's own
		how += ", used"
	}
	if hkl == 0 {
		return 0, how, errors.New("GetKeyboardLayout returned no layout")
	}
	return uint16(hkl & 0xFFFF), how, nil
}

// LanguageName returns Windows' own name of a LANGID in the user's display language ("Faroese (Faroe Islands)") and
// its tag ("fo-FO"); both "" when Windows has none.
func (h *Host) LanguageName(langID uint16) (name, tag string) {
	buf := make([]uint16, 85)
	if n, _, _ := pLCIDToLocaleName.Call(uintptr(langID), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0); n == 0 {
		return "", ""
	}
	tag = syscall.UTF16ToString(buf)
	return h.TagName(tag), tag
}

// TagName returns Windows' name of a language tag in the user's display language, "" when it has none.
func (h *Host) TagName(tag string) string {
	out := make([]uint16, 256)
	if n, _, _ := pGetLocaleInfoEx.Call(uintptr(unsafe.Pointer(u16(tag))), localeSLocalizedDisplayName, uintptr(unsafe.Pointer(&out[0])), uintptr(len(out))); n == 0 {
		return ""
	}
	return syscall.UTF16ToString(out)
}
