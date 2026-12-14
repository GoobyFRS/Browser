//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// Window and control styles used by the native chrome.
const (
	wsOverlappedWindow = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsClipChildren     = 0x02000000
	wsClipSiblings     = 0x04000000
	wsTabStop          = 0x00010000
	bsOwnerDraw        = 0x0000000B
	esAutoHScroll      = 0x00000080
	ssCenterImage      = 0x00000200
	ssCenter           = 0x00000001
	ssEndEllipsis      = 0x00004000
	cwUseDefault       = 0x80000000
	swShow             = 5
	idcArrow           = 32512
	nullPen            = 8
)

// Window messages handled by the native chrome.
const (
	wmDestroy         = 0x0002
	wmClose           = 0x0010
	mfPopup           = 0x00000010
	enKillFocus       = 0x0200
	bnClicked         = 0
	wmSize            = 0x0005
	wmSetFocus        = 0x0007
	wmEraseBkgnd      = 0x0014
	wmDrawItem        = 0x002B
	wmSetFont         = 0x0030
	wmKeyDown         = 0x0100
	wmChar            = 0x0102
	wmCommand         = 0x0111
	wmTimer           = 0x0113
	wmCtlColorEdit    = 0x0133
	wmCtlColorStatic  = 0x0138
	emSetMargins      = 0x00D3
	ecLeftRightMargin = 0x0003
	vkReturn          = 0x0D
	vkEscape          = 0x1B
	vkControl         = 0x11
	vkF5              = 0x74
	odsSelected       = 0x0001
	odsDisabled       = 0x0004
	odsFocus          = 0x0010
	dtCenterFlags     = 0x0001 | 0x0004 | 0x0020 | 0x0800 // center, vcenter, single line, no prefix
	dwmaDarkMode      = 20
	transparentMode   = 1
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	procRegisterClassEx     = user32.NewProc("RegisterClassExW")
	procCreateWindowEx      = user32.NewProc("CreateWindowExW")
	procDefWindowProc       = user32.NewProc("DefWindowProcW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procMoveWindow          = user32.NewProc("MoveWindow")
	procGetClientRect       = user32.NewProc("GetClientRect")
	procSetWindowText       = user32.NewProc("SetWindowTextW")
	procGetWindowTextLength = user32.NewProc("GetWindowTextLengthW")
	procGetWindowText       = user32.NewProc("GetWindowTextW")
	procInvalidateRect      = user32.NewProc("InvalidateRect")
	procSetTimer            = user32.NewProc("SetTimer")
	procKillTimer           = user32.NewProc("KillTimer")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procLoadCursor          = user32.NewProc("LoadCursorW")
	procFillRect            = user32.NewProc("FillRect")
	procDrawText            = user32.NewProc("DrawTextW")
	procDrawFocusRect       = user32.NewProc("DrawFocusRect")
	procSetFocus            = user32.NewProc("SetFocus")
	procGetFocus            = user32.NewProc("GetFocus")
	procCreateMenu          = user32.NewProc("CreateMenu")
	procCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	procAppendMenu          = user32.NewProc("AppendMenuW")
	procSetMenu             = user32.NewProc("SetMenu")
	procPostMessage         = user32.NewProc("PostMessageW")
	procSendMessage         = user32.NewProc("SendMessageW")
	procGetDlgCtrlID        = user32.NewProc("GetDlgCtrlID")
	procGetKeyState         = user32.NewProc("GetKeyState")
	procGetModuleHandle     = kernel32.NewProc("GetModuleHandleW")
	procCreateSolidBrush    = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject        = gdi32.NewProc("DeleteObject")
	procSetBkColor          = gdi32.NewProc("SetBkColor")
	procSetBkMode           = gdi32.NewProc("SetBkMode")
	procSetTextColor        = gdi32.NewProc("SetTextColor")
	procSelectObject        = gdi32.NewProc("SelectObject")
	procGetStockObject      = gdi32.NewProc("GetStockObject")
	procCreateFont          = gdi32.NewProc("CreateFontW")
	procPie                 = gdi32.NewProc("Pie")
	procSetWindowSubclass   = comctl32.NewProc("SetWindowSubclass")
	procDefSubclassProc     = comctl32.NewProc("DefSubclassProc")
	procDwmSetWindowAttrib  = dwmapi.NewProc("DwmSetWindowAttribute")
	windowProcedureCallback = syscall.NewCallback(dispatchWindowMessage)
	editSubclassCallback    = syscall.NewCallback(dispatchEditMessage)
)

type wndClassEx struct {
	size       uint32
	style      uint32
	windowProc uintptr
	classExtra int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSmall  uintptr
}

type rect struct {
	left, top, right, bottom int32
}

type drawItemStruct struct {
	controlType uint32
	controlID   uint32
	itemID      uint32
	itemAction  uint32
	itemState   uint32
	control     uintptr
	deviceCtx   uintptr
	bounds      rect
	itemData    uintptr
}

// rgb builds a GDI COLORREF.
func rgb(red, green, blue uint8) uintptr {
	return uintptr(red) | uintptr(green)<<8 | uintptr(blue)<<16
}

// pointerFromAddress reinterprets an address received in a window message.
func pointerFromAddress(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

func utf16Pointer(text string) *uint16 {
	pointer, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return nil
	}

	return pointer
}

func fillRect(deviceCtx uintptr, area rect, brush uintptr) {
	procFillRect.Call(deviceCtx, uintptr(unsafe.Pointer(&area)), brush)
}

func moveWindow(window uintptr, x, y, width, height int32) {
	procMoveWindow.Call(window, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 1)
}

func invalidate(window uintptr, erase bool) {
	var eraseFlag uintptr
	if erase {
		eraseFlag = 1
	}
	procInvalidateRect.Call(window, 0, eraseFlag)
}

func windowText(window uintptr) string {
	length, _, _ := procGetWindowTextLength.Call(window)
	if length == 0 {
		return ""
	}
	buffer := make([]uint16, length+1)
	procGetWindowText.Call(window, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))

	return syscall.UTF16ToString(buffer)
}

func setWindowText(window uintptr, text string) {
	procSetWindowText.Call(window, uintptr(unsafe.Pointer(utf16Pointer(text))))
}

func createControl(className string, text string, style uintptr, parent uintptr, identifier uintptr) uintptr {
	instance, _, _ := procGetModuleHandle.Call(0)
	handle, _, _ := procCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(utf16Pointer(className))),
		uintptr(unsafe.Pointer(utf16Pointer(text))),
		style|wsChild|wsVisible,
		0, 0, 0, 0,
		parent, identifier, instance, 0,
	)

	return handle
}

func createFont(height int32, faceName string) uintptr {
	font, _, _ := procCreateFont.Call(
		uintptr(height), 0, 0, 0,
		400, // normal weight
		0, 0, 0,
		1, // default charset
		0, 0,
		5, // ClearType quality
		0,
		uintptr(unsafe.Pointer(utf16Pointer(faceName))),
	)

	return font
}
