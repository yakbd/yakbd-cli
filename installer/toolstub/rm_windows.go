//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

// Restart Manager (docs/installer-cli.md §12.2): which programs use the files a run replaces or deletes. Microsoft
// Learn: Using Restart Manager with a Primary Installer; RmStartSession, RmRegisterResources, RmGetList,
// RmEndSession, RM_PROCESS_INFO, RM_UNIQUE_PROCESS. Constants and the structure's member types from Microsoft's
// windows-sys crate (CLEAN-ROOM.md). Loaded from System32 only (winhost sets the default DLL directories).
var (
	rstrtmgr             = syscall.NewLazyDLL("rstrtmgr.dll")
	pRmStartSession      = rstrtmgr.NewProc("RmStartSession")
	pRmRegisterResources = rstrtmgr.NewProc("RmRegisterResources")
	pRmGetList           = rstrtmgr.NewProc("RmGetList")
	pRmEndSession        = rstrtmgr.NewProc("RmEndSession")
)

const (
	cchRmSessionKey = 32  // CCH_RM_SESSION_KEY
	cchRmMaxAppName = 255 // CCH_RM_MAX_APP_NAME
	cchRmMaxSvcName = 63  // CCH_RM_MAX_SVC_NAME
	errorMoreData   = 234 // ERROR_MORE_DATA
)

// rmProcessInfo is RM_PROCESS_INFO: RM_UNIQUE_PROCESS (a DWORD process id and the FILETIME it started), the
// application's name, the service's short name, RM_APP_TYPE, AppStatus, TSSessionId, bRestartable.
type rmProcessInfo struct {
	pid         uint32
	startLow    uint32
	startHigh   uint32
	appName     [cchRmMaxAppName + 1]uint16
	serviceName [cchRmMaxSvcName + 1]uint16
	appType     uint32
	appStatus   uint32
	sessionID   uint32
	restartable int32
}

// InUse asks Restart Manager which programs use any of the files, in one session: "name (process N)" for each.
func (h *win) InUse(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	if err := rstrtmgr.Load(); err != nil {
		return nil, err
	}
	var session uint32
	var key [cchRmSessionKey + 1]uint16
	if r, _, _ := pRmStartSession.Call(uintptr(unsafe.Pointer(&session)), 0, uintptr(unsafe.Pointer(&key[0]))); r != 0 {
		return nil, fmt.Errorf("RmStartSession: %v", syscall.Errno(r))
	}
	defer pRmEndSession.Call(uintptr(session))
	names := make([]*uint16, 0, len(paths))
	for _, p := range paths {
		u, err := syscall.UTF16PtrFromString(p)
		if err != nil {
			return nil, err
		}
		names = append(names, u)
	}
	if r, _, _ := pRmRegisterResources.Call(uintptr(session), uintptr(len(names)), uintptr(unsafe.Pointer(&names[0])), 0, 0, 0, 0); r != 0 {
		return nil, fmt.Errorf("RmRegisterResources: %v", syscall.Errno(r))
	}
	list := make([]rmProcessInfo, 8)
	for {
		var needed, n, reasons uint32
		n = uint32(len(list))
		r, _, _ := pRmGetList.Call(uintptr(session), uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&n)),
			uintptr(unsafe.Pointer(&list[0])), uintptr(unsafe.Pointer(&reasons)))
		if r == errorMoreData && int(needed) > len(list) {
			list = make([]rmProcessInfo, needed+4) // a program may start meanwhile
			continue
		}
		if r != 0 {
			return nil, fmt.Errorf("RmGetList: %v", syscall.Errno(r))
		}
		var out []string
		for _, pi := range list[:n] {
			name := syscall.UTF16ToString(pi.appName[:])
			if name == "" {
				name = "a program"
			}
			out = append(out, fmt.Sprintf("%s (process %d)", name, pi.pid))
		}
		return out, nil
	}
}
