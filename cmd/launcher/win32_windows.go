//go:build windows

package main

// Minimal Win32 bindings for the native launcher window, through syscall only.
// Structs follow the Windows SDK layouts; the size checks at the bottom stop
// the build when a layout does not match the Windows x64 size.

import (
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	uxtheme  = syscall.NewLazyDLL("uxtheme.dll")

	pRegisterClassExW            = user32.NewProc("RegisterClassExW")
	pCreateWindowExW             = user32.NewProc("CreateWindowExW")
	pDefWindowProcW              = user32.NewProc("DefWindowProcW")
	pDestroyWindow               = user32.NewProc("DestroyWindow")
	pGetMessageW                 = user32.NewProc("GetMessageW")
	pTranslateMessage            = user32.NewProc("TranslateMessage")
	pDispatchMessageW            = user32.NewProc("DispatchMessageW")
	pIsDialogMessageW            = user32.NewProc("IsDialogMessageW")
	pPostQuitMessage             = user32.NewProc("PostQuitMessage")
	pShowWindow                  = user32.NewProc("ShowWindow")
	pUpdateWindow                = user32.NewProc("UpdateWindow")
	pSendMessageW                = user32.NewProc("SendMessageW")
	pSetWindowTextW              = user32.NewProc("SetWindowTextW")
	pGetWindowTextW              = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW        = user32.NewProc("GetWindowTextLengthW")
	pEnableWindow                = user32.NewProc("EnableWindow")
	pSetWindowPos                = user32.NewProc("SetWindowPos")
	pGetClientRect               = user32.NewProc("GetClientRect")
	pSetTimer                    = user32.NewProc("SetTimer")
	pKillTimer                   = user32.NewProc("KillTimer")
	pMessageBoxW                 = user32.NewProc("MessageBoxW")
	pLoadCursorW                 = user32.NewProc("LoadCursorW")
	pLoadImageW                  = user32.NewProc("LoadImageW")
	pGetDpiForWindow             = user32.NewProc("GetDpiForWindow")
	pGetSystemMetrics            = user32.NewProc("GetSystemMetrics")
	pSystemParametersInfoW       = user32.NewProc("SystemParametersInfoW")
	pSystemParametersInfoForDpi  = user32.NewProc("SystemParametersInfoForDpi")
	pAdjustWindowRectEx          = user32.NewProc("AdjustWindowRectEx")
	pAdjustWindowRectExForDpi    = user32.NewProc("AdjustWindowRectExForDpi")
	pMonitorFromWindow           = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW             = user32.NewProc("GetMonitorInfoW")
	pGetSysColor                 = user32.NewProc("GetSysColor")
	pGetSysColorBrush            = user32.NewProc("GetSysColorBrush")
	pGetDC                       = user32.NewProc("GetDC")
	pReleaseDC                   = user32.NewProc("ReleaseDC")
	pSetFocus                    = user32.NewProc("SetFocus")
	pGetFocus                    = user32.NewProc("GetFocus")
	pInvalidateRect              = user32.NewProc("InvalidateRect")
	pGetKeyState                 = user32.NewProc("GetKeyState")
	pGetNextDlgTabItem           = user32.NewProc("GetNextDlgTabItem")
	pSetScrollInfo               = user32.NewProc("SetScrollInfo")
	pGetScrollInfo               = user32.NewProc("GetScrollInfo")
	pScrollWindowEx              = user32.NewProc("ScrollWindowEx")
	pGetWindowRect               = user32.NewProc("GetWindowRect")
	pMapWindowPoints             = user32.NewProc("MapWindowPoints")
	pSetProcessDpiAwarenessCtx   = user32.NewProc("SetProcessDpiAwarenessContext")
	pCreateFontIndirectW         = gdi32.NewProc("CreateFontIndirectW")
	pCreateFontW                 = gdi32.NewProc("CreateFontW")
	pDeleteObject                = gdi32.NewProc("DeleteObject")
	pSelectObject                = gdi32.NewProc("SelectObject")
	pGetTextExtentPoint32W       = gdi32.NewProc("GetTextExtentPoint32W")
	pSetTextColor                = gdi32.NewProc("SetTextColor")
	pSetBkColor                  = gdi32.NewProc("SetBkColor")
	pGetDeviceCaps               = gdi32.NewProc("GetDeviceCaps")
	pGetModuleHandleW            = kernel32.NewProc("GetModuleHandleW")
	pInitCommonControlsEx        = comctl32.NewProc("InitCommonControlsEx")
	pGetOpenFileNameW            = comdlg32.NewProc("GetOpenFileNameW")
	pCommDlgExtendedError        = comdlg32.NewProc("CommDlgExtendedError")
	pSHBrowseForFolderW          = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDListW        = shell32.NewProc("SHGetPathFromIDListW")
	pSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")
	pCoInitializeEx              = ole32.NewProc("CoInitializeEx")
	pCoUninitialize              = ole32.NewProc("CoUninitialize")
	pCoCreateInstance            = ole32.NewProc("CoCreateInstance")
	pCoTaskMemFree               = ole32.NewProc("CoTaskMemFree")
	pSetWindowTheme              = uxtheme.NewProc("SetWindowTheme")
)

// Window styles and messages.
const (
	wsOverlappedWindow = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsTabStop          = 0x00010000
	wsGroup            = 0x00020000
	wsVScroll          = 0x00200000
	wsBorder           = 0x00800000
	wsClipChildren     = 0x02000000
	wsExClientEdge     = 0x00000200
	wsExControlParent  = 0x00010000

	csVRedraw = 0x0001
	csHRedraw = 0x0002

	esAutoVScroll = 0x0040
	esAutoHScroll = 0x0080
	esMultiline   = 0x0004
	esReadOnly    = 0x0800
	esNumber      = 0x2000

	bsPushButton    = 0x0
	bsDefPushButton = 0x1
	bsAutoCheckBox  = 0x3

	ssLeft        = 0x0000
	ssRight       = 0x0002
	ssEtchedHorz  = 0x0010
	ssNoPrefix    = 0x0080
	ssCenterImage = 0x0200
	ssEndEllipsis = 0x4000

	cbsDropDownList = 0x0003

	lvsReport         = 0x0001
	lvsSingleSel      = 0x0004
	lvsShowSelAlways  = 0x0008
	lvsNoSortHeader   = 0x8000
	lvsExFullRowSel   = 0x00000020
	lvsExLabelTip     = 0x00004000
	lvsExDoubleBuffer = 0x00010000

	pbsSmooth = 0x01

	wmCreate          = 0x0001
	wmDestroy         = 0x0002
	wmSize            = 0x0005
	wmActivate        = 0x0006
	waInactive        = 0
	wmClose           = 0x0010
	wmGetMinMaxInfo   = 0x0024
	wmSetFont         = 0x0030
	wmNotify          = 0x004E
	wmCommand         = 0x0111
	wmMouseWheel      = 0x020A
	wmKeyDown         = 0x0100
	vkTab             = 0x09
	vkShift           = 0x10
	wmVScroll         = 0x0115
	wmTimer           = 0x0113
	wmCtlColorEdit    = 0x0133
	wmCtlColorBtn     = 0x0135
	wmCtlColorStatic  = 0x0138
	wmDpiChanged      = 0x02E0
	wmSettingChange   = 0x001A
	wmSysColorChange  = 0x0015
	wmThemeChanged    = 0x031A
	bmGetCheck        = 0x00F0
	bmSetCheck        = 0x00F1
	bstChecked        = 1
	bnClicked         = 0
	emSetSel          = 0x00B1
	emScrollCaret     = 0x00B7
	emReplaceSel      = 0x00C2
	emSetLimitText    = 0x00C5
	emSetCueBanner    = 0x1501
	enChange          = 0x0300
	cbAddString       = 0x0143
	cbGetCurSel       = 0x0147
	cbResetContent    = 0x014B
	cbSetCurSel       = 0x014E
	cbGetDroppedState = 0x0157
	cbSetMinVisible   = 0x1701
	cbSetDroppedWidth = 0x0160
	cbnSelChange      = 1
	pbmSetPos         = 0x0402
	pbmSetRange32     = 0x0406
	pbmSetState       = 0x0410
	pbstNormal        = 1
	pbstError         = 2
	lvmFirst          = 0x1000
	lvmDeleteAllItems = lvmFirst + 9
	lvmEnsureVisible  = lvmFirst + 19
	lvmSetColumnWidth = lvmFirst + 30
	lvmSetItemState   = lvmFirst + 43
	lvmSetExtStyle    = lvmFirst + 54
	lvmInsertItemW    = lvmFirst + 77
	lvmInsertColumnW  = lvmFirst + 97
	lvmSetItemTextW   = lvmFirst + 116
	lvifText          = 0x1
	lvifParam         = 0x4
	lvifState         = 0x8
	lvisFocused       = 0x1
	lvisSelected      = 0x2
	lvcfFmt           = 0x1
	lvcfWidth         = 0x2
	lvcfText          = 0x4
	lvcfSubItem       = 0x8
	lvcfmtLeft        = 0x0
	lvcfmtRight       = 0x1
	lvnItemChanged    = 0xFFFFFF9B // LVN_FIRST(-100) - 1, as UINT

	sbVert          = 1 // SB_VERT: the vertical scroll bar of a window
	sbLineUp        = 0
	sbLineDown      = 1
	sbPageUp        = 2
	sbPageDown      = 3
	sbThumbPosition = 4
	sbThumbTrack    = 5
	sifRange        = 0x01
	sifPage         = 0x02
	sifPos          = 0x04
	sifTrackPos     = 0x10

	swScrollChildren = 0x1 // ScrollWindowEx
	swInvalidate     = 0x2
	swErase          = 0x4

	swHide          = 0
	swShowNormal    = 1
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	cwUseDefault    = 0x80000000
	colorWindow     = 5
	colorWindowText = 8
	colorGrayText   = 17
	idcArrow        = 32512
	smCxIcon        = 11
	smCyIcon        = 12
	smCxSmIcon      = 49
	smCySmIcon      = 50
	imageIcon       = 1
	logPixelsY      = 90

	spiGetNonClientMetrics = 0x0029
	spiSetNonClientMetrics = 0x002A
	spiGetWorkArea         = 0x0030

	mbOK              = 0x00
	mbYesNo           = 0x04
	mbIconError       = 0x10
	mbIconWarning     = 0x30
	mbIconInformation = 0x40
	idYes             = 6

	iccListViewClasses = 0x00000001
	iccProgressClass   = 0x00000020
	iccStandardClasses = 0x00004000
	iccWin95Classes    = 0x000000FF

	monitorDefaultToNearest = 2

	fwNormal        = 400
	fwSemiBold      = 600
	defaultCharset  = 1
	clearTypeQualty = 5
	fixedPitch      = 1
	ffModern        = 0x30

	coinitApartmentThreaded = 0x2
	coinitDisableOle1DDE    = 0x4
	clsctxInprocServer      = 0x1
)

type point struct{ X, Y int32 }

type rect struct{ Left, Top, Right, Bottom int32 }

// msg is MSG.
type msg struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       point
	LPrivate uint32
}

// wndClassEx is WNDCLASSEXW.
type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

// logFont is LOGFONTW.
type logFont struct {
	Height         int32
	Width          int32
	Escapement     int32
	Orientation    int32
	Weight         int32
	Italic         byte
	Underline      byte
	StrikeOut      byte
	CharSet        byte
	OutPrecision   byte
	ClipPrecision  byte
	Quality        byte
	PitchAndFamily byte
	FaceName       [32]uint16
}

// nonClientMetrics is NONCLIENTMETRICSW (with iPaddedBorderWidth, Vista+).
type nonClientMetrics struct {
	CbSize            uint32
	BorderWidth       int32
	ScrollWidth       int32
	ScrollHeight      int32
	CaptionWidth      int32
	CaptionHeight     int32
	CaptionFont       logFont
	SmCaptionWidth    int32
	SmCaptionHeight   int32
	SmCaptionFont     logFont
	MenuWidth         int32
	MenuHeight        int32
	MenuFont          logFont
	StatusFont        logFont
	MessageFont       logFont
	PaddedBorderWidth int32
}

// initCommonControlsEx is INITCOMMONCONTROLSEX.
type initCommonControlsEx struct {
	DwSize uint32
	DwICC  uint32
}

// lvColumn is LVCOLUMNW.
type lvColumn struct {
	Mask       uint32
	Fmt        int32
	Cx         int32
	PszText    *uint16
	CchTextMax int32
	ISubItem   int32
	IImage     int32
	IOrder     int32
	CxMin      int32
	CxDefault  int32
	CxIdeal    int32
}

// lvItem is LVITEMW.
type lvItem struct {
	Mask       uint32
	IItem      int32
	ISubItem   int32
	State      uint32
	StateMask  uint32
	PszText    *uint16
	CchTextMax int32
	IImage     int32
	LParam     uintptr
	IIndent    int32
	IGroupId   int32
	CColumns   uint32
	PuColumns  *uint32
	PiColFmt   *int32
	IGroup     int32
}

// nmHdr is NMHDR.
type nmHdr struct {
	HwndFrom uintptr
	IdFrom   uintptr
	Code     uint32
}

// nmListView is NMLISTVIEW.
type nmListView struct {
	Hdr       nmHdr
	IItem     int32
	ISubItem  int32
	UNewState uint32
	UOldState uint32
	UChanged  uint32
	PtAction  point
	LParam    uintptr
}

// minMaxInfo is MINMAXINFO.
type minMaxInfo struct {
	PtReserved     point
	PtMaxSize      point
	PtMaxPosition  point
	PtMinTrackSize point
	PtMaxTrackSize point
}

// scrollInfo is SCROLLINFO.
type scrollInfo struct {
	CbSize    uint32
	FMask     uint32
	NMin      int32
	NMax      int32
	NPage     uint32
	NPos      int32
	NTrackPos int32
}

// monitorInfo is MONITORINFO.
type monitorInfo struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
}

// openFileName is OPENFILENAMEW.
type openFileName struct {
	LStructSize       uint32
	HwndOwner         uintptr
	HInstance         uintptr
	LpstrFilter       *uint16
	LpstrCustomFilter *uint16
	NMaxCustFilter    uint32
	NFilterIndex      uint32
	LpstrFile         *uint16
	NMaxFile          uint32
	LpstrFileTitle    *uint16
	NMaxFileTitle     uint32
	LpstrInitialDir   *uint16
	LpstrTitle        *uint16
	Flags             uint32
	NFileOffset       uint16
	NFileExtension    uint16
	LpstrDefExt       *uint16
	LCustData         uintptr
	LpfnHook          uintptr
	LpTemplateName    *uint16
	PvReserved        uintptr
	DwReserved        uint32
	FlagsEx           uint32
}

// browseInfo is BROWSEINFOW.
type browseInfo struct {
	HwndOwner      uintptr
	PidlRoot       uintptr
	PszDisplayName *uint16
	LpszTitle      *uint16
	UlFlags        uint32
	Lpfn           uintptr
	LParam         uintptr
	IImage         int32
}

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// Compile-time size checks against the Windows x64 SDK sizes: a mismatch makes
// one of the two array lengths negative (a constant overflow).
const (
	sizeMSG                  = 48
	sizeWNDCLASSEXW          = 80
	sizeLOGFONTW             = 92
	sizeNONCLIENTMETRICSW    = 504
	sizeINITCOMMONCONTROLSEX = 8
	sizeLVCOLUMNW            = 56
	sizeLVITEMW              = 88
	sizeNMHDR                = 24
	sizeNMLISTVIEW           = 64
	sizeMINMAXINFO           = 40
	sizeSCROLLINFO           = 28
	sizeMONITORINFO          = 40
	sizeOPENFILENAMEW        = 152
	sizeBROWSEINFOW          = 64
	sizeGUID                 = 16
)

var (
	_ [unsafe.Sizeof(msg{}) - sizeMSG]byte
	_ [sizeMSG - unsafe.Sizeof(msg{})]byte
	_ [unsafe.Sizeof(wndClassEx{}) - sizeWNDCLASSEXW]byte
	_ [sizeWNDCLASSEXW - unsafe.Sizeof(wndClassEx{})]byte
	_ [unsafe.Sizeof(logFont{}) - sizeLOGFONTW]byte
	_ [sizeLOGFONTW - unsafe.Sizeof(logFont{})]byte
	_ [unsafe.Sizeof(nonClientMetrics{}) - sizeNONCLIENTMETRICSW]byte
	_ [sizeNONCLIENTMETRICSW - unsafe.Sizeof(nonClientMetrics{})]byte
	_ [unsafe.Sizeof(initCommonControlsEx{}) - sizeINITCOMMONCONTROLSEX]byte
	_ [sizeINITCOMMONCONTROLSEX - unsafe.Sizeof(initCommonControlsEx{})]byte
	_ [unsafe.Sizeof(lvColumn{}) - sizeLVCOLUMNW]byte
	_ [sizeLVCOLUMNW - unsafe.Sizeof(lvColumn{})]byte
	_ [unsafe.Sizeof(lvItem{}) - sizeLVITEMW]byte
	_ [sizeLVITEMW - unsafe.Sizeof(lvItem{})]byte
	_ [unsafe.Sizeof(nmHdr{}) - sizeNMHDR]byte
	_ [sizeNMHDR - unsafe.Sizeof(nmHdr{})]byte
	_ [unsafe.Sizeof(nmListView{}) - sizeNMLISTVIEW]byte
	_ [sizeNMLISTVIEW - unsafe.Sizeof(nmListView{})]byte
	_ [unsafe.Sizeof(minMaxInfo{}) - sizeMINMAXINFO]byte
	_ [sizeMINMAXINFO - unsafe.Sizeof(minMaxInfo{})]byte
	_ [unsafe.Sizeof(scrollInfo{}) - sizeSCROLLINFO]byte
	_ [sizeSCROLLINFO - unsafe.Sizeof(scrollInfo{})]byte
	_ [unsafe.Sizeof(monitorInfo{}) - sizeMONITORINFO]byte
	_ [sizeMONITORINFO - unsafe.Sizeof(monitorInfo{})]byte
	_ [unsafe.Sizeof(openFileName{}) - sizeOPENFILENAMEW]byte
	_ [sizeOPENFILENAMEW - unsafe.Sizeof(openFileName{})]byte
	_ [unsafe.Sizeof(browseInfo{}) - sizeBROWSEINFOW]byte
	_ [sizeBROWSEINFOW - unsafe.Sizeof(browseInfo{})]byte
	_ [unsafe.Sizeof(guid{}) - sizeGUID]byte
	_ [sizeGUID - unsafe.Sizeof(guid{})]byte
)

// Field offsets that matter for WM_NOTIFY and the dialogs.
var (
	_ [unsafe.Offsetof(nmListView{}.UChanged) - 40]byte
	_ [40 - unsafe.Offsetof(nmListView{}.UChanged)]byte
	_ [unsafe.Offsetof(nmListView{}.LParam) - 56]byte
	_ [56 - unsafe.Offsetof(nmListView{}.LParam)]byte
	_ [unsafe.Offsetof(openFileName{}.Flags) - 96]byte
	_ [96 - unsafe.Offsetof(openFileName{}.Flags)]byte
	_ [unsafe.Offsetof(lvItem{}.LParam) - 40]byte
	_ [40 - unsafe.Offsetof(lvItem{}.LParam)]byte
	_ [unsafe.Offsetof(nonClientMetrics{}.MessageFont) - 408]byte
	_ [408 - unsafe.Offsetof(nonClientMetrics{}.MessageFont)]byte
	_ [unsafe.Offsetof(msg{}.Pt) - 36]byte
	_ [36 - unsafe.Offsetof(msg{}.Pt)]byte
)

// ---------------------------------------------------------------- helpers

// utf16z converts s to a NUL-terminated UTF-16 string (NULs inside s are dropped).
func utf16z(s string) []uint16 {
	u := utf16.Encode([]rune(s))
	out := make([]uint16, 0, len(u)+1)
	for _, c := range u {
		if c != 0 {
			out = append(out, c)
		}
	}
	return append(out, 0)
}

// wstr returns a pointer to a NUL-terminated UTF-16 copy of s.
func wstr(s string) *uint16 { return &utf16z(s)[0] }

// wstrToString reads a NUL-terminated UTF-16 string that Windows allocated.
func wstrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), 2*n)) != 0 {
		n++
	}
	return string(utf16.Decode(unsafe.Slice(p, n)))
}

// lparamPtr reinterprets a message parameter that holds a pointer.
func lparamPtr(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

func loword(v uintptr) uint32 { return uint32(v & 0xFFFF) }
func hiword(v uintptr) uint32 { return uint32((v >> 16) & 0xFFFF) }

func rgb(r, g, b byte) uint32 { return uint32(r) | uint32(g)<<8 | uint32(b)<<16 }

func sendMessage(h uintptr, m uint32, w, l uintptr) uintptr {
	r, _, _ := pSendMessageW.Call(h, uintptr(m), w, l)
	return r
}

// sendMessagePtr sends a message whose lParam points to Go memory.
func sendMessagePtr(h uintptr, m uint32, w uintptr, l unsafe.Pointer) uintptr {
	r, _, _ := pSendMessageW.Call(h, uintptr(m), w, uintptr(l))
	return r
}

func setText(h uintptr, s string) {
	p := utf16z(s)
	pSetWindowTextW.Call(h, uintptr(unsafe.Pointer(&p[0])))
}

func getText(h uintptr) string {
	n, _, _ := pGetWindowTextLengthW.Call(h)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	r, _, _ := pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return string(utf16.Decode(buf[:r]))
}

func enableWindow(h uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	pEnableWindow.Call(h, v)
}

func isChecked(h uintptr) bool { return sendMessage(h, bmGetCheck, 0, 0) == bstChecked }

func setChecked(h uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = bstChecked
	}
	sendMessage(h, bmSetCheck, v, 0)
}

func setTimer(h uintptr, id, ms uintptr) { pSetTimer.Call(h, id, ms, 0) }
func killTimer(h uintptr, id uintptr)    { pKillTimer.Call(h, id) }

func sysColor(i uintptr) uint32 {
	r, _, _ := pGetSysColor.Call(i)
	return uint32(r)
}

func sysMetric(i uintptr) int {
	r, _, _ := pGetSystemMetrics.Call(i)
	return int(int32(r))
}

func messageBox(owner uintptr, text, caption string, flags uint32) int {
	t, c := utf16z(text), utf16z(caption)
	r, _, _ := pMessageBoxW.Call(owner, uintptr(unsafe.Pointer(&t[0])), uintptr(unsafe.Pointer(&c[0])), uintptr(flags))
	return int(r)
}

func getClientRect(h uintptr) rect {
	var rc rect
	pGetClientRect.Call(h, uintptr(unsafe.Pointer(&rc)))
	return rc
}

func moveWindow(h uintptr, x, y, w, hh int) {
	pSetWindowPos.Call(h, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(hh), swpNoZOrder|swpNoActivate)
}

func deleteObject(h uintptr) {
	if h != 0 {
		pDeleteObject.Call(h)
	}
}

func mulDiv(a, b, c int) int {
	if c == 0 {
		return a
	}
	v := int64(a) * int64(b)
	if v >= 0 {
		return int((v + int64(c)/2) / int64(c))
	}
	return int((v - int64(c)/2) / int64(c))
}

// hresultFailed reports a failed HRESULT (only the low 32 bits are defined).
func hresultFailed(r uintptr) bool { return int32(uint32(r)) < 0 }
