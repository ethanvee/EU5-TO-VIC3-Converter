//go:build windows

package main

// Native file and folder dialogs. The folder picker is the modern
// IFileOpenDialog (FOS_PICKFOLDERS), called through its COM vtable; if COM
// fails it falls back to SHBrowseForFolderW. The save game picker is
// GetOpenFileNameW. All of them must run on the UI thread (COM STA).

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	clsidFileOpenDialog = guid{0xDC1C5A9C, 0xE88A, 0x4DDE, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidIFileOpenDialog  = guid{0xD57C7288, 0xD4AD, 0x4768, [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidIShellItem       = guid{0x43826D1E, 0xE718, 0x42EE, [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

// COM vtable slots (shobjidl_core.h order).
const (
	vtRelease = 2 // IUnknown: QueryInterface 0, AddRef 1, Release 2

	fdShow       = 3  // IModalWindow::Show
	fdSetOptions = 9  // IFileDialog: SetFileTypes 4, SetFileTypeIndex 5, GetFileTypeIndex 6, Advise 7, Unadvise 8, SetOptions 9
	fdGetOptions = 10 // GetOptions 10, SetDefaultFolder 11
	fdSetFolder  = 12 // SetFolder 12, GetFolder 13, GetCurrentSelection 14, SetFileName 15, GetFileName 16
	fdSetTitle   = 17 // SetTitle 17, SetOkButtonLabel 18, SetFileNameLabel 19
	fdGetResult  = 20 // GetResult 20

	siGetDisplayName = 5 // IShellItem: BindToHandler 3, GetParent 4, GetDisplayName 5

	fosNoChangeDir      = 0x00000008
	fosPickFolders      = 0x00000020
	fosForceFileSystem  = 0x00000040
	fosPathMustExist    = 0x00000800
	sigdnFileSysPath    = 0x80058000
	hrErrorCancelled    = 0x800704C7 // HRESULT_FROM_WIN32(ERROR_CANCELLED)
	ofnHideReadOnly     = 0x00000004
	ofnNoChangeDir      = 0x00000008
	ofnPathMustExist    = 0x00000800
	ofnFileMustExist    = 0x00001000
	ofnExplorer         = 0x00080000
	bifReturnOnlyFSDirs = 0x00000001
	bifEditBox          = 0x00000010
	bifNewDialogStyle   = 0x00000040
)

// comObject is the start of every COM object: a pointer to its vtable.
type comObject struct {
	vtbl *[64]uintptr
}

// comCall calls method slot of the COM object obj. Like (*syscall.Proc).Call,
// pointers to Go memory may be passed as uintptr(unsafe.Pointer(p)) written
// in the call itself: uintptrescapes keeps them on the heap and alive.
//
//go:uintptrescapes
func comCall(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	fn := (*comObject)(obj).vtbl[slot]
	all := append([]uintptr{uintptr(obj)}, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	runtime.KeepAlive(obj)
	return r
}

func comRelease(obj unsafe.Pointer) {
	if obj != nil {
		comCall(obj, vtRelease)
	}
}

// existingDir returns p or its closest existing parent folder, or "".
func existingDir(p string) string {
	for p != "" {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			break
		}
		p = parent
	}
	return ""
}

// pickFolder asks for a folder. It returns "" when the user cancels.
func pickFolder(owner uintptr, start, title string) (string, error) {
	p, err := pickFolderCOM(owner, start, title)
	if err == nil {
		return p, nil
	}
	return pickFolderLegacy(owner, title)
}

func pickFolderCOM(owner uintptr, start, title string) (string, error) {
	var dlg unsafe.Pointer
	hr, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)), uintptr(unsafe.Pointer(&dlg)))
	if hresultFailed(hr) || dlg == nil {
		return "", fmt.Errorf("CoCreateInstance(FileOpenDialog) failed: 0x%08X", uint32(hr))
	}
	defer comRelease(dlg)

	var opts uint32
	if hr := comCall(dlg, fdGetOptions, uintptr(unsafe.Pointer(&opts))); hresultFailed(hr) {
		opts = 0
	}
	opts |= fosPickFolders | fosForceFileSystem | fosPathMustExist | fosNoChangeDir
	if hr := comCall(dlg, fdSetOptions, uintptr(opts)); hresultFailed(hr) {
		return "", fmt.Errorf("IFileDialog::SetOptions failed: 0x%08X", uint32(hr))
	}
	if title != "" {
		t := utf16z(title)
		comCall(dlg, fdSetTitle, uintptr(unsafe.Pointer(&t[0])))
		runtime.KeepAlive(t)
	}
	if dir := existingDir(start); dir != "" {
		d := utf16z(dir)
		var item unsafe.Pointer
		hr, _, _ := pSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(&d[0])), 0,
			uintptr(unsafe.Pointer(&iidIShellItem)), uintptr(unsafe.Pointer(&item)))
		if !hresultFailed(hr) && item != nil {
			comCall(dlg, fdSetFolder, uintptr(item))
			comRelease(item)
		}
		runtime.KeepAlive(d)
	}
	hr = comCall(dlg, fdShow, owner)
	if uint32(hr) == hrErrorCancelled {
		return "", nil
	}
	if hresultFailed(hr) {
		return "", fmt.Errorf("IFileDialog::Show failed: 0x%08X", uint32(hr))
	}
	var res unsafe.Pointer
	if hr := comCall(dlg, fdGetResult, uintptr(unsafe.Pointer(&res))); hresultFailed(hr) || res == nil {
		return "", fmt.Errorf("IFileDialog::GetResult failed: 0x%08X", uint32(hr))
	}
	defer comRelease(res)
	var name *uint16
	if hr := comCall(res, siGetDisplayName, sigdnFileSysPath, uintptr(unsafe.Pointer(&name))); hresultFailed(hr) || name == nil {
		return "", fmt.Errorf("IShellItem::GetDisplayName failed: 0x%08X", uint32(hr))
	}
	path := wstrToString(name)
	pCoTaskMemFree.Call(uintptr(unsafe.Pointer(name)))
	return path, nil
}

// pickFolderLegacy is the old folder tree dialog, for when COM is unavailable.
func pickFolderLegacy(owner uintptr, title string) (string, error) {
	if err := pSHBrowseForFolderW.Find(); err != nil {
		return "", err
	}
	display := make([]uint16, 260)
	t := utf16z(title)
	bi := browseInfo{
		HwndOwner:      owner,
		PszDisplayName: &display[0],
		LpszTitle:      &t[0],
		UlFlags:        bifReturnOnlyFSDirs | bifNewDialogStyle | bifEditBox,
	}
	pidl, _, _ := pSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	runtime.KeepAlive(display)
	runtime.KeepAlive(t)
	if pidl == 0 {
		return "", nil
	}
	defer pCoTaskMemFree.Call(pidl)
	buf := make([]uint16, 32768)
	if r, _, _ := pSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&buf[0]))); r == 0 {
		return "", errors.New("the chosen item is not a folder on disk")
	}
	return wstrToString(&buf[0]), nil
}

// pickSaveFile asks for an EU5 save game. It returns "" when the user cancels.
func pickSaveFile(owner uintptr, start, startDir string) (string, error) {
	return pickFile(owner, start, startDir, "Choose an EU5 save game", "EU5 save games (*.eu5)", "eu5")
}

// pickFile shows an Open dialog for files with the extension ext.
func pickFile(owner uintptr, start, startDir, dlgTitle, filterName, extension string) (string, error) {
	const maxFile = 4096
	file := make([]uint16, maxFile)
	dir := ""
	if st, err := os.Stat(start); err == nil && !st.IsDir() {
		dir = filepath.Dir(start)
		copy(file[:maxFile-1], utf16z(filepath.Base(start)))
	} else if d := existingDir(start); d != "" && start != "" {
		dir = d
	} else {
		dir = existingDir(startDir)
	}
	filter := []uint16{}
	for _, s := range []string{filterName, "*." + extension, "All files (*.*)", "*.*"} {
		filter = append(filter, utf16z(s)...)
	}
	filter = append(filter, 0)
	title := utf16z(dlgTitle)
	ext := utf16z(extension)
	ofn := openFileName{
		LStructSize:  uint32(unsafe.Sizeof(openFileName{})),
		HwndOwner:    owner,
		LpstrFilter:  &filter[0],
		NFilterIndex: 1,
		LpstrFile:    &file[0],
		NMaxFile:     maxFile,
		LpstrTitle:   &title[0],
		LpstrDefExt:  &ext[0],
		Flags:        ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnHideReadOnly | ofnNoChangeDir,
	}
	var initDir []uint16
	if dir != "" {
		initDir = utf16z(dir)
		ofn.LpstrInitialDir = &initDir[0]
	}
	r, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(file)
	runtime.KeepAlive(filter)
	runtime.KeepAlive(title)
	runtime.KeepAlive(ext)
	runtime.KeepAlive(initDir)
	if r == 0 {
		if code, _, _ := pCommDlgExtendedError.Call(); code != 0 {
			return "", fmt.Errorf("the file dialog failed (error 0x%X)", code)
		}
		return "", nil
	}
	return wstrToString(&file[0]), nil
}
