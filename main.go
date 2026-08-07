//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	appTitle   = "MSFS Livery Studio · Surface Designer · v0.5.1"
	appVersion = "0.5.1"
	canvasW    = 1024
	canvasH    = 1024
	partCount  = 12

	WM_CREATE            = 0x0001
	WM_DESTROY           = 0x0002
	WM_SIZE              = 0x0005
	WM_GETMINMAXINFO     = 0x0024
	WM_PAINT             = 0x000F
	WM_ERASEBKGND        = 0x0014
	WM_CLOSE             = 0x0010
	WM_COMMAND           = 0x0111
	WM_KEYDOWN           = 0x0100
	WM_LBUTTONDOWN       = 0x0201
	WM_LBUTTONUP         = 0x0202
	WM_MOUSEMOVE         = 0x0200
	WM_MOUSEWHEEL        = 0x020A
	WM_DROPFILES         = 0x0233
	WM_SETFONT           = 0x0030
	WM_CAPTURECHANGED    = 0x0215
	WM_APP_TASK_DONE     = 0x8001
	WM_APP_PREVIEW_READY = 0x8002
	WS_OVERLAPPEDWINDOW  = 0x00CF0000
	WS_VISIBLE           = 0x10000000
	WS_CHILD             = 0x40000000
	WS_TABSTOP           = 0x00010000
	ES_AUTOHSCROLL       = 0x0080
	CW_USEDEFAULT        = 0x80000000
	SW_HIDE              = 0
	SW_SHOW              = 5
	COLOR_WINDOW         = 5
	IDC_ARROW            = 32512
	IDI_APPLICATION      = 32512
	DT_LEFT              = 0x0000
	DT_CENTER            = 0x0001
	DT_RIGHT             = 0x0002
	DT_VCENTER           = 0x0004
	DT_SINGLELINE        = 0x0020
	DT_WORDBREAK         = 0x0010
	DT_END_ELLIPSIS      = 0x00008000
	DT_CALCRECT          = 0x00000400
	TRANSPARENT          = 1
	OPAQUE               = 2
	BI_RGB               = 0
	ANTIALIASED_QUALITY  = 4
	DIB_RGB_COLORS       = 0
	SRCCOPY              = 0x00CC0020
	OFN_FILEMUSTEXIST    = 0x00001000
	OFN_PATHMUSTEXIST    = 0x00000800
	OFN_EXPLORER         = 0x00080000
	CC_RGBINIT           = 0x00000001
	CC_FULLOPEN          = 0x00000002
	MK_LBUTTON           = 0x0001
	VK_DELETE            = 0x2E
	EM_SETMARGINS        = 0x00D3
	EC_LEFTMARGIN        = 0x0001
	EC_RIGHTMARGIN       = 0x0002

	ID_NEW        = 1001
	ID_LOAD       = 1002
	ID_SAVE       = 1003
	ID_EXPORT     = 1004
	ID_HELP       = 1005
	ID_TOOLS      = 1006
	ID_BRUSH      = 1010
	ID_ERASER     = 1011
	ID_BUCKET     = 1012
	ID_COLOR      = 1013
	ID_SMALL      = 1014
	ID_LARGE      = 1015
	ID_IMPORT     = 1020
	ID_DELETE     = 1021
	ID_COPY_LOGO  = 1022
	ID_UNDO       = 1023
	ID_MIRROR     = 1024
	ID_TAB_PAINT  = 1030
	ID_TAB_TEXT   = 1031
	ID_TAB_LOGO   = 1032
	ID_TEXT_APPLY = 1040
	ID_TEXT_SMALL = 1041
	ID_TEXT_LARGE = 1042
	ID_VIEW_2D    = 1050
	ID_VIEW_3D    = 1051
	ID_RESET_VIEW = 1052
	ID_NAME       = 2001
	ID_REG        = 2002
	ID_TEXT_INPUT = 2003
	ID_PART_BASE  = 3000
)

type POINT struct{ X, Y int32 }
type MINMAXINFO struct {
	Reserved, MaxSize, MaxPosition, MinTrackSize, MaxTrackSize POINT
}
type RECT struct{ Left, Top, Right, Bottom int32 }
type MSG struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             POINT
	LPrivate       uint32
}
type WNDCLASSEX struct {
	CbSize, Style                            uint32
	LpfnWndProc                              uintptr
	CbClsExtra, CbWndExtra                   int32
	HInstance, HIcon, HCursor, HbrBackground uintptr
	LpszMenuName, LpszClassName              *uint16
	HIconSm                                  uintptr
}
type PAINTSTRUCT struct {
	Hdc                  uintptr
	FErase               int32
	RcPaint              RECT
	FRestore, FIncUpdate int32
	RgbReserved          [32]byte
}
type BITMAPINFOHEADER struct {
	BiSize                           uint32
	BiWidth, BiHeight                int32
	BiPlanes, BiBitCount             uint16
	BiCompression, BiSizeImage       uint32
	BiXPelsPerMeter, BiYPelsPerMeter int32
	BiClrUsed, BiClrImportant        uint32
}
type BITMAPINFO struct {
	BmiHeader BITMAPINFOHEADER
	BmiColors [1]uint32
}
type OPENFILENAME struct {
	LStructSize                    uint32
	HwndOwner, HInstance           uintptr
	LpstrFilter, LpstrCustomFilter *uint16
	NMaxCustFilter, NFilterIndex   uint32
	LpstrFile                      *uint16
	NMaxFile                       uint32
	LpstrFileTitle                 *uint16
	NMaxFileTitle                  uint32
	LpstrInitialDir, LpstrTitle    *uint16
	Flags                          uint32
	NFileOffset, NFileExtension    uint16
	LpstrDefExt                    *uint16
	LCustData, LpfnHook            uintptr
	LpTemplateName                 *uint16
	PvReserved                     uintptr
	DwReserved, FlagsEx            uint32
}
type CHOOSECOLOR struct {
	LStructSize          uint32
	HwndOwner, HInstance uintptr
	RgbResult            uint32
	LpCustColors         *uint32
	Flags                uint32
	LCustData, LpfnHook  uintptr
	LpTemplateName       *uint16
}

//go:embed build/a380x_profile.zip
var a380xUVProfileZip []byte

type PartSpec struct {
	Name, Group, Short, Kind, ExportFile string
	Pair                                 int
}
type Logo struct {
	ID, PairID  string
	Kind        string
	Text        string
	FontPreset  string
	FontSize    int
	TextColor   color.RGBA
	Img, Scaled *image.RGBA
	X, Y, W, H  int
}
type PartState struct {
	Paint *image.RGBA
	Logos []Logo
}
type Snapshot struct {
	Part  int
	Paint *image.RGBA
	Logos []Logo
}
type UIHit struct {
	ID           int
	Rect         RECT
	Label, Style string
}
type TaskResult struct {
	Kind, Path, Message, Err string
	Img, Img2                *image.RGBA
	Part, Pair, X, Y         int
	Loaded                   []*image.RGBA
	LoadedManifest           *Manifest
}
type Manifest struct {
	Version, Name, Registration string
	CurrentPart                 int
	Mirror                      bool
	Parts                       []string
}

type App struct {
	hwnd, hInstance                                                             uintptr
	font, fontSmall, fontBold, fontTitle, fontTiny                              uintptr
	nameEdit, regEdit, textEdit                                                 uintptr
	parts                                                                       [partCount]PartSpec
	state                                                                       [partCount]PartState
	masks                                                                       [partCount]*image.Alpha
	bases                                                                       [partCount]*image.RGBA
	guides                                                                      [partCount]*image.RGBA
	currentPart                                                                 int
	brushColor                                                                  color.RGBA
	brushSize                                                                   int
	tool                                                                        string
	inspectorTab                                                                string
	textSize                                                                    int
	mirrorPaint                                                                 bool
	drawing, draggingLogo                                                       bool
	selectedLogo                                                                int
	dragOffsetX, dragOffsetY, lastX, lastY                                      int
	undo                                                                        []Snapshot
	status                                                                      string
	clientW, clientH                                                            int
	headerRect, leftPanel, rightPanel, canvasCard, canvasRect, actualCanvasRect RECT
	ui                                                                          []UIHit
	hoverID                                                                     int
	compositeCache                                                              [partCount]*image.RGBA
	displayCache                                                                [partCount]*image.RGBA
	displayBGRA                                                                 [partCount][]byte
	cacheDirty                                                                  [partCount]bool
	previewCache                                                                *image.RGBA
	previewBGRA                                                                 []byte
	previewDirty                                                                bool
	viewMode                                                                    string
	bakeMaps                                                                    [textureCount]*image.RGBA
	previewMesh                                                                 []PreviewTri
	preview3DCache                                                              *image.RGBA
	preview3DBGRA                                                               []byte
	preview3DDirty                                                              bool
	previewYaw, previewPitch, previewZoom                                       float64
	previewDragging                                                             bool
	previewLastX, previewLastY                                                  int
	previewColorsDirty                                                          bool
	previewTriColors                                                            []color.RGBA
	previewMu                                                                   sync.Mutex
	previewRenderRunning                                                        bool
	previewRequestSeq                                                           uint64
	previewRequestYaw, previewRequestPitch, previewRequestZoom                  float64
	previewRequestW, previewRequestH                                            int
	previewRequestColors                                                        []color.RGBA
	previewReadySeq                                                             uint64
	previewReadyImg                                                             *image.RGBA
	previewReadyBGRA                                                            []byte
	lastInvalidate                                                              time.Time
	busy                                                                        bool
	taskMu                                                                      sync.Mutex
	taskResult                                                                  TaskResult
}

var app App

var (
	user32                            = syscall.NewLazyDLL("user32.dll")
	gdi32                             = syscall.NewLazyDLL("gdi32.dll")
	kernel32                          = syscall.NewLazyDLL("kernel32.dll")
	comdlg32                          = syscall.NewLazyDLL("comdlg32.dll")
	shell32                           = syscall.NewLazyDLL("shell32.dll")
	procRegisterClassEx               = user32.NewProc("RegisterClassExW")
	procCreateWindowEx                = user32.NewProc("CreateWindowExW")
	procDefWindowProc                 = user32.NewProc("DefWindowProcW")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procUpdateWindow                  = user32.NewProc("UpdateWindow")
	procGetMessage                    = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessage               = user32.NewProc("DispatchMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procLoadCursor                    = user32.NewProc("LoadCursorW")
	procLoadIcon                      = user32.NewProc("LoadIconW")
	procBeginPaint                    = user32.NewProc("BeginPaint")
	procEndPaint                      = user32.NewProc("EndPaint")
	procGetClientRect                 = user32.NewProc("GetClientRect")
	procInvalidateRect                = user32.NewProc("InvalidateRect")
	procPostMessage                   = user32.NewProc("PostMessageW")
	procSetCapture                    = user32.NewProc("SetCapture")
	procReleaseCapture                = user32.NewProc("ReleaseCapture")
	procGetWindowText                 = user32.NewProc("GetWindowTextW")
	procMoveWindow                    = user32.NewProc("MoveWindow")
	procSetFocus                      = user32.NewProc("SetFocus")
	procSendMessage                   = user32.NewProc("SendMessageW")
	procMessageBox                    = user32.NewProc("MessageBoxW")
	procSetBkMode                     = gdi32.NewProc("SetBkMode")
	procSetBkColor                    = gdi32.NewProc("SetBkColor")
	procSetTextColor                  = gdi32.NewProc("SetTextColor")
	procCreateSolidBrush              = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject                  = gdi32.NewProc("DeleteObject")
	procFillRect                      = user32.NewProc("FillRect")
	procDrawText                      = user32.NewProc("DrawTextW")
	procStretchDIBits                 = gdi32.NewProc("StretchDIBits")
	procCreateFont                    = gdi32.NewProc("CreateFontW")
	procCreatePen                     = gdi32.NewProc("CreatePen")
	procSelectObject                  = gdi32.NewProc("SelectObject")
	procRoundRect                     = gdi32.NewProc("RoundRect")
	procCreateCompatibleDC            = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap        = gdi32.NewProc("CreateCompatibleBitmap")
	procCreateDIBSection              = gdi32.NewProc("CreateDIBSection")
	procDeleteDC                      = gdi32.NewProc("DeleteDC")
	procBitBlt                        = gdi32.NewProc("BitBlt")
	procChooseColor                   = comdlg32.NewProc("ChooseColorW")
	procGetOpenFileName               = comdlg32.NewProc("GetOpenFileNameW")
	procDragAcceptFiles               = shell32.NewProc("DragAcceptFiles")
	procDragQueryFile                 = shell32.NewProc("DragQueryFileW")
	procDragQueryPoint                = shell32.NewProc("DragQueryPoint")
	procDragFinish                    = shell32.NewProc("DragFinish")
	procGetModuleHandle               = kernel32.NewProc("GetModuleHandleW")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
)

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func utf16String(buf []uint16) string {
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return string(utf16.Decode(buf[:n]))
}
func loWord(v uintptr) int     { return int(v & 0xffff) }
func hiWord(v uintptr) int     { return int((v >> 16) & 0xffff) }
func signedWord(v uintptr) int { return int(int16(v & 0xffff)) }
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func cr(r, g, b uint8) uint32 { return uint32(r) | uint32(g)<<8 | uint32(b)<<16 }

func main() {
	defer func() {
		if r := recover(); r != nil {
			logCrash(fmt.Sprintf("fatal: %v\n%s", r, debug.Stack()))
			messageBox(0, "An application error occurred.\nCheck Documents\\MSFS Livery Studio\\Logs\\crash.log.", "MSFS Livery Studio", 0x10)
		}
	}()
	runApp()
}
func runApp() {
	enableDPIAwareness()
	app.initData()
	h, _, _ := procGetModuleHandle.Call(0)
	app.hInstance = h
	cn := u16("MSFSLiveryStudioV040")
	cur, _, _ := procLoadCursor.Call(0, IDC_ARROW)
	ico, _, _ := procLoadIcon.Call(0, IDI_APPLICATION)
	wc := WNDCLASSEX{CbSize: uint32(unsafe.Sizeof(WNDCLASSEX{})), LpfnWndProc: syscall.NewCallback(wndProc), HInstance: h, HIcon: ico, HCursor: cur, HbrBackground: uintptr(COLOR_WINDOW + 1), LpszClassName: cn, HIconSm: ico}
	if r, _, e := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		panic(e)
	}
	hwnd, _, e := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cn)), uintptr(unsafe.Pointer(u16(appTitle))), WS_OVERLAPPEDWINDOW|WS_VISIBLE, 40, 25, 1500, 900, 0, 0, h, 0)
	if hwnd == 0 {
		panic(e)
	}
	app.hwnd = hwnd
	procShowWindow.Call(hwnd, SW_SHOW)
	procUpdateWindow.Call(hwnd)
	if len(os.Args) > 1 && strings.EqualFold(filepath.Ext(os.Args[1]), ".mlsproj") {
		app.loadProject(os.Args[1])
	}
	var msg MSG
	for {
		ret, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func enableDPIAwareness() {
	// Prevent Windows display scaling from enlarging controls twice and clipping the UI.
	if err := procSetProcessDpiAwarenessContext.Find(); err == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 == -4
		procSetProcessDpiAwarenessContext.Call(^uintptr(3))
		return
	}
	if err := procSetProcessDPIAware.Find(); err == nil {
		procSetProcessDPIAware.Call()
	}
}

func (a *App) initData() {
	a.parts = [partCount]PartSpec{
		{"Body Left", "Body", "BODY LEFT", "body_left", "", 1},
		{"Body Right", "Body", "BODY RIGHT", "body_right", "", 0},
		{"Body Top", "Body", "BODY TOP", "body_top", "", -1},
		{"Body Bottom", "Body", "BODY BOTTOM", "body_bottom", "", -1},
		{"Tail Left", "Tail", "TAIL LEFT", "tail_left", "", 5},
		{"Tail Right", "Tail", "TAIL RIGHT", "tail_right", "", 4},
		{"Wings Top", "Wings", "WINGS TOP", "wings_top", "", -1},
		{"Wings Bottom", "Wings", "WINGS BOTTOM", "wings_bottom", "", -1},
		{"Engine 1", "Engines", "ENGINE 1", "engine_1", "", 11},
		{"Engine 2", "Engines", "ENGINE 2", "engine_2", "", 10},
		{"Engine 3", "Engines", "ENGINE 3", "engine_3", "", 9},
		{"Engine 4", "Engines", "ENGINE 4", "engine_4", "", 8},
	}
	loadedMasks, loadedGuides, bakeMaps, previewMesh, assetErr := loadEmbeddedA380XSurfaceAssets(a380xUVProfileZip)
	a.bakeMaps = bakeMaps
	a.previewMesh = previewMesh
	for i := 0; i < partCount; i++ {
		kind := a.parts[i].Kind
		mask := loadedMasks[kind]
		guide := loadedGuides[kind]
		if mask == nil {
			mask = createFullMask()
		}
		if guide == nil {
			guide = createGuideOverlay(mask)
		}
		a.masks[i] = mask
		a.bases[i] = createBasePaint(mask)
		a.guides[i] = guide
		a.state[i].Paint = cloneRGBA(a.bases[i])
		a.cacheDirty[i] = true
	}
	a.previewDirty = true
	a.preview3DDirty = true
	a.previewColorsDirty = true
	a.viewMode = "designer"
	a.previewYaw = -0.55
	a.previewPitch = -0.18
	a.previewZoom = 1.0
	a.brushColor = color.RGBA{28, 62, 110, 255}
	a.brushSize = 28
	a.tool = "brush"
	a.inspectorTab = "paint"
	a.textSize = 64
	a.selectedLogo = -1
	if assetErr != nil {
		a.status = "A380X surface profile fallback loaded: " + assetErr.Error()
	} else {
		a.status = "A380X surface projection profile loaded · UV is handled automatically"
	}
}

func loadEmbeddedA380XUVAssets() (map[string]*image.Alpha, map[string]*image.RGBA, error) {
	masks := make(map[string]*image.Alpha)
	guides := make(map[string]*image.RGBA)
	zr, err := zip.NewReader(bytes.NewReader(a380xUVProfileZip), int64(len(a380xUVProfileZip)))
	if err != nil {
		return masks, guides, err
	}
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		var kind string
		var target string
		if strings.HasPrefix(name, "A380X/masks/") && strings.HasSuffix(name, ".png") {
			kind = strings.TrimSuffix(filepath.Base(name), ".png")
			target = "mask"
		} else if strings.HasPrefix(name, "A380X/guides/") && strings.HasSuffix(name, ".png") {
			kind = strings.TrimSuffix(filepath.Base(name), ".png")
			target = "guide"
		} else {
			continue
		}
		r, openErr := f.Open()
		if openErr != nil {
			return masks, guides, openErr
		}
		im, _, decodeErr := image.Decode(r)
		r.Close()
		if decodeErr != nil {
			return masks, guides, decodeErr
		}
		if im.Bounds().Dx() != canvasW || im.Bounds().Dy() != canvasH {
			im = resizeNearest(toRGBA(im), canvasW, canvasH)
		}
		if target == "guide" {
			guides[kind] = toRGBA(im)
		} else {
			masks[kind] = imageToAlpha(im)
		}
	}
	if len(masks) != partCount || len(guides) != partCount {
		return masks, guides, fmt.Errorf("profile contains %d masks and %d guides", len(masks), len(guides))
	}
	return masks, guides, nil
}

func imageToAlpha(src image.Image) *image.Alpha {
	b := src.Bounds()
	out := image.NewAlpha(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, g, bl, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			v := uint8(((r + g + bl) / 3) >> 8)
			if uint8(a>>8) < v {
				v = uint8(a >> 8)
			}
			out.SetAlpha(x, y, color.Alpha{A: v})
		}
	}
	return out
}

func createFullMask() *image.Alpha {
	m := image.NewAlpha(image.Rect(0, 0, canvasW, canvasH))
	for i := range m.Pix {
		m.Pix[i] = 255
	}
	return m
}

func wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) (ret uintptr) {
	defer func() {
		if r := recover(); r != nil {
			logCrash(fmt.Sprintf("wnd msg=0x%X: %v\n%s", msg, r, debug.Stack()))
			app.status = "The application recovered from an error. Check the log."
			ret = 0
		}
	}()
	return wndProcCore(hwnd, msg, wParam, lParam)
}
func wndProcCore(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case WM_CREATE:
		app.hwnd = hwnd
		app.createControls()
		procDragAcceptFiles.Call(hwnd, 1)
		return 0
	case WM_GETMINMAXINFO:
		mmi := (*MINMAXINFO)(unsafe.Pointer(lParam))
		mmi.MinTrackSize = POINT{X: 1120, Y: 700}
		return 0
	case WM_SIZE:
		app.clientW = loWord(lParam)
		app.clientH = hiWord(lParam)
		app.layout()
		invalidateNow()
		return 0
	case WM_COMMAND:
		app.handleCommand(loWord(wParam))
		return 0
	case WM_PAINT:
		app.paintWindow()
		return 0
	case WM_ERASEBKGND:
		return 1
	case WM_LBUTTONDOWN:
		app.onMouseDown(signedWord(lParam), signedWord(lParam>>16))
		return 0
	case WM_MOUSEMOVE:
		app.onMouseMove(signedWord(lParam), signedWord(lParam>>16), (wParam&MK_LBUTTON) != 0)
		return 0
	case WM_LBUTTONUP:
		wasPreviewDrag := app.previewDragging
		app.drawing = false
		app.draggingLogo = false
		app.previewDragging = false
		procReleaseCapture.Call()
		app.previewDirty = true
		if wasPreviewDrag && app.viewMode == "3d" {
			app.request3DPreview(false)
		}
		invalidateNow()
		return 0
	case WM_CAPTURECHANGED:
		app.drawing = false
		app.draggingLogo = false
		return 0
	case WM_MOUSEWHEEL:
		app.onMouseWheel(signedWord(wParam>>16), signedWord(lParam), signedWord(lParam>>16))
		return 0
	case WM_KEYDOWN:
		if wParam == VK_DELETE {
			app.deleteSelectedLogo()
		}
		return 0
	case WM_DROPFILES:
		app.handleDrop(wParam)
		return 0
	case WM_APP_TASK_DONE:
		app.finishTask()
		return 0
	case WM_APP_PREVIEW_READY:
		app.apply3DPreviewResult()
		return 0
	case WM_CLOSE:
		if app.busy {
			messageBox(hwnd, "A save or image operation is in progress.", "Operation in progress", 0x40)
			return 0
		}
		if messageBox(hwnd, "Exit the application?", "MSFS Livery Studio", 0x24) == 6 {
			procDefWindowProc.Call(hwnd, WM_CLOSE, wParam, lParam)
		}
		return 0
	case WM_DESTROY:
		for _, f := range []uintptr{app.font, app.fontSmall, app.fontBold, app.fontTitle, app.fontTiny} {
			if f != 0 {
				procDeleteObject.Call(f)
			}
		}
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func (a *App) createControls() {
	mk := func(face string, size, weight int, italic bool) uintptr {
		iv := uintptr(0)
		if italic {
			iv = 1
		}
		f, _, _ := procCreateFont.Call(^uintptr(size-1), 0, 0, 0, uintptr(weight), iv, 0, 0, 1, 0, 0, ANTIALIASED_QUALITY, 0, uintptr(unsafe.Pointer(u16(face))))
		return f
	}
	a.font = mk("Segoe UI", 16, 500, false)
	a.fontSmall = mk("Segoe UI", 13, 500, false)
	a.fontBold = mk("Segoe UI", 17, 700, false)
	a.fontTitle = mk("Segoe UI", 24, 700, false)
	a.fontTiny = mk("Segoe UI", 12, 500, false)
	a.nameEdit, _, _ = procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(u16("EDIT"))), uintptr(unsafe.Pointer(u16(""))), WS_CHILD|WS_VISIBLE|WS_TABSTOP|ES_AUTOHSCROLL, 0, 0, 220, 34, a.hwnd, ID_NAME, a.hInstance, 0)
	a.regEdit, _, _ = procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(u16("EDIT"))), uintptr(unsafe.Pointer(u16(""))), WS_CHILD|WS_VISIBLE|WS_TABSTOP|ES_AUTOHSCROLL, 0, 0, 120, 34, a.hwnd, ID_REG, a.hInstance, 0)
	a.textEdit, _, _ = procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(u16("EDIT"))), uintptr(unsafe.Pointer(u16(""))), WS_CHILD|WS_TABSTOP|ES_AUTOHSCROLL, 0, 0, 220, 38, a.hwnd, ID_TEXT_INPUT, a.hInstance, 0)
	for _, h := range []uintptr{a.nameEdit, a.regEdit, a.textEdit} {
		procSendMessage.Call(h, WM_SETFONT, a.font, 1)
		m := uintptr(12 | (12 << 16))
		procSendMessage.Call(h, EM_SETMARGINS, EC_LEFTMARGIN|EC_RIGHTMARGIN, m)
	}
	procShowWindow.Call(a.textEdit, SW_HIDE)
}

func (a *App) layout() {
	w, h := a.clientW, a.clientH
	if w <= 0 || h <= 0 {
		return
	}
	headerH := 60
	statusH := 30
	leftW := 220
	rightW := 320
	if w >= 1600 {
		leftW = 230
		rightW = 334
	}
	gap := 12
	bottom := h - statusH
	a.headerRect = RECT{0, 0, int32(w), int32(headerH)}
	a.leftPanel = RECT{0, int32(headerH), int32(leftW), int32(bottom)}
	a.rightPanel = RECT{int32(w - rightW), int32(headerH), int32(w), int32(bottom)}
	a.canvasCard = RECT{int32(leftW + gap), int32(headerH + gap), int32(w - rightW - gap), int32(bottom - gap)}
	a.canvasRect = RECT{a.canvasCard.Left + 14, a.canvasCard.Top + 58, a.canvasCard.Right - 14, a.canvasCard.Bottom - 14}
	a.actualCanvasRect = fitRect(a.canvasRect, canvasW, canvasH)

	pad := 14
	rx := int(a.rightPanel.Left) + pad
	rw := rightW - pad*2
	// Compact project row: name and registration are side by side.
	nameW := int(float64(rw) * 0.65)
	regX := rx + nameW + 8
	regW := rw - nameW - 8
	procMoveWindow.Call(a.nameEdit, uintptr(rx), uintptr(int(a.rightPanel.Top)+50), uintptr(nameW), 34, 1)
	procMoveWindow.Call(a.regEdit, uintptr(regX), uintptr(int(a.rightPanel.Top)+50), uintptr(regW), 34, 1)

	a.ui = a.ui[:0]
	add := func(id int, r RECT, label, style string) { a.ui = append(a.ui, UIHit{id, r, label, style}) }
	// Compact top actions, always right aligned.
	x := w - 566
	add(ID_NEW, RECT{int32(x), 12, int32(x + 82), 48}, "New", "top")
	x += 90
	add(ID_LOAD, RECT{int32(x), 12, int32(x + 58), 48}, "Open", "top")
	x += 66
	add(ID_SAVE, RECT{int32(x), 12, int32(x + 58), 48}, "Save", "top")
	x += 66
	add(ID_EXPORT, RECT{int32(x), 10, int32(x + 108), 50}, "Export Livery", "primary")
	x += 116
	add(ID_TOOLS, RECT{int32(x), 12, int32(x + 96), 48}, "Package Tools", "top")
	x += 104
	add(ID_HELP, RECT{int32(x), 12, int32(x + 34), 48}, "?", "top")

	// Center view switcher. UV sheets stay hidden in the normal workflow.
	vx := int(a.canvasCard.Right) - 284
	vy := int(a.canvasCard.Top) + 12
	add(ID_VIEW_2D, RECT{int32(vx), int32(vy), int32(vx + 92), int32(vy + 32)}, "2D Designer", "tab")
	add(ID_VIEW_3D, RECT{int32(vx + 98), int32(vy), int32(vx + 188), int32(vy + 32)}, "3D Preview", "tab")
	add(ID_RESET_VIEW, RECT{int32(vx + 194), int32(vy), int32(vx + 270), int32(vy + 32)}, "Reset View", "secondary")

	// Compact aircraft surface list for high-DPI displays.
	lx := 12
	lw := leftW - 24
	y := headerH + 52
	lastGroup := ""
	for i, p := range a.parts {
		if p.Group != lastGroup {
			if lastGroup != "" {
				y += 2
			}
			lastGroup = p.Group
			y += 11
		}
		add(ID_PART_BASE+i, RECT{int32(lx), int32(y), int32(lx + lw), int32(y + 20)}, p.Name, "part")
		y += 22
	}

	tabY := int(a.rightPanel.Top) + 94
	third := (rw - 10) / 3
	add(ID_TAB_PAINT, RECT{int32(rx), int32(tabY), int32(rx + third), int32(tabY + 34)}, "Paint", "tab")
	add(ID_TAB_TEXT, RECT{int32(rx + third + 5), int32(tabY), int32(rx + 2*third + 5), int32(tabY + 34)}, "Text", "tab")
	add(ID_TAB_LOGO, RECT{int32(rx + 2*third + 10), int32(tabY), int32(rx + rw), int32(tabY + 34)}, "Logo", "tab")

	cy := tabY + 46
	switch a.inspectorTab {
	case "text":
		procShowWindow.Call(a.textEdit, SW_SHOW)
		procMoveWindow.Call(a.textEdit, uintptr(rx), uintptr(cy+20), uintptr(rw), 36, 1)
		cy += 66
		add(ID_COLOR, RECT{int32(rx), int32(cy), int32(rx + rw), int32(cy + 38)}, "Text Color", "color")
		cy += 46
		add(ID_TEXT_SMALL, RECT{int32(rx), int32(cy), int32(rx + 38), int32(cy + 36)}, "−", "square")
		add(ID_TEXT_LARGE, RECT{int32(rx + rw - 38), int32(cy), int32(rx + rw), int32(cy + 36)}, "+", "square")
		cy += 46
		add(ID_TEXT_APPLY, RECT{int32(rx), int32(cy), int32(rx + rw), int32(cy + 40)}, "Add / Apply Text", "primary")
		cy += 48
		add(ID_COPY_LOGO, RECT{int32(rx), int32(cy), int32(rx + rw), int32(cy + 38)}, "Duplicate to Opposite Side", "secondary")
		cy += 46
		add(ID_DELETE, RECT{int32(rx), int32(cy), int32(rx + rw), int32(cy + 38)}, "Delete Selected Item", "secondary")
		cy += 46
		add(ID_UNDO, RECT{int32(rx), int32(cy), int32(rx + rw), int32(cy + 38)}, "Undo", "secondary")
	case "logo":
		procShowWindow.Call(a.textEdit, SW_HIDE)
		add(ID_IMPORT, RECT{int32(rx), int32(cy), int32(rx + rw), int32(cy + 40)}, "Import PNG / JPG Logo", "primary")
		cy += 48
		add(ID_COPY_LOGO, RECT{int32(rx), int32(cy), int32(rx + rw), int32(cy + 38)}, "Duplicate to Opposite Side", "secondary")
		cy += 46
		add(ID_DELETE, RECT{int32(rx), int32(cy), int32(rx + rw), int32(cy + 38)}, "Delete Selected Logo", "secondary")
		cy += 46
		add(ID_UNDO, RECT{int32(rx), int32(cy), int32(rx + rw), int32(cy + 38)}, "Undo", "secondary")
	default:
		procShowWindow.Call(a.textEdit, SW_HIDE)
		add(ID_BRUSH, RECT{int32(rx), int32(cy), int32(rx + third), int32(cy + 36)}, "Brush", "tool")
		add(ID_ERASER, RECT{int32(rx + third + 5), int32(cy), int32(rx + 2*third + 5), int32(cy + 36)}, "Eraser", "tool")
		add(ID_BUCKET, RECT{int32(rx + 2*third + 10), int32(cy), int32(rx + rw), int32(cy + 36)}, "Fill", "tool")
		cy += 44
		add(ID_COLOR, RECT{int32(rx), int32(cy), int32(rx + rw), int32(cy + 38)}, "Choose Color", "color")
		cy += 46
		add(ID_SMALL, RECT{int32(rx), int32(cy), int32(rx + 38), int32(cy + 36)}, "−", "square")
		add(ID_LARGE, RECT{int32(rx + rw - 38), int32(cy), int32(rx + rw), int32(cy + 36)}, "+", "square")
		cy += 46
		add(ID_MIRROR, RECT{int32(rx), int32(cy), int32(rx + rw), int32(cy + 40)}, "Symmetry Painting", "toggle")
		cy += 48
		add(ID_UNDO, RECT{int32(rx), int32(cy), int32(rx + rw), int32(cy + 38)}, "Undo", "secondary")
	}
}
func fitRect(r RECT, iw, ih int) RECT {
	rw, rh := int(r.Right-r.Left), int(r.Bottom-r.Top)
	s := math.Min(float64(rw-24)/float64(iw), float64(rh-24)/float64(ih))
	if s <= 0 {
		s = 1
	}
	w, h := int(float64(iw)*s), int(float64(ih)*s)
	x := int(r.Left) + (rw-w)/2
	y := int(r.Top) + (rh-h)/2
	return RECT{int32(x), int32(y), int32(x + w), int32(y + h)}
}

func (a *App) handleCommand(id int) {
	if id >= ID_PART_BASE && id < ID_PART_BASE+partCount {
		a.currentPart = id - ID_PART_BASE
		a.selectedLogo = -1
		a.previewDirty = true
		a.status = a.parts[a.currentPart].Name + " selected"
		invalidateNow()
		return
	}
	switch id {
	case ID_VIEW_2D:
		a.viewMode = "designer"
		a.status = "2D Surface Designer · game textures are generated automatically on export"
		invalidateNow()
	case ID_VIEW_3D:
		a.viewMode = "3d"
		a.preview3DDirty = true
		a.status = "3D Preview · rendering in background · drag to orbit · mouse wheel to zoom"
		a.request3DPreview(false)
		invalidateNow()
	case ID_RESET_VIEW:
		a.previewYaw = -0.55
		a.previewPitch = -0.18
		a.previewZoom = 1.0
		a.preview3DDirty = true
		a.status = "3D view reset"
		if a.viewMode == "3d" {
			a.request3DPreview(false)
		}
		invalidateNow()
	case ID_TAB_PAINT:
		a.inspectorTab = "paint"
		a.layout()
		a.status = "Paint tools"
		invalidateNow()
	case ID_TAB_TEXT:
		a.inspectorTab = "text"
		a.layout()
		a.status = "Text tools · Enter text and add it."
		invalidateNow()
	case ID_TAB_LOGO:
		a.inspectorTab = "logo"
		a.layout()
		a.status = "Logo tools · Import a PNG or JPG."
		invalidateNow()
	case ID_TEXT_SMALL:
		if a.textSize > 12 {
			a.textSize -= 4
		}
		a.status = fmt.Sprintf("Text size %d px", a.textSize)
		invalidate()
	case ID_TEXT_LARGE:
		if a.textSize < 240 {
			a.textSize += 4
		}
		a.status = fmt.Sprintf("Text size %d px", a.textSize)
		invalidate()
	case ID_TEXT_APPLY:
		a.addOrUpdateText()
	case ID_NEW:
		if messageBox(a.hwnd, "Clear the current design and start a new project?", "New Project", 0x24) == 6 {
			a.reset()
		}
	case ID_BRUSH:
		a.tool = "brush"
		a.status = "Brush tool"
		invalidate()
	case ID_ERASER:
		a.tool = "eraser"
		a.status = "Eraser tool"
		invalidate()
	case ID_BUCKET:
		a.tool = "bucket"
		a.status = "Fill tool"
		invalidate()
	case ID_COLOR:
		if c, ok := chooseColor(a.hwnd, a.brushColor); ok {
			a.brushColor = c
			a.status = fmt.Sprintf("Color #%02X%02X%02X", c.R, c.G, c.B)
			invalidate()
		}
	case ID_SMALL:
		if a.brushSize > 4 {
			a.brushSize -= 4
		}
		a.status = fmt.Sprintf("Brush size %d px", a.brushSize)
		invalidate()
	case ID_LARGE:
		if a.brushSize < 140 {
			a.brushSize += 4
		}
		a.status = fmt.Sprintf("Brush size %d px", a.brushSize)
		invalidate()
	case ID_MIRROR:
		a.mirrorPaint = !a.mirrorPaint
		if a.mirrorPaint {
			a.status = "Symmetry painting enabled"
		} else {
			a.status = "Symmetry painting disabled"
		}
		invalidate()
	case ID_IMPORT:
		if p := openFile(a.hwnd, "Select Logo Image", "Image Files\x00*.png;*.jpg;*.jpeg\x00PNG Files\x00*.png\x00All Files\x00*.*\x00\x00"); p != "" {
			a.importLogo(p, canvasW/2, canvasH/2)
		}
	case ID_COPY_LOGO:
		a.copySelectedLogoToPair()
	case ID_DELETE:
		a.deleteSelectedLogo()
	case ID_UNDO:
		a.undoAction()
	case ID_SAVE:
		a.saveProject()
	case ID_LOAD:
		if p := openFile(a.hwnd, "Open Project", "Livery Studio Projects\x00*.mlsproj\x00All Files\x00*.*\x00\x00"); p != "" {
			a.loadProject(p)
		}
	case ID_EXPORT:
		a.exportLivery()
	case ID_TOOLS:
		openToolsWindow(a.hwnd)
	case ID_HELP:
		messageBox(a.hwnd, "• Paint the clean aircraft surface views — no texture-sheet editing is required.\n• Switch to 3D Preview to orbit the A380X and inspect the current design.\n• Add text and logos using the empty input fields.\n• Opposite-side duplication keeps text and logos readable.\n• Export Livery automatically generates the internal game texture sources.\n• Package Tools can build the simulator package and update layout.json.\n\n3D Preview and automatic surface projection are alpha features in v0.5.1. The preview renderer now runs in the background to keep the UI responsive.", "Help", 0x40)
	}
}

func (a *App) reset() {
	a.undo = nil
	a.selectedLogo = -1
	for i := 0; i < partCount; i++ {
		a.state[i].Paint = cloneRGBA(a.bases[i])
		a.state[i].Logos = nil
		a.markDirty(i)
	}
	a.previewDirty = true
	a.status = "Created a new project."
	invalidateNow()
}
func (a *App) onMouseDown(mx, my int) {
	if a.busy {
		a.status = "An operation is in progress. Edit after it finishes."
		invalidate()
		return
	}
	if id := a.hitUI(mx, my); id != 0 {
		a.handleCommand(id)
		return
	}
	if a.viewMode == "3d" && pointIn(a.canvasRect, mx, my) {
		a.previewDragging = true
		a.previewLastX, a.previewLastY = mx, my
		procSetCapture.Call(a.hwnd)
		return
	}
	x, y, ok := a.screenToCanvas(mx, my)
	if !ok {
		return
	}
	procSetFocus.Call(a.hwnd)
	if idx := a.hitLogo(x, y); idx >= 0 {
		a.pushUndo(a.currentPart)
		a.selectedLogo = idx
		l := a.state[a.currentPart].Logos[idx]
		if l.Kind == "text" {
			a.inspectorTab = "text"

			if l.FontSize > 0 {
				a.textSize = l.FontSize
			}
			setWindowText(a.textEdit, l.Text)
		} else {
			a.inspectorTab = "logo"
		}
		a.layout()
		a.dragOffsetX = x - l.X
		a.dragOffsetY = y - l.Y
		a.draggingLogo = true
		procSetCapture.Call(a.hwnd)
		a.status = "Moving selected item · Use the mouse wheel to resize"
		invalidate()
		return
	}
	a.selectedLogo = -1
	if a.masks[a.currentPart].AlphaAt(x, y).A == 0 {
		invalidate()
		return
	}
	a.pushUndo(a.currentPart)
	if a.tool == "bucket" {
		p := a.currentPart
		pair := -1
		base := cloneRGBA(a.state[p].Paint)
		var pairBase *image.RGBA
		if a.mirrorPaint && a.parts[p].Pair >= 0 {
			pair = a.parts[p].Pair
			pairBase = cloneRGBA(a.state[pair].Paint)
		}
		a.busy = true
		a.status = "Filling area…"
		invalidateNow()
		go func() {
			floodFill(base, a.masks[p], x, y, a.brushColor)
			if pair >= 0 && pairBase != nil {
				mx := x
				floodFill(pairBase, a.masks[pair], mx, y, a.brushColor)
			}
			a.postTaskResult(TaskResult{Kind: "fill", Img: base, Img2: pairBase, Part: p, Pair: pair})
		}()
		return
	}
	a.drawing = true
	procSetCapture.Call(a.hwnd)
	a.lastX = x
	a.lastY = y
	a.drawStroke(x, y, x, y)
	invalidate()
}
func (a *App) onMouseMove(mx, my int, pressed bool) {
	id := a.hitUI(mx, my)
	if id != a.hoverID {
		a.hoverID = id
		invalidate()
	}
	if !pressed {
		return
	}
	if a.viewMode == "3d" && a.previewDragging {
		dx, dy := mx-a.previewLastX, my-a.previewLastY
		a.previewLastX, a.previewLastY = mx, my
		a.previewYaw += float64(dx) * 0.012
		a.previewPitch += float64(dy) * 0.010
		if a.previewPitch < -1.35 {
			a.previewPitch = -1.35
		}
		if a.previewPitch > 1.35 {
			a.previewPitch = 1.35
		}
		a.preview3DDirty = true
		a.request3DPreview(true)
		invalidate()
		return
	}
	x, y, ok := a.screenToCanvas(mx, my)
	if !ok {
		return
	}
	if a.draggingLogo && a.selectedLogo >= 0 && a.selectedLogo < len(a.state[a.currentPart].Logos) {
		l := &a.state[a.currentPart].Logos[a.selectedLogo]
		l.X = x - a.dragOffsetX
		l.Y = y - a.dragOffsetY
		a.syncPairedLogo(l)
		a.markDirty(a.currentPart)
		invalidate()
		return
	}
	if a.drawing {
		a.drawStroke(a.lastX, a.lastY, x, y)
		a.lastX = x
		a.lastY = y
		invalidate()
	}
}
func (a *App) onMouseWheel(delta, sx, sy int) {
	if a.viewMode == "3d" {
		if delta > 0 {
			a.previewZoom *= 1.10
		} else {
			a.previewZoom *= 0.91
		}
		if a.previewZoom < 0.55 {
			a.previewZoom = 0.55
		}
		if a.previewZoom > 2.4 {
			a.previewZoom = 2.4
		}
		a.preview3DDirty = true
		a.status = fmt.Sprintf("3D zoom %.0f%%", a.previewZoom*100)
		a.request3DPreview(false)
		invalidate()
		return
	}
	if a.selectedLogo < 0 || a.selectedLogo >= len(a.state[a.currentPart].Logos) {
		return
	}
	l := &a.state[a.currentPart].Logos[a.selectedLogo]
	factor := 1.08
	if delta < 0 {
		factor = .92
	}
	nw := maxInt(12, int(float64(l.W)*factor))
	nh := maxInt(12, int(float64(l.H)*factor))
	cx, cy := l.X+l.W/2, l.Y+l.H/2
	l.W, l.H = nw, nh
	l.X, l.Y = cx-nw/2, cy-nh/2
	l.Scaled = nil
	a.syncPairedLogo(l)
	a.markDirty(a.currentPart)
	a.status = fmt.Sprintf("Item size %d × %d", nw, nh)
	invalidate()
}
func (a *App) screenToCanvas(mx, my int) (int, int, bool) {
	r := a.actualCanvasRect
	if !pointIn(r, mx, my) {
		return 0, 0, false
	}
	x := int(float64(mx-int(r.Left)) * canvasW / float64(r.Right-r.Left))
	y := int(float64(my-int(r.Top)) * canvasH / float64(r.Bottom-r.Top))
	return minInt(canvasW-1, maxInt(0, x)), minInt(canvasH-1, maxInt(0, y)), true
}
func (a *App) drawStroke(x0, y0, x1, y1 int) {
	steps := maxInt(abs(x1-x0), abs(y1-y0))
	if steps < 1 {
		steps = 1
	}
	col := a.brushColor
	if a.tool == "eraser" {
		col = color.RGBA{248, 250, 252, 255}
	}
	p := a.currentPart
	pair := a.parts[p].Pair
	for i := 0; i <= steps; i++ {
		x := x0 + (x1-x0)*i/steps
		y := y0 + (y1-y0)*i/steps
		paintCircle(a.state[p].Paint, a.masks[p], x, y, a.brushSize/2, col)
		if a.mirrorPaint && pair >= 0 {
			mx := x
			paintCircle(a.state[pair].Paint, a.masks[pair], mx, y, a.brushSize/2, col)
		}
	}
	a.markDirty(p)
	if a.mirrorPaint && pair >= 0 {
		a.markDirty(pair)
	}
}
func (a *App) applyMirrorFill(x, y int) {
	if !a.mirrorPaint {
		return
	}
	pair := a.parts[a.currentPart].Pair
	if pair < 0 {
		return
	}
	mx := x
	floodFill(a.state[pair].Paint, a.masks[pair], mx, y, a.brushColor)
	a.markDirty(pair)
}
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
func (a *App) hitLogo(x, y int) int {
	ls := a.state[a.currentPart].Logos
	for i := len(ls) - 1; i >= 0; i-- {
		l := ls[i]
		if x >= l.X && x < l.X+l.W && y >= l.Y && y < l.Y+l.H {
			return i
		}
	}
	return -1
}
func (a *App) deleteSelectedLogo() {
	if a.selectedLogo < 0 || a.selectedLogo >= len(a.state[a.currentPart].Logos) {
		a.status = "No logo is selected."
		invalidate()
		return
	}
	a.pushUndo(a.currentPart)
	l := a.state[a.currentPart].Logos[a.selectedLogo]
	a.state[a.currentPart].Logos = append(a.state[a.currentPart].Logos[:a.selectedLogo], a.state[a.currentPart].Logos[a.selectedLogo+1:]...)
	if l.PairID != "" {
		a.removeLogoByID(l.PairID)
	}
	a.selectedLogo = -1
	a.markDirty(a.currentPart)
	a.previewDirty = true
	a.status = "Deleted the selected item."
	invalidateNow()
}
func (a *App) removeLogoByID(id string) {
	for p := 0; p < partCount; p++ {
		for i, l := range a.state[p].Logos {
			if l.ID == id {
				a.state[p].Logos = append(a.state[p].Logos[:i], a.state[p].Logos[i+1:]...)
				a.markDirty(p)
				return
			}
		}
	}
}
func (a *App) copySelectedLogoToPair() {
	if a.selectedLogo < 0 || a.selectedLogo >= len(a.state[a.currentPart].Logos) {
		a.status = "Select a logo or text item first."
		invalidate()
		return
	}
	pair := a.parts[a.currentPart].Pair
	if pair < 0 {
		a.status = "This part has no matching opposite-side part."
		invalidate()
		return
	}
	src := &a.state[a.currentPart].Logos[a.selectedLogo]
	if src.PairID != "" {
		a.status = "This item is already linked to an opposite-side item."
		invalidate()
		return
	}
	a.pushUndo(pair)
	nid := newID()
	pid := newID()
	src.ID = nid
	src.PairID = pid
	cp := *src
	cp.ID, cp.PairID = pid, nid
	cp.Img = cloneRGBA(src.Img)
	cp.Scaled = nil
	a.state[pair].Logos = append(a.state[pair].Logos, cp)
	a.markDirty(a.currentPart)
	a.markDirty(pair)
	a.previewDirty = true
	a.status = "Duplicated the selected item to the matching opposite-side position without mirroring it."
	invalidateNow()
}
func (a *App) syncPairedLogo(src *Logo) {
	if src.PairID == "" {
		return
	}
	for p := 0; p < partCount; p++ {
		for i := range a.state[p].Logos {
			l := &a.state[p].Logos[i]
			if l.ID == src.PairID {
				l.X, l.Y, l.W, l.H = src.X, src.Y, src.W, src.H
				l.Scaled = nil
				a.markDirty(p)
				return
			}
		}
	}
}
func (a *App) syncPairedContent(src *Logo) {
	if src.PairID == "" {
		return
	}
	for p := 0; p < partCount; p++ {
		for i := range a.state[p].Logos {
			l := &a.state[p].Logos[i]
			if l.ID == src.PairID {
				l.Kind, l.Text, l.FontPreset, l.FontSize, l.TextColor = src.Kind, src.Text, src.FontPreset, src.FontSize, src.TextColor
				l.Img = cloneRGBA(src.Img)
				l.Scaled = nil
				l.W, l.H = src.W, src.H
				a.markDirty(p)
				return
			}
		}
	}
}

func (a *App) addOrUpdateText() {
	text := a.getText(a.textEdit)
	if text == "" {
		a.status = "Enter text."
		invalidate()
		return
	}
	img, err := renderTextGDI(text, a.textSize, a.brushColor)
	if err != nil {
		a.status = "Failed to create text: " + err.Error()
		messageBox(a.hwnd, err.Error(), "Text Error", 0x10)
		invalidate()
		return
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	p := a.currentPart
	if a.selectedLogo >= 0 && a.selectedLogo < len(a.state[p].Logos) && a.state[p].Logos[a.selectedLogo].Kind == "text" {
		a.pushUndo(p)
		l := &a.state[p].Logos[a.selectedLogo]
		cx, cy := l.X+l.W/2, l.Y+l.H/2
		l.Kind, l.Text, l.FontPreset, l.FontSize, l.TextColor = "text", text, "standard", a.textSize, a.brushColor
		l.Img, l.Scaled, l.W, l.H = img, nil, w, h
		l.X, l.Y = cx-w/2, cy-h/2
		a.syncPairedContent(l)
		a.status = "Updated the selected text."
	} else {
		a.pushUndo(p)
		id := newID()
		a.state[p].Logos = append(a.state[p].Logos, Logo{ID: id, Kind: "text", Text: text, FontPreset: "standard", FontSize: a.textSize, TextColor: a.brushColor, Img: img, X: (canvasW - w) / 2, Y: (canvasH - h) / 2, W: w, H: h})
		a.selectedLogo = len(a.state[p].Logos) - 1
		a.status = "Added text. Drag to move it and use the mouse wheel to resize it."
	}
	a.markDirty(p)
	a.previewDirty = true
	invalidateNow()
}

func newID() string { return strconv.FormatInt(time.Now().UnixNano(), 36) }

func (a *App) importLogo(path string, cx, cy int) {
	if a.busy {
		a.status = "An operation is already in progress."
		invalidate()
		return
	}
	st, err := os.Stat(path)
	if err != nil {
		messageBox(a.hwnd, err.Error(), "Image Error", 0x10)
		return
	}
	if st.Size() > 120*1024*1024 {
		messageBox(a.hwnd, "The image is too large. Use a file smaller than 120 MB.", "Image Error", 0x10)
		return
	}
	part := a.currentPart
	a.busy = true
	a.status = "Importing logo…"
	invalidateNow()
	go func() {
		f, e := os.Open(path)
		if e != nil {
			a.postTaskResult(TaskResult{Kind: "import", Err: e.Error()})
			return
		}
		defer f.Close()
		cfg, _, e := image.DecodeConfig(f)
		if e != nil {
			a.postTaskResult(TaskResult{Kind: "import", Err: e.Error()})
			return
		}
		if int64(cfg.Width)*int64(cfg.Height) > 25_000_000 {
			a.postTaskResult(TaskResult{Kind: "import", Err: "The image is too large. Use an image with no more than 25 million pixels."})
			return
		}
		f.Seek(0, 0)
		im, _, e := image.Decode(f)
		if e != nil {
			a.postTaskResult(TaskResult{Kind: "import", Err: e.Error()})
			return
		}
		a.postTaskResult(TaskResult{Kind: "import", Img: toRGBA(im), Part: part, X: cx, Y: cy})
	}()
}
func (a *App) handleDrop(hdrop uintptr) {
	defer procDragFinish.Call(hdrop)
	var pt POINT
	procDragQueryPoint.Call(hdrop, uintptr(unsafe.Pointer(&pt)))
	n, _, _ := procDragQueryFile.Call(hdrop, 0xFFFFFFFF, 0, 0)
	if n == 0 {
		return
	}
	buf := make([]uint16, 1024)
	procDragQueryFile.Call(hdrop, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	x, y, ok := a.screenToCanvas(int(pt.X), int(pt.Y))
	if !ok {
		x, y = canvasW/2, canvasH/2
	}
	a.importLogo(utf16String(buf), x, y)
}
func (a *App) pushUndo(part int) {
	if part < 0 || part >= partCount {
		return
	}
	a.undo = append(a.undo, Snapshot{Part: part, Paint: cloneRGBA(a.state[part].Paint), Logos: cloneLogos(a.state[part].Logos)})
	if len(a.undo) > 20 {
		a.undo = a.undo[len(a.undo)-20:]
	}
}
func (a *App) undoAction() {
	if len(a.undo) == 0 {
		a.status = "Nothing to undo."
		invalidate()
		return
	}
	s := a.undo[len(a.undo)-1]
	a.undo = a.undo[:len(a.undo)-1]
	a.state[s.Part].Paint = s.Paint
	a.state[s.Part].Logos = s.Logos
	a.currentPart = s.Part
	a.selectedLogo = -1
	a.markDirty(s.Part)
	a.previewDirty = true
	a.status = "Undo"
	invalidateNow()
}

func (a *App) paintWindow() {
	var ps PAINTSTRUCT
	hdc, _, _ := procBeginPaint.Call(a.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(a.hwnd, uintptr(unsafe.Pointer(&ps)))
	r := RECT{}
	procGetClientRect.Call(a.hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := int(r.Right), int(r.Bottom)
	mem, _, _ := procCreateCompatibleDC.Call(hdc)
	bmp, _, _ := procCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
	old, _, _ := procSelectObject.Call(mem, bmp)
	defer func() { procSelectObject.Call(mem, old); procDeleteObject.Call(bmp); procDeleteDC.Call(mem) }()
	fill(mem, r, cr(244, 246, 248))
	fill(mem, a.headerRect, cr(255, 255, 255))
	fill(mem, RECT{0, a.headerRect.Bottom - 1, a.headerRect.Right, a.headerRect.Bottom}, cr(224, 229, 235))
	roundFill(mem, RECT{16, 10, 54, 48}, 10, cr(15, 23, 42), cr(15, 23, 42))
	textFont(mem, "LS", RECT{16, 10, 54, 48}, DT_CENTER|DT_VCENTER|DT_SINGLELINE, cr(255, 255, 255), a.fontBold)
	textFont(mem, "MSFS Livery Studio", RECT{66, 6, 330, 32}, DT_LEFT|DT_VCENTER|DT_SINGLELINE, cr(17, 24, 39), a.fontTitle)
	textFont(mem, "A380X LIVERY DESIGNER", RECT{68, 30, 330, 52}, DT_LEFT|DT_VCENTER|DT_SINGLELINE, cr(107, 119, 140), a.fontTiny)
	// left panel
	fill(mem, a.leftPanel, cr(15, 23, 42))
	textFont(mem, "AIRCRAFT SURFACES", RECT{16, a.leftPanel.Top + 10, a.leftPanel.Right - 12, a.leftPanel.Top + 28}, DT_LEFT|DT_VCENTER|DT_SINGLELINE, cr(148, 163, 184), a.fontTiny)
	textFont(mem, "Surface Designer", RECT{16, a.leftPanel.Top + 26, a.leftPanel.Right - 12, a.leftPanel.Top + 50}, DT_LEFT|DT_VCENTER|DT_SINGLELINE, cr(248, 250, 252), a.fontBold)
	// canvas card
	roundFill(mem, a.canvasCard, 16, cr(255, 255, 255), cr(224, 229, 235))
	textFont(mem, a.parts[a.currentPart].Name, RECT{a.canvasCard.Left + 20, a.canvasCard.Top + 10, a.canvasCard.Right - 300, a.canvasCard.Top + 34}, DT_LEFT|DT_VCENTER|DT_SINGLELINE, cr(17, 24, 39), a.fontBold)
	if a.viewMode == "3d" {
		textFont(mem, "Live aircraft preview · drag to orbit · wheel to zoom", RECT{a.canvasCard.Left + 20, a.canvasCard.Top + 32, a.canvasCard.Right - 300, a.canvasCard.Top + 52}, DT_LEFT|DT_VCENTER|DT_SINGLELINE|DT_END_ELLIPSIS, cr(107, 119, 140), a.fontSmall)
	} else {
		textFont(mem, "Paint this clean aircraft surface — UV placement is automatic", RECT{a.canvasCard.Left + 20, a.canvasCard.Top + 32, a.canvasCard.Right - 300, a.canvasCard.Top + 52}, DT_LEFT|DT_VCENTER|DT_SINGLELINE|DT_END_ELLIPSIS, cr(107, 119, 140), a.fontSmall)
	}
	roundFill(mem, a.canvasRect, 13, cr(247, 249, 251), cr(224, 229, 235))
	if a.viewMode == "3d" {
		if a.preview3DCache != nil && len(a.preview3DBGRA) > 0 {
			pw, ph := a.preview3DCache.Bounds().Dx(), a.preview3DCache.Bounds().Dy()
			pr := fitRect(a.canvasRect, pw, ph)
			drawBGRA(mem, a.preview3DBGRA, pw, ph, pr)
		} else {
			textFont(mem, "Rendering 3D preview…", a.canvasRect, DT_CENTER|DT_VCENTER|DT_SINGLELINE, cr(107, 119, 140), a.fontBold)
		}
	} else {
		display, pix := a.getDisplay(a.currentPart)
		drawBGRA(mem, pix, display.Bounds().Dx(), display.Bounds().Dy(), a.actualCanvasRect)
		a.drawSelectedLogoOutline(mem)
	}
	// right panel
	fill(mem, a.rightPanel, cr(255, 255, 255))
	fill(mem, RECT{a.rightPanel.Left, a.rightPanel.Top, a.rightPanel.Left + 1, a.rightPanel.Bottom}, cr(224, 229, 235))
	pad := int32(14)
	rx := int(a.rightPanel.Left) + int(pad)
	rw := int(a.rightPanel.Right-a.rightPanel.Left) - int(pad*2)
	nameW := int(float64(rw) * 0.65)
	regX := rx + nameW + 8
	textFont(mem, "Livery Name", RECT{int32(rx), a.rightPanel.Top + 10, int32(rx + nameW), a.rightPanel.Top + 30}, DT_LEFT|DT_VCENTER|DT_SINGLELINE, cr(71, 85, 105), a.fontTiny)
	textFont(mem, "Registration", RECT{int32(regX), a.rightPanel.Top + 10, int32(rx + rw), a.rightPanel.Top + 30}, DT_LEFT|DT_VCENTER|DT_SINGLELINE, cr(71, 85, 105), a.fontTiny)
	roundFill(mem, RECT{int32(rx), a.rightPanel.Top + 48, int32(rx + nameW), a.rightPanel.Top + 86}, 8, cr(255, 255, 255), cr(203, 213, 225))
	roundFill(mem, RECT{int32(regX), a.rightPanel.Top + 48, int32(rx + rw), a.rightPanel.Top + 86}, 8, cr(255, 255, 255), cr(203, 213, 225))
	for _, b := range a.ui {
		a.drawUIButton(mem, b)
	}

	tabY := int(a.rightPanel.Top) + 94
	contentY := tabY + 46
	switch a.inspectorTab {
	case "text":
		textFont(mem, "Text", RECT{int32(rx), int32(contentY), int32(rx + rw), int32(contentY + 18)}, DT_LEFT|DT_VCENTER|DT_SINGLELINE, cr(71, 85, 105), a.fontTiny)
		roundFill(mem, RECT{int32(rx), int32(contentY + 18), int32(rx + rw), int32(contentY + 58)}, 8, cr(255, 255, 255), cr(203, 213, 225))
		swY := contentY + 66
		roundFill(mem, RECT{int32(rx + 10), int32(swY + 2), int32(rx + 40), int32(swY + 32)}, 15, cr(a.brushColor.R, a.brushColor.G, a.brushColor.B), cr(224, 229, 235))
		textFont(mem, fmt.Sprintf("#%02X%02X%02X", a.brushColor.R, a.brushColor.G, a.brushColor.B), RECT{int32(rx + 50), int32(swY), int32(rx + rw - 8), int32(swY + 34)}, DT_LEFT|DT_VCENTER|DT_SINGLELINE, cr(51, 65, 85), a.fontSmall)
		textFont(mem, fmt.Sprintf("%d px", a.textSize), RECT{int32(rx + 42), int32(contentY + 112), int32(rx + rw - 42), int32(contentY + 148)}, DT_CENTER|DT_VCENTER|DT_SINGLELINE, cr(17, 24, 39), a.fontBold)
	case "logo":
		textFont(mem, "Import an image, then move it on the canvas.", RECT{int32(rx), int32(contentY + 188), int32(rx + rw), int32(contentY + 220)}, DT_CENTER|DT_VCENTER|DT_WORDBREAK, cr(107, 119, 140), a.fontSmall)
		textFont(mem, "Wheel: Resize  ·  Delete: Remove", RECT{int32(rx), int32(contentY + 220), int32(rx + rw), int32(contentY + 246)}, DT_CENTER|DT_VCENTER|DT_SINGLELINE, cr(107, 119, 140), a.fontTiny)
	default:
		swY := contentY + 44
		roundFill(mem, RECT{int32(rx + 10), int32(swY + 2), int32(rx + 40), int32(swY + 32)}, 15, cr(a.brushColor.R, a.brushColor.G, a.brushColor.B), cr(224, 229, 235))
		textFont(mem, fmt.Sprintf("#%02X%02X%02X", a.brushColor.R, a.brushColor.G, a.brushColor.B), RECT{int32(rx + 50), int32(swY), int32(rx + rw - 8), int32(swY + 34)}, DT_LEFT|DT_VCENTER|DT_SINGLELINE, cr(51, 65, 85), a.fontSmall)
		textFont(mem, fmt.Sprintf("%d px", a.brushSize), RECT{int32(rx + 42), int32(contentY + 90), int32(rx + rw - 42), int32(contentY + 126)}, DT_CENTER|DT_VCENTER|DT_SINGLELINE, cr(17, 24, 39), a.fontBold)
	}
	if a.selectedLogo >= 0 && a.selectedLogo < len(a.state[a.currentPart].Logos) {
		l := a.state[a.currentPart].Logos[a.selectedLogo]
		kind := "Logo"
		if l.Kind == "text" {
			kind = "Text · " + l.Text
		}
		textFont(mem, "Selected: "+kind, RECT{a.rightPanel.Left + 20, a.rightPanel.Bottom - 46, a.rightPanel.Right - 20, a.rightPanel.Bottom - 18}, DT_LEFT|DT_VCENTER|DT_SINGLELINE|DT_END_ELLIPSIS, cr(37, 99, 235), a.fontSmall)
	}
	// status
	fill(mem, RECT{0, r.Bottom - 38, r.Right, r.Bottom}, cr(255, 255, 255))
	fill(mem, RECT{0, r.Bottom - 38, r.Right, r.Bottom - 37}, cr(224, 229, 235))
	mode := map[string]string{"brush": "Brush", "eraser": "Eraser", "bucket": "Fill"}[a.tool]
	mirror := "Symmetry OFF"
	if a.mirrorPaint {
		mirror = "Symmetry ON"
	}
	textFont(mem, mode+"  ·  "+mirror+"  ·  "+fmt.Sprintf("%d px", a.brushSize), RECT{18, r.Bottom - 36, 300, r.Bottom - 4}, DT_LEFT|DT_VCENTER|DT_SINGLELINE, cr(71, 85, 105), a.fontSmall)
	textFont(mem, a.status, RECT{320, r.Bottom - 36, r.Right - 18, r.Bottom - 4}, DT_RIGHT|DT_VCENTER|DT_SINGLELINE|DT_END_ELLIPSIS, cr(37, 99, 235), a.fontSmall)
	procBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, SRCCOPY)
}

func (a *App) drawSelectedLogoOutline(hdc uintptr) {
	if a.selectedLogo < 0 || a.selectedLogo >= len(a.state[a.currentPart].Logos) {
		return
	}
	l := a.state[a.currentPart].Logos[a.selectedLogo]
	r := a.actualCanvasRect
	sx := float64(r.Right-r.Left) / canvasW
	sy := float64(r.Bottom-r.Top) / canvasH
	rr := RECT{r.Left + int32(float64(l.X)*sx), r.Top + int32(float64(l.Y)*sy), r.Left + int32(float64(l.X+l.W)*sx), r.Top + int32(float64(l.Y+l.H)*sy)}
	col := cr(37, 99, 235)
	fill(hdc, RECT{rr.Left, rr.Top, rr.Right, rr.Top + 2}, col)
	fill(hdc, RECT{rr.Left, rr.Bottom - 2, rr.Right, rr.Bottom}, col)
	fill(hdc, RECT{rr.Left, rr.Top, rr.Left + 2, rr.Bottom}, col)
	fill(hdc, RECT{rr.Right - 2, rr.Top, rr.Right, rr.Bottom}, col)
}
func (a *App) hitUI(x, y int) int {
	for i := len(a.ui) - 1; i >= 0; i-- {
		if pointIn(a.ui[i].Rect, x, y) {
			return a.ui[i].ID
		}
	}
	return 0
}
func pointIn(r RECT, x, y int) bool {
	return x >= int(r.Left) && x < int(r.Right) && y >= int(r.Top) && y < int(r.Bottom)
}
func (a *App) drawUIButton(hdc uintptr, b UIHit) {
	hover := a.hoverID == b.ID
	active := false
	if b.ID >= ID_PART_BASE && b.ID < ID_PART_BASE+partCount {
		active = a.currentPart == b.ID-ID_PART_BASE
	}
	if b.ID == ID_BRUSH {
		active = a.tool == "brush"
	}
	if b.ID == ID_ERASER {
		active = a.tool == "eraser"
	}
	if b.ID == ID_BUCKET {
		active = a.tool == "bucket"
	}
	if b.ID == ID_MIRROR {
		active = a.mirrorPaint
	}
	if b.ID == ID_TAB_PAINT {
		active = a.inspectorTab == "paint"
	}
	if b.ID == ID_TAB_TEXT {
		active = a.inspectorTab == "text"
	}
	if b.ID == ID_TAB_LOGO {
		active = a.inspectorTab == "logo"
	}
	if b.ID == ID_VIEW_2D {
		active = a.viewMode == "designer"
	}
	if b.ID == ID_VIEW_3D {
		active = a.viewMode == "3d"
	}
	bg, border, fg := cr(255, 255, 255), cr(203, 213, 225), cr(51, 65, 85)
	radius := 8
	switch b.Style {
	case "primary":
		bg, border, fg = cr(37, 99, 235), cr(37, 99, 235), cr(255, 255, 255)
		radius = 10
	case "top":
		bg, border, fg = cr(255, 255, 255), cr(224, 229, 235), cr(51, 65, 85)
	case "part":
		bg, border, fg = cr(15, 23, 42), cr(15, 23, 42), cr(203, 213, 225)
		radius = 7
	case "tool":
		bg, border, fg = cr(247, 249, 251), cr(224, 229, 235), cr(51, 65, 85)
	case "toggle":
		bg, border, fg = cr(247, 249, 251), cr(224, 229, 235), cr(51, 65, 85)
	case "secondary":
		bg, border, fg = cr(255, 255, 255), cr(224, 229, 235), cr(51, 65, 85)
	case "color":
		bg, border, fg = cr(247, 249, 251), cr(224, 229, 235), cr(51, 65, 85)
	case "square":
		bg, border, fg = cr(247, 249, 251), cr(224, 229, 235), cr(51, 65, 85)
	case "tab":
		bg, border, fg = cr(247, 249, 251), cr(224, 229, 235), cr(71, 85, 105)
		radius = 9
	}
	if hover && b.Style != "primary" && b.Style != "part" {
		bg, border, fg = cr(239, 246, 255), cr(147, 197, 253), cr(37, 99, 235)
	}
	if hover && b.Style == "part" {
		bg, border, fg = cr(30, 41, 59), cr(30, 41, 59), cr(255, 255, 255)
	}
	if active {
		if b.Style == "part" {
			bg, border, fg = cr(37, 99, 235), cr(37, 99, 235), cr(255, 255, 255)
		} else {
			bg, border, fg = cr(219, 234, 254), cr(96, 165, 250), cr(29, 78, 216)
		}
	}
	roundFill(hdc, b.Rect, radius, bg, border)
	tr := b.Rect
	if b.Style == "part" {
		tr.Left += 12
	}
	textFont(hdc, b.Label, tr, map[bool]uint32{true: DT_LEFT | DT_VCENTER | DT_SINGLELINE, false: DT_CENTER | DT_VCENTER | DT_SINGLELINE}[b.Style == "part"], fg, func() uintptr {
		switch b.Style {
		case "part":
			return a.fontSmall
		default:
			return a.font
		}
	}())
}

func (a *App) markDirty(part int) {
	if part < 0 || part >= partCount {
		return
	}
	a.cacheDirty[part] = true
	a.preview3DDirty = true
	a.previewColorsDirty = true
}
func (a *App) request3DPreview(interactive bool) {
	if a.viewMode != "3d" || len(a.previewMesh) == 0 || a.hwnd == 0 {
		return
	}
	// Build only lightweight per-triangle colors on the UI thread. The expensive
	// software rasterizer runs entirely in a worker goroutine.
	if a.previewColorsDirty || len(a.previewTriColors) != len(a.previewMesh) {
		a.previewTriColors = buildPreviewTriangleColors(a)
		a.previewColorsDirty = false
	}
	w, h := 560, 334
	if interactive {
		w, h = 360, 215
	}

	a.previewMu.Lock()
	a.previewRequestSeq++
	a.previewRequestYaw = a.previewYaw
	a.previewRequestPitch = a.previewPitch
	a.previewRequestZoom = a.previewZoom
	a.previewRequestW = w
	a.previewRequestH = h
	a.previewRequestColors = a.previewTriColors
	if a.previewRenderRunning {
		a.previewMu.Unlock()
		return
	}
	a.previewRenderRunning = true
	a.previewMu.Unlock()
	go a.previewRenderWorker()
}

func (a *App) previewRenderWorker() {
	for {
		a.previewMu.Lock()
		seq := a.previewRequestSeq
		yaw := a.previewRequestYaw
		pitch := a.previewRequestPitch
		zoom := a.previewRequestZoom
		w, h := a.previewRequestW, a.previewRequestH
		colors := a.previewRequestColors
		a.previewMu.Unlock()

		img := renderA380PreviewSnapshot(a.previewMesh, colors, yaw, pitch, zoom, w, h)
		bgra := rgbaToBGRA(img)

		a.previewMu.Lock()
		if seq >= a.previewReadySeq {
			a.previewReadySeq = seq
			a.previewReadyImg = img
			a.previewReadyBGRA = bgra
		}
		newer := a.previewRequestSeq > seq
		if !newer {
			a.previewRenderRunning = false
		}
		a.previewMu.Unlock()

		if a.hwnd != 0 {
			procPostMessage.Call(a.hwnd, WM_APP_PREVIEW_READY, 0, 0)
		}
		if !newer {
			return
		}
	}
}

func (a *App) apply3DPreviewResult() {
	a.previewMu.Lock()
	img := a.previewReadyImg
	bgra := a.previewReadyBGRA
	readySeq := a.previewReadySeq
	requestSeq := a.previewRequestSeq
	running := a.previewRenderRunning
	a.previewMu.Unlock()
	if img != nil && len(bgra) > 0 {
		a.preview3DCache = img
		a.preview3DBGRA = bgra
	}
	a.preview3DDirty = readySeq < requestSeq || running
	if a.viewMode == "3d" {
		if a.preview3DDirty {
			a.status = "3D Preview · updating in background…"
		} else {
			a.status = "3D Preview ready · drag to orbit · mouse wheel to zoom"
		}
	}
	invalidateNow()
}

func ensureLogoScaled(l *Logo) *image.RGBA {
	if l.Scaled == nil || l.Scaled.Bounds().Dx() != l.W || l.Scaled.Bounds().Dy() != l.H {
		l.Scaled = resizeNearest(l.Img, l.W, l.H)
	}
	return l.Scaled
}
func (a *App) rebuildPartCache(part int) {
	comp := cloneRGBA(a.state[part].Paint)
	for i := range a.state[part].Logos {
		l := &a.state[part].Logos[i]
		pasteScaled(comp, ensureLogoScaled(l), image.Rect(l.X, l.Y, l.X+l.W, l.Y+l.H))
	}
	a.compositeCache[part] = comp
	disp := cloneRGBA(comp)
	draw.Draw(disp, disp.Bounds(), a.guides[part], image.Point{}, draw.Over)
	a.displayCache[part] = flattenForDisplay(disp, color.RGBA{247, 249, 251, 255})
	a.displayBGRA[part] = rgbaToBGRA(a.displayCache[part])
	a.cacheDirty[part] = false
}
func (a *App) getDisplay(part int) (*image.RGBA, []byte) {
	if a.cacheDirty[part] || a.displayCache[part] == nil {
		a.rebuildPartCache(part)
	}
	return a.displayCache[part], a.displayBGRA[part]
}
func (a *App) getComposite(part int) *image.RGBA {
	if a.cacheDirty[part] || a.compositeCache[part] == nil {
		a.rebuildPartCache(part)
	}
	return a.compositeCache[part]
}
func (a *App) composePartFlat(part int) *image.RGBA {
	comp := cloneRGBA(a.state[part].Paint)
	for i := range a.state[part].Logos {
		l := &a.state[part].Logos[i]
		pasteScaled(comp, ensureLogoScaled(l), image.Rect(l.X, l.Y, l.X+l.W, l.Y+l.H))
	}
	return comp
}
func (a *App) composePartFlatPure(part int) *image.RGBA {
	comp := cloneRGBA(a.state[part].Paint)
	for _, l := range a.state[part].Logos {
		scaled := resizeNearest(l.Img, l.W, l.H)
		pasteScaled(comp, scaled, image.Rect(l.X, l.Y, l.X+l.W, l.Y+l.H))
	}
	return comp
}
func (a *App) getPreview() (*image.RGBA, []byte) {
	if a.previewDirty || a.previewCache == nil {
		src := a.getComposite(a.currentPart)
		a.previewCache = resizeNearest(src, 420, 180)
		a.previewBGRA = rgbaToBGRA(flattenForDisplay(a.previewCache, color.RGBA{247, 249, 251, 255}))
		a.previewDirty = false
	}
	return a.previewCache, a.previewBGRA
}

func (a *App) postTaskResult(res TaskResult) {
	a.taskMu.Lock()
	a.taskResult = res
	a.taskMu.Unlock()
	if a.hwnd != 0 {
		procPostMessage.Call(a.hwnd, WM_APP_TASK_DONE, 0, 0)
	}
}
func (a *App) finishTask() {
	a.taskMu.Lock()
	res := a.taskResult
	a.taskResult = TaskResult{}
	a.taskMu.Unlock()
	a.busy = false
	if res.Err != "" {
		a.status = "Operation failed: " + res.Err
		logCrash("task [" + res.Kind + "]: " + res.Err)
		invalidateNow()
		messageBox(a.hwnd, res.Err, "Operation Error", 0x10)
		return
	}
	switch res.Kind {
	case "fill":
		if res.Img != nil && res.Part >= 0 && res.Part < partCount {
			a.state[res.Part].Paint = res.Img
			a.markDirty(res.Part)
		}
		if res.Img2 != nil && res.Pair >= 0 && res.Pair < partCount {
			a.state[res.Pair].Paint = res.Img2
			a.markDirty(res.Pair)
		}
		a.previewDirty = true
		a.status = "Filled the area."
	case "import":
		if res.Img == nil {
			return
		}
		w, h := res.Img.Bounds().Dx(), res.Img.Bounds().Dy()
		s := math.Min(1, math.Min(440.0/float64(w), 200.0/float64(h)))
		nw, nh := maxInt(1, int(float64(w)*s)), maxInt(1, int(float64(h)*s))
		a.pushUndo(res.Part)
		id := newID()
		a.state[res.Part].Logos = append(a.state[res.Part].Logos, Logo{ID: id, Kind: "image", Img: res.Img, Scaled: resizeNearest(res.Img, nw, nh), X: res.X - nw/2, Y: res.Y - nh/2, W: nw, H: nh})
		if a.currentPart == res.Part {
			a.selectedLogo = len(a.state[res.Part].Logos) - 1
		}
		a.markDirty(res.Part)
		a.previewDirty = true
		a.status = "Added the logo to the aircraft surface. Move it, then use Duplicate when an opposite surface is available."
	case "save":
		a.status = "Project saved"
		messageBox(a.hwnd, "The project was saved.\n\n"+res.Path, "Save Complete", 0x40)
	case "load":
		if res.LoadedManifest == nil || len(res.Loaded) != partCount {
			a.status = "Could not load the project data."
			break
		}
		mf := res.LoadedManifest
		for i := 0; i < partCount; i++ {
			if res.Loaded[i] != nil {
				a.state[i].Paint = res.Loaded[i]
			} else {
				a.state[i].Paint = cloneRGBA(a.bases[i])
			}
			a.state[i].Logos = nil
			a.markDirty(i)
		}
		a.currentPart = minInt(partCount-1, maxInt(0, mf.CurrentPart))
		a.mirrorPaint = mf.Mirror
		a.selectedLogo = -1
		setWindowText(a.nameEdit, mf.Name)
		setWindowText(a.regEdit, mf.Registration)
		a.previewDirty = true
		a.status = "Loaded the project. Saved logos are restored as flattened images."
	case "export":
		a.status = "Surface design converted to A380X game textures"
		messageBox(a.hwnd, "Surface canvases were automatically converted into the A380X game texture sources.\n\n"+res.Path, "Export Complete", 0x40)
	}
	invalidateNow()
}

func (a *App) saveProject() {
	if a.busy {
		return
	}
	name := a.getText(a.nameEdit)
	reg := a.getText(a.regEdit)
	dir := projectBaseDir("Projects")
	os.MkdirAll(dir, 0755)
	path := filepath.Join(dir, slug(name)+".mlsproj")
	a.busy = true
	a.status = "Saving project…"
	invalidateNow()
	go func() {
		parts := make([]*image.RGBA, partCount)
		for i := 0; i < partCount; i++ {
			parts[i] = a.composePartFlatPure(i)
		}
		err := writeProjectFile(path, name, reg, a.currentPart, a.mirrorPaint, a.parts, parts)
		if err != nil {
			a.postTaskResult(TaskResult{Kind: "save", Err: err.Error()})
		} else {
			a.postTaskResult(TaskResult{Kind: "save", Path: path})
		}
	}()
}
func writeProjectFile(path, name, reg string, current int, mirror bool, specs [partCount]PartSpec, parts []*image.RGBA) error {
	f, e := os.Create(path)
	if e != nil {
		return e
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	defer zw.Close()
	mf := Manifest{Version: appVersion, Name: name, Registration: reg, CurrentPart: current, Mirror: mirror}
	for i, s := range specs {
		fn := fmt.Sprintf("parts/%02d_%s.png", i, slug(s.Short))
		mf.Parts = append(mf.Parts, fn)
		var b bytes.Buffer
		if e := png.Encode(&b, parts[i]); e != nil {
			return e
		}
		if e := addZipSafe(zw, fn, b.Bytes()); e != nil {
			return e
		}
	}
	j, _ := json.MarshalIndent(mf, "", "  ")
	return addZipSafe(zw, "manifest.json", j)
}
func (a *App) loadProject(path string) {
	if a.busy {
		return
	}
	a.busy = true
	a.status = "Loading project…"
	invalidateNow()
	go func() {
		zr, e := zip.OpenReader(path)
		if e != nil {
			a.postTaskResult(TaskResult{Kind: "load", Err: e.Error()})
			return
		}
		defer zr.Close()
		var mf Manifest
		loaded := make([]*image.RGBA, partCount)
		for _, f := range zr.File {
			if f.Name == "manifest.json" {
				r, er := f.Open()
				if er != nil {
					continue
				}
				b, er := io.ReadAll(r)
				r.Close()
				if er == nil {
					_ = json.Unmarshal(b, &mf)
				}
				break
			}
		}
		for i, fn := range mf.Parts {
			if i >= partCount {
				break
			}
			for _, f := range zr.File {
				if f.Name == fn {
					r, er := f.Open()
					if er != nil {
						break
					}
					im, _, er := image.Decode(r)
					r.Close()
					if er == nil {
						loaded[i] = toRGBA(im)
					}
					break
				}
			}
		}
		a.postTaskResult(TaskResult{Kind: "load", Path: path, Loaded: loaded, LoadedManifest: &mf})
	}()
}

func (a *App) exportLivery() {
	if a.busy {
		return
	}
	name := a.getText(a.nameEdit)
	reg := a.getText(a.regEdit)
	root := filepath.Join(projectBaseDir("Exports"), slug(name)+"_"+time.Now().Format("20060102_150405"))
	a.busy = true
	a.status = "Exporting livery source…"
	invalidateNow()
	go func() {
		surfaces := make([]*image.RGBA, partCount)
		for i := 0; i < partCount; i++ {
			surfaces[i] = a.composePartFlatPure(i)
		}
		textures, e := bakeSurfaceTextures(surfaces, a.bakeMaps)
		if e == nil {
			e = writeSurfaceExportFolder(root, name, reg, textures)
		}
		if e != nil {
			a.postTaskResult(TaskResult{Kind: "export", Err: e.Error()})
		} else {
			a.postTaskResult(TaskResult{Kind: "export", Path: root})
		}
	}()
}
func writeExportFolder(root, name, reg string, specs [partCount]PartSpec, parts []*image.RGBA) error {
	tex := filepath.Join(root, "PackageSources", "SimObjects", "Airplanes", slug(name), "texture."+strings.ToUpper(slug(name)))
	if e := os.MkdirAll(tex, 0755); e != nil {
		return e
	}
	for i, s := range specs {
		fn := s.ExportFile
		if strings.TrimSpace(fn) == "" {
			fn = fmt.Sprintf("%02d_%s.png", i, slug(s.Short))
		}
		if e := savePNG(filepath.Join(tex, fn), parts[i]); e != nil {
			return e
		}
	}
	meta := map[string]any{"name": name, "registration": reg, "version": appVersion, "note": "A380X game texture source generated automatically from Surface Designer canvases. The original paintkit mesh is not included."}
	b, _ := json.MarshalIndent(meta, "", "  ")
	os.WriteFile(filepath.Join(root, "project.json"), b, 0644)
	readme := "MSFS Livery Studio v0.5.1 Surface Designer output\r\n\r\nThis folder contains automatically generated A380X game texture source PNGs.\r\nThe alpha projection pipeline currently works at 1024 x 1024; verify the result in the simulator before distribution.\r\n"
	return os.WriteFile(filepath.Join(root, "README.txt"), []byte(readme), 0644)
}
func (a *App) getText(hwnd uintptr) string {
	buf := make([]uint16, 512)
	procGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return strings.TrimSpace(utf16String(buf))
}

func createPartMask(kind string) *image.Alpha {
	return createFullMask()
}
func createBasePaint(mask *image.Alpha) *image.RGBA {
	im := image.NewRGBA(mask.Bounds())
	fillRGBA(im, color.RGBA{0, 0, 0, 0})
	for y := 0; y < canvasH; y++ {
		for x := 0; x < canvasW; x++ {
			if mask.AlphaAt(x, y).A > 0 {
				im.SetRGBA(x, y, color.RGBA{248, 250, 252, 255})
			}
		}
	}
	return im
}
func createGuideOverlay(mask *image.Alpha) *image.RGBA {
	g := image.NewRGBA(mask.Bounds())
	outline := color.RGBA{148, 163, 184, 180}
	for y := 1; y < canvasH-1; y++ {
		for x := 1; x < canvasW-1; x++ {
			if mask.AlphaAt(x, y).A == 0 {
				continue
			}
			if mask.AlphaAt(x-1, y).A == 0 || mask.AlphaAt(x+1, y).A == 0 || mask.AlphaAt(x, y-1).A == 0 || mask.AlphaAt(x, y+1).A == 0 {
				g.SetRGBA(x, y, outline)
			}
		}
	}
	return g
}
func fillPolygonAlpha(img *image.Alpha, pts []image.Point, c color.Alpha) {
	if len(pts) < 3 {
		return
	}
	minY, maxY := pts[0].Y, pts[0].Y
	for _, p := range pts {
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	for y := minY; y <= maxY; y++ {
		var xs []int
		for i, p1 := range pts {
			p2 := pts[(i+1)%len(pts)]
			if (p1.Y <= y && p2.Y > y) || (p2.Y <= y && p1.Y > y) {
				x := p1.X + (y-p1.Y)*(p2.X-p1.X)/(p2.Y-p1.Y)
				xs = append(xs, x)
			}
		}
		for i := 0; i+1 < len(xs); i++ {
			for j := i + 1; j < len(xs); j++ {
				if xs[j] < xs[i] {
					xs[i], xs[j] = xs[j], xs[i]
				}
			}
		}
		for i := 0; i+1 < len(xs); i += 2 {
			for x := xs[i]; x <= xs[i+1]; x++ {
				if image.Pt(x, y).In(img.Bounds()) {
					img.SetAlpha(x, y, c)
				}
			}
		}
	}
}
func fillEllipseAlpha(img *image.Alpha, x0, y0, x1, y1 int, c color.Alpha) {
	cx, cy := float64(x0+x1)/2, float64(y0+y1)/2
	rx, ry := float64(x1-x0)/2, float64(y1-y0)/2
	for y := maxInt(y0, 0); y < minInt(y1, canvasH); y++ {
		for x := maxInt(x0, 0); x < minInt(x1, canvasW); x++ {
			dx, dy := (float64(x)-cx)/rx, (float64(y)-cy)/ry
			if dx*dx+dy*dy <= 1 {
				img.SetAlpha(x, y, c)
			}
		}
	}
}
func paintCircle(img *image.RGBA, mask *image.Alpha, cx, cy, r int, col color.RGBA) {
	r2 := r * r
	for y := maxInt(0, cy-r); y <= minInt(canvasH-1, cy+r); y++ {
		for x := maxInt(0, cx-r); x <= minInt(canvasW-1, cx+r); x++ {
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy <= r2 && mask.AlphaAt(x, y).A > 0 {
				img.SetRGBA(x, y, col)
			}
		}
	}
}
func floodFill(img *image.RGBA, mask *image.Alpha, sx, sy int, repl color.RGBA) {
	if !image.Pt(sx, sy).In(img.Bounds()) || mask.AlphaAt(sx, sy).A == 0 {
		return
	}
	target := img.RGBAAt(sx, sy)
	if target == repl {
		return
	}
	q := make([]image.Point, 1, 4096)
	q[0] = image.Pt(sx, sy)
	seen := make([]bool, canvasW*canvasH)
	for len(q) > 0 {
		p := q[len(q)-1]
		q = q[:len(q)-1]
		idx := p.Y*canvasW + p.X
		if seen[idx] {
			continue
		}
		seen[idx] = true
		if mask.AlphaAt(p.X, p.Y).A == 0 || img.RGBAAt(p.X, p.Y) != target {
			continue
		}
		img.SetRGBA(p.X, p.Y, repl)
		if p.X > 0 {
			q = append(q, image.Pt(p.X-1, p.Y))
		}
		if p.X < canvasW-1 {
			q = append(q, image.Pt(p.X+1, p.Y))
		}
		if p.Y > 0 {
			q = append(q, image.Pt(p.X, p.Y-1))
		}
		if p.Y < canvasH-1 {
			q = append(q, image.Pt(p.X, p.Y+1))
		}
	}
}
func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	return dst
}
func cloneLogos(src []Logo) []Logo {
	out := make([]Logo, len(src))
	for i, l := range src {
		out[i] = l
		out[i].Img = cloneRGBA(l.Img)
		if l.Scaled != nil {
			out[i].Scaled = cloneRGBA(l.Scaled)
		}
	}
	return out
}
func toRGBA(src image.Image) *image.RGBA {
	r := image.NewRGBA(src.Bounds())
	draw.Draw(r, r.Bounds(), src, src.Bounds().Min, draw.Src)
	return r
}
func resizeNearest(src image.Image, w, h int) *image.RGBA {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	sb := src.Bounds()
	for y := 0; y < h; y++ {
		sy := sb.Min.Y + y*sb.Dy()/h
		for x := 0; x < w; x++ {
			sx := sb.Min.X + x*sb.Dx()/w
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}
func pasteScaled(dst *image.RGBA, src image.Image, r image.Rectangle) {
	for y := maxInt(0, r.Min.Y); y < minInt(canvasH, r.Max.Y); y++ {
		sy := (y - r.Min.Y) * src.Bounds().Dy() / maxInt(1, r.Dy())
		for x := maxInt(0, r.Min.X); x < minInt(canvasW, r.Max.X); x++ {
			sx := (x - r.Min.X) * src.Bounds().Dx() / maxInt(1, r.Dx())
			sc := color.RGBAModel.Convert(src.At(src.Bounds().Min.X+sx, src.Bounds().Min.Y+sy)).(color.RGBA)
			dc := dst.RGBAAt(x, y)
			dst.SetRGBA(x, y, alphaBlend(dc, sc))
		}
	}
}
func alphaBlend(dst, src color.RGBA) color.RGBA {
	a := uint32(src.A)
	ia := 255 - a
	return color.RGBA{uint8((uint32(src.R)*a + uint32(dst.R)*ia) / 255), uint8((uint32(src.G)*a + uint32(dst.G)*ia) / 255), uint8((uint32(src.B)*a + uint32(dst.B)*ia) / 255), 255}
}
func flattenForDisplay(src image.Image, bg color.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	fillRGBA(dst, bg)
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Over)
	return dst
}
func fillRGBA(img *image.RGBA, c color.RGBA) {
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func invalidate() {
	if app.hwnd == 0 {
		return
	}
	now := time.Now()
	if now.Sub(app.lastInvalidate) < 30*time.Millisecond {
		return
	}
	app.lastInvalidate = now
	procInvalidateRect.Call(app.hwnd, 0, 0)
}
func invalidateNow() {
	if app.hwnd != 0 {
		app.lastInvalidate = time.Now()
		procInvalidateRect.Call(app.hwnd, 0, 0)
	}
}
func fill(hdc uintptr, r RECT, col uint32) {
	b, _, _ := procCreateSolidBrush.Call(uintptr(col))
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), b)
	procDeleteObject.Call(b)
}
func roundFill(hdc uintptr, r RECT, radius int, bg, border uint32) {
	brush, _, _ := procCreateSolidBrush.Call(uintptr(bg))
	pen, _, _ := procCreatePen.Call(0, 1, uintptr(border))
	ob, _, _ := procSelectObject.Call(hdc, brush)
	op, _, _ := procSelectObject.Call(hdc, pen)
	procRoundRect.Call(hdc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), uintptr(radius), uintptr(radius))
	procSelectObject.Call(hdc, ob)
	procSelectObject.Call(hdc, op)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
}
func textFont(hdc uintptr, s string, r RECT, flags uint32, col uint32, font uintptr) {
	procSetBkMode.Call(hdc, TRANSPARENT)
	procSetTextColor.Call(hdc, uintptr(col))
	old, _, _ := procSelectObject.Call(hdc, font)
	procDrawText.Call(hdc, uintptr(unsafe.Pointer(u16(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), uintptr(flags))
	procSelectObject.Call(hdc, old)
}
func renderTextGDI(text string, size int, col color.RGBA) (*image.RGBA, error) {
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("Text is empty")
	}
	if size < 8 {
		size = 8
	}
	if size > 300 {
		size = 300
	}
	hdc, _, _ := procCreateCompatibleDC.Call(0)
	if hdc == 0 {
		return nil, fmt.Errorf("Could not create the text rendering device")
	}
	defer procDeleteDC.Call(hdc)
	font, _, _ := procCreateFont.Call(^uintptr(size-1), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, ANTIALIASED_QUALITY, 0, uintptr(unsafe.Pointer(u16("Segoe UI"))))
	if font == 0 {
		return nil, fmt.Errorf("Could not create the font")
	}
	defer procDeleteObject.Call(font)
	oldFont, _, _ := procSelectObject.Call(hdc, font)
	defer procSelectObject.Call(hdc, oldFont)

	measure := RECT{0, 0, 4096, 1024}
	ptr := u16(text)
	procDrawText.Call(hdc, uintptr(unsafe.Pointer(ptr)), ^uintptr(0), uintptr(unsafe.Pointer(&measure)), DT_LEFT|DT_SINGLELINE|DT_CALCRECT)
	w := maxInt(16, int(measure.Right-measure.Left)+28)
	h := maxInt(16, int(measure.Bottom-measure.Top)+24)
	if w > 5000 || h > 1000 {
		return nil, fmt.Errorf("The text is too large")
	}
	bi := BITMAPINFO{BmiHeader: BITMAPINFOHEADER{BiSize: uint32(unsafe.Sizeof(BITMAPINFOHEADER{})), BiWidth: int32(w), BiHeight: -int32(h), BiPlanes: 1, BiBitCount: 32, BiCompression: BI_RGB}}
	var bits uintptr
	hbmp, _, _ := procCreateDIBSection.Call(hdc, uintptr(unsafe.Pointer(&bi)), DIB_RGB_COLORS, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbmp == 0 || bits == 0 {
		return nil, fmt.Errorf("Could not create the text bitmap")
	}
	defer procDeleteObject.Call(hbmp)
	oldBmp, _, _ := procSelectObject.Call(hdc, hbmp)
	defer procSelectObject.Call(hdc, oldBmp)
	buf := unsafe.Slice((*byte)(unsafe.Pointer(bits)), w*h*4)
	clear(buf)
	procSetBkMode.Call(hdc, OPAQUE)
	procSetBkColor.Call(hdc, 0)
	procSetTextColor.Call(hdc, uintptr(cr(255, 255, 255)))
	drawRect := RECT{12, 10, int32(w - 12), int32(h - 10)}
	procDrawText.Call(hdc, uintptr(unsafe.Pointer(ptr)), ^uintptr(0), uintptr(unsafe.Pointer(&drawRect)), DT_LEFT|DT_SINGLELINE|DT_VCENTER)

	out := image.NewRGBA(image.Rect(0, 0, w, h))
	minX, minY, maxX, maxY := w, h, -1, -1
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			a := buf[i]
			if buf[i+1] > a {
				a = buf[i+1]
			}
			if buf[i+2] > a {
				a = buf[i+2]
			}
			if a == 0 {
				continue
			}
			out.SetRGBA(x, y, color.RGBA{col.R, col.G, col.B, a})
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if maxX < minX || maxY < minY {
		return nil, fmt.Errorf("Could not render the text")
	}
	minX = maxInt(0, minX-3)
	minY = maxInt(0, minY-3)
	maxX = minInt(w-1, maxX+3)
	maxY = minInt(h-1, maxY+3)
	crop := image.NewRGBA(image.Rect(0, 0, maxX-minX+1, maxY-minY+1))
	draw.Draw(crop, crop.Bounds(), out, image.Pt(minX, minY), draw.Src)
	return crop, nil
}

func rgbaToBGRA(rgba *image.RGBA) []byte {
	w, h := rgba.Bounds().Dx(), rgba.Bounds().Dy()
	out := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := rgba.RGBAAt(x+rgba.Bounds().Min.X, y+rgba.Bounds().Min.Y)
			i := (y*w + x) * 4
			out[i], out[i+1], out[i+2], out[i+3] = c.B, c.G, c.R, 0
		}
	}
	return out
}
func drawBGRA(hdc uintptr, bgra []byte, w, h int, r RECT) {
	if len(bgra) == 0 {
		return
	}
	bi := BITMAPINFO{BmiHeader: BITMAPINFOHEADER{BiSize: uint32(unsafe.Sizeof(BITMAPINFOHEADER{})), BiWidth: int32(w), BiHeight: -int32(h), BiPlanes: 1, BiBitCount: 32, BiCompression: BI_RGB}}
	procStretchDIBits.Call(hdc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0, 0, uintptr(w), uintptr(h), uintptr(unsafe.Pointer(&bgra[0])), uintptr(unsafe.Pointer(&bi)), DIB_RGB_COLORS, SRCCOPY)
}
func chooseColor(hwnd uintptr, current color.RGBA) (color.RGBA, bool) {
	custom := [16]uint32{}
	cc := CHOOSECOLOR{LStructSize: uint32(unsafe.Sizeof(CHOOSECOLOR{})), HwndOwner: hwnd, RgbResult: cr(current.R, current.G, current.B), LpCustColors: &custom[0], Flags: CC_RGBINIT | CC_FULLOPEN}
	r, _, _ := procChooseColor.Call(uintptr(unsafe.Pointer(&cc)))
	if r == 0 {
		return current, false
	}
	return color.RGBA{uint8(cc.RgbResult), uint8(cc.RgbResult >> 8), uint8(cc.RgbResult >> 16), 255}, true
}
func openFile(hwnd uintptr, title, filter string) string {
	buf := make([]uint16, 2048)
	of := OPENFILENAME{LStructSize: uint32(unsafe.Sizeof(OPENFILENAME{})), HwndOwner: hwnd, LpstrFilter: u16(filter), LpstrFile: &buf[0], NMaxFile: uint32(len(buf)), LpstrTitle: u16(title), Flags: OFN_EXPLORER | OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST}
	r, _, _ := procGetOpenFileName.Call(uintptr(unsafe.Pointer(&of)))
	if r == 0 {
		return ""
	}
	return utf16String(buf)
}
func messageBox(hwnd uintptr, text, title string, flags uint32) int {
	r, _, _ := procMessageBox.Call(hwnd, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), uintptr(flags))
	return int(r)
}
func setWindowText(hwnd uintptr, s string) {
	user32.NewProc("SetWindowTextW").Call(hwnd, uintptr(unsafe.Pointer(u16(s))))
}
func logCrash(text string) {
	dir := projectBaseDir("Logs")
	os.MkdirAll(dir, 0755)
	f, _ := os.OpenFile(filepath.Join(dir, "crash.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if f != nil {
		defer f.Close()
		fmt.Fprintf(f, "[%s]\n%s\n\n", time.Now().Format(time.RFC3339), text)
	}
}
func projectBaseDir(kind string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Documents", "MSFS Livery Studio", kind)
}
func slug(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "untitled"
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' || r == '.' {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "livery"
	}
	return out
}
func savePNG(path string, img image.Image) error {
	if e := os.MkdirAll(filepath.Dir(path), 0755); e != nil {
		return e
	}
	f, e := os.Create(path)
	if e != nil {
		return e
	}
	defer f.Close()
	return png.Encode(f, img)
}
func addZipSafe(zw *zip.Writer, name string, data []byte) error {
	w, e := zw.Create(name)
	if e != nil {
		return e
	}
	_, e = w.Write(data)
	return e
}
