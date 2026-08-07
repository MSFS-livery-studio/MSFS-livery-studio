//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	WM_APP_TOOL_DONE     = 0x8002
	WS_BORDER            = 0x00800000
	ES_MULTILINE         = 0x0004
	ES_AUTOVSCROLL       = 0x0040
	ES_READONLY          = 0x0800
	BS_GROUPBOX          = 0x00000007
	BIF_RETURNONLYFSDIRS = 0x0001
	BIF_EDITBOX          = 0x0010
	BIF_NEWDIALOGSTYLE   = 0x0040

	TID_PROFILE_OPEN      = 5001
	TID_OFFICIAL_PAINTKIT = 5002
	TID_SOURCE_EDIT       = 5003
	TID_SOURCE_BROWSE     = 5004
	TID_OUTPUT_EDIT       = 5005
	TID_OUTPUT_BROWSE     = 5006
	TID_TITLE_EDIT        = 5007
	TID_VARIATION_EDIT    = 5008
	TID_REG_EDIT          = 5009
	TID_MANUFACTURER_EDIT = 5010
	TID_MODEL_EDIT        = 5011
	TID_CREATOR_EDIT      = 5012
	TID_DESCRIPTION_EDIT  = 5013
	TID_BASE_EDIT         = 5014
	TID_THUMB_EDIT        = 5015
	TID_THUMB_BROWSE      = 5016
	TID_BUILD_PACKAGE     = 5020
	TID_UPDATE_LAYOUT     = 5021
	TID_CREATE_SIDECARS   = 5022
	TID_CREATE_THUMB      = 5023
	TID_TEXCONV_EDIT      = 5030
	TID_TEXCONV_BROWSE    = 5031
	TID_PNG_TO_DDS        = 5032
	TID_DDS_TO_PNG        = 5033
	TID_GLTF_EDIT         = 5040
	TID_GLTF_BROWSE       = 5041
	TID_GLTF_EXTRACT      = 5042
	TID_STATUS            = 5050
	TID_INSTALL_PAINTKIT  = 5051
	TID_INSTALL_2024_PACK = 5052
)

type BROWSEINFO struct {
	HwndOwner      uintptr
	PidlRoot       uintptr
	PszDisplayName *uint16
	LpszTitle      *uint16
	UlFlags        uint32
	Lpfn           uintptr
	LParam         uintptr
	IImage         int32
}

type ToolState struct {
	hwnd            uintptr
	font, fontBold  uintptr
	edits           map[int]uintptr
	statusEdit      uintptr
	busy            bool
	lastPackageRoot string
	taskResult      string
	taskErr         string
}

var tools ToolState

var (
	toolsSetWindowText       = user32.NewProc("SetWindowTextW")
	toolsSetForeground       = user32.NewProc("SetForegroundWindow")
	toolsEnableWindow        = user32.NewProc("EnableWindow")
	toolsSHBrowseForFolder   = shell32.NewProc("SHBrowseForFolderW")
	toolsSHGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
	toolsCoTaskMemFree       = syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree")
)

func builtInA380XProfilePath() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "MSFS Livery Studio", "Profiles", "A380X")
}

const (
	officialA380XPaintkitURL    = "https://flybywirecdn.com/addons/a380x/paintkit/A380X_PAINTKIT_v0.3.rar"
	officialA380X2024PackageURL = "https://flybywirecdn.com/addons/a380x/paintkit/A380X_Native_2024_Livery_Package_v1.1.zip"
)

func officialA380XRoot() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "MSFS Livery Studio", "Official Paintkits", "A380X")
}

func openToolsWindow(owner uintptr) {
	if tools.hwnd != 0 {
		procShowWindow.Call(tools.hwnd, SW_SHOW)
		toolsSetForeground.Call(tools.hwnd)
		return
	}
	className := u16("MSFSLiveryToolsV044")
	cur, _, _ := procLoadCursor.Call(0, IDC_ARROW)
	ico, _, _ := procLoadIcon.Call(0, IDI_APPLICATION)
	wc := WNDCLASSEX{CbSize: uint32(unsafe.Sizeof(WNDCLASSEX{})), LpfnWndProc: syscall.NewCallback(toolsWndProc), HInstance: app.hInstance, HIcon: ico, HCursor: cur, HbrBackground: uintptr(COLOR_WINDOW + 1), LpszClassName: className, HIconSm: ico}
	procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(u16("A380X UV Profile and Package Tools"))), WS_OVERLAPPEDWINDOW|WS_VISIBLE, 90, 55, 1180, 780, owner, 0, app.hInstance, 0)
	if hwnd == 0 {
		messageBox(owner, "Could not open the tools window.\n"+err.Error(), "Package Tools", 0x10)
		return
	}
	tools.hwnd = hwnd
	procShowWindow.Call(hwnd, SW_SHOW)
	procUpdateWindow.Call(hwnd)
}

func toolsWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case WM_CREATE:
		tools.hwnd = hwnd
		tools.createControls()
		return 0
	case WM_COMMAND:
		tools.handleCommand(loWord(wParam))
		return 0
	case WM_APP_TOOL_DONE:
		tools.finishTask()
		return 0
	case WM_CLOSE:
		if tools.busy {
			messageBox(hwnd, "An operation is in progress.", "Package Tools", 0x40)
			return 0
		}
		procShowWindow.Call(hwnd, SW_HIDE)
		return 0
	case WM_DESTROY:
		if tools.font != 0 {
			procDeleteObject.Call(tools.font)
		}
		if tools.fontBold != 0 {
			procDeleteObject.Call(tools.fontBold)
		}
		tools.hwnd = 0
		return 0
	}
	r, _, _ := procDefWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func (t *ToolState) createControls() {
	t.edits = make(map[int]uintptr)
	mkFont := func(size, weight int) uintptr {
		f, _, _ := procCreateFont.Call(^uintptr(size-1), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, ANTIALIASED_QUALITY, 0, uintptr(unsafe.Pointer(u16("Segoe UI"))))
		return f
	}
	t.font = mkFont(15, 500)
	t.fontBold = mkFont(16, 700)
	create := func(class, text string, style uint32, x, y, w, h, id int, font uintptr) uintptr {
		c, _, _ := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(u16(class))), uintptr(unsafe.Pointer(u16(text))), uintptr(WS_CHILD|WS_VISIBLE)|uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h), t.hwnd, uintptr(id), app.hInstance, 0)
		procSendMessage.Call(c, WM_SETFONT, font, 1)
		return c
	}
	label := func(text string, x, y, w int) { create("STATIC", text, 0, x, y, w, 22, 0, t.font) }
	edit := func(id int, x, y, w int, multiline bool) uintptr {
		st := uint32(WS_BORDER | ES_AUTOHSCROLL | WS_TABSTOP)
		h := 30
		if multiline {
			st = WS_BORDER | ES_MULTILINE | ES_AUTOVSCROLL | WS_TABSTOP
			h = 58
		}
		e := create("EDIT", "", st, x, y, w, h, id, t.font)
		procSendMessage.Call(e, EM_SETMARGINS, EC_LEFTMARGIN|EC_RIGHTMARGIN, uintptr(8|(8<<16)))
		t.edits[id] = e
		return e
	}
	button := func(id int, text string, x, y, w, h int) { create("BUTTON", text, WS_TABSTOP, x, y, w, h, id, t.font) }
	group := func(text string, x, y, w, h int) { create("BUTTON", text, BS_GROUPBOX, x, y, w, h, 0, t.fontBold) }

	group("A380X Profile and Official Paintkit", 16, 12, 555, 198)
	create("STATIC", "Manage the built-in editing profile and official FlyByWire resources.", 0, 32, 42, 518, 24, 0, t.font)
	button(TID_INSTALL_PAINTKIT, "Install Official Paintkit", 32, 70, 174, 34)
	button(TID_INSTALL_2024_PACK, "Install MSFS 2024 Package", 214, 70, 196, 34)
	button(TID_OFFICIAL_PAINTKIT, "Official Page", 418, 70, 132, 34)
	label("Texture Source", 32, 120, 110)
	edit(TID_SOURCE_EDIT, 142, 116, 320, false)
	button(TID_SOURCE_BROWSE, "Browse", 470, 115, 80, 32)
	label("Output Folder", 32, 160, 110)
	edit(TID_OUTPUT_EDIT, 142, 156, 320, false)
	button(TID_OUTPUT_BROWSE, "Browse", 470, 155, 80, 32)

	group("A380X Livery Information", 16, 218, 555, 360)
	label("Package Title", 32, 248, 110)
	edit(TID_TITLE_EDIT, 142, 244, 408, false)
	label("Display Name", 32, 286, 110)
	edit(TID_VARIATION_EDIT, 142, 282, 408, false)
	label("Registration", 32, 324, 110)
	edit(TID_REG_EDIT, 142, 320, 175, false)
	label("Manufacturer", 326, 324, 70)
	edit(TID_MANUFACTURER_EDIT, 396, 320, 154, false)
	label("Aircraft Model", 32, 362, 110)
	edit(TID_MODEL_EDIT, 142, 358, 175, false)
	label("Creator", 326, 362, 70)
	edit(TID_CREATOR_EDIT, 396, 358, 154, false)
	label("Base Container", 32, 400, 110)
	edit(TID_BASE_EDIT, 142, 396, 408, false)
	label("Description", 32, 438, 110)
	edit(TID_DESCRIPTION_EDIT, 142, 434, 408, true)
	label("Thumbnail", 32, 506, 110)
	edit(TID_THUMB_EDIT, 142, 502, 320, false)
	button(TID_THUMB_BROWSE, "Browse", 470, 501, 80, 32)

	button(TID_BUILD_PACKAGE, "Build A380X Package", 32, 542, 168, 34)
	button(TID_UPDATE_LAYOUT, "Update layout.json", 208, 542, 150, 34)
	button(TID_CREATE_SIDECARS, "Create FLAGS / JSON", 366, 542, 184, 34)

	group("Texture Conversion", 588, 12, 558, 210)
	label("texconv.exe", 604, 42, 110)
	edit(TID_TEXCONV_EDIT, 714, 38, 320, false)
	button(TID_TEXCONV_BROWSE, "Browse", 1042, 37, 82, 32)
	button(TID_PNG_TO_DDS, "PNG → DDS", 604, 82, 160, 36)
	button(TID_DDS_TO_PNG, "DDS → PNG", 772, 82, 160, 36)
	button(TID_CREATE_THUMB, "Create Thumbnail", 940, 82, 184, 36)
	create("STATIC", "Conversion uses the selected texconv.exe. It is not bundled with the application.", 0, 604, 132, 520, 42, 0, t.font)

	group("glTF / GLB Texture Analysis", 588, 232, 558, 164)
	label("glTF or GLB", 604, 264, 110)
	edit(TID_GLTF_EDIT, 714, 260, 320, false)
	button(TID_GLTF_BROWSE, "Browse", 1042, 259, 82, 32)
	button(TID_GLTF_EXTRACT, "Extract Images and Build Texture Map", 604, 306, 520, 38)

	group("Operation Status", 588, 406, 558, 254)
	t.statusEdit = create("EDIT", "", WS_BORDER|ES_MULTILINE|ES_AUTOVSCROLL|ES_READONLY, 604, 438, 520, 198, TID_STATUS, t.font)
	procSendMessage.Call(t.statusEdit, EM_SETMARGINS, EC_LEFTMARGIN|EC_RIGHTMARGIN, uintptr(10|(10<<16)))
	t.setStatus("Ready")
}

func (t *ToolState) get(id int) string {
	h := t.edits[id]
	if h == 0 {
		return ""
	}
	buf := make([]uint16, 32768)
	n, _, _ := procGetWindowText.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return strings.TrimSpace(string(utf16.Decode(buf[:n])))
}
func (t *ToolState) set(id int, v string) {
	if h := t.edits[id]; h != 0 {
		toolsSetWindowText.Call(h, uintptr(unsafe.Pointer(u16(v))))
	}
}
func (t *ToolState) setStatus(v string) {
	if t.statusEdit != 0 {
		toolsSetWindowText.Call(t.statusEdit, uintptr(unsafe.Pointer(u16(v))))
	}
}

func (t *ToolState) handleCommand(id int) {
	if t.busy {
		return
	}
	switch id {
	case TID_PROFILE_OPEN:
		p := builtInA380XProfilePath()
		if _, err := os.Stat(p); err != nil {
			t.setStatus("The built-in A380X profile was not found. Run the installer again to repair it.")
			messageBox(t.hwnd, "The built-in A380X profile was not found.\nRun the installer again to repair it.", "A380X Profile", 0x10)
		} else {
			_ = exec.Command("explorer.exe", p).Start()
			t.setStatus("Opened the built-in A380X profile folder.")
		}
	case TID_INSTALL_PAINTKIT:
		t.startTask("Downloading the official FlyByWire A380X Paintkit. The file is large and may take some time.", func() (string, error) {
			return t.installOfficialPaintkit()
		})
	case TID_INSTALL_2024_PACK:
		t.startTask("Downloading the A380X Native MSFS 2024 Livery Creator Package.", func() (string, error) {
			return t.installOfficial2024Package()
		})
	case TID_OFFICIAL_PAINTKIT:
		_ = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "https://docs.flybywiresim.com/dev-corner/livery-creators/a380x-paintkit/").Start()
		t.setStatus("Opened the official FlyByWire A380X Paintkit page.")
	case TID_SOURCE_BROWSE:
		if p := browseFolder(t.hwnd, "Select the texture source folder."); p != "" {
			t.set(TID_SOURCE_EDIT, p)
		}
	case TID_OUTPUT_BROWSE:
		if p := browseFolder(t.hwnd, "Select the output folder."); p != "" {
			t.set(TID_OUTPUT_EDIT, p)
		}
	case TID_THUMB_BROWSE:
		if p := openFile(t.hwnd, "Select Thumbnail Image", "Image Files\x00*.png;*.jpg;*.jpeg\x00All Files\x00*.*\x00\x00"); p != "" {
			t.set(TID_THUMB_EDIT, p)
		}
	case TID_TEXCONV_BROWSE:
		if p := openFile(t.hwnd, "Select texconv.exe", "Executable Files\x00*.exe\x00All Files\x00*.*\x00\x00"); p != "" {
			t.set(TID_TEXCONV_EDIT, p)
		}
	case TID_GLTF_BROWSE:
		if p := openFile(t.hwnd, "Select glTF or GLB", "glTF Files\x00*.gltf;*.glb\x00All Files\x00*.*\x00\x00"); p != "" {
			t.set(TID_GLTF_EDIT, p)
		}
	case TID_BUILD_PACKAGE:
		t.startTask("Building the A380X package.", func() (string, error) { return t.buildPackage() })
	case TID_UPDATE_LAYOUT:
		t.startTask("Updating layout.json.", func() (string, error) {
			root := t.lastPackageRoot
			if root == "" {
				root = browseFolder(t.hwnd, "Select the package root folder.")
			}
			if root == "" {
				return "", errors.New("No package folder was selected")
			}
			return "", writeLayout(root)
		})
	case TID_CREATE_SIDECARS:
		t.startTask("Creating texture sidecar files.", func() (string, error) { return "", createTextureSidecars(t.get(TID_SOURCE_EDIT)) })
	case TID_CREATE_THUMB:
		t.startTask("Creating the thumbnail.", func() (string, error) { return t.createThumbnail() })
	case TID_PNG_TO_DDS:
		t.startTask("Converting PNG to DDS.", func() (string, error) {
			return "", runTexconv(t.get(TID_TEXCONV_EDIT), t.get(TID_SOURCE_EDIT), t.get(TID_OUTPUT_EDIT), true)
		})
	case TID_DDS_TO_PNG:
		t.startTask("Converting DDS to PNG.", func() (string, error) {
			return "", runTexconv(t.get(TID_TEXCONV_EDIT), t.get(TID_SOURCE_EDIT), t.get(TID_OUTPUT_EDIT), false)
		})
	case TID_GLTF_EXTRACT:
		t.startTask("Analyzing glTF textures.", func() (string, error) { return extractGLTFTextures(t.get(TID_GLTF_EDIT), t.get(TID_OUTPUT_EDIT)) })
	}
}

func (t *ToolState) startTask(status string, fn func() (string, error)) {
	t.busy = true
	t.setStatus(status)
	go func() {
		r, e := fn()
		t.taskResult = r
		if e != nil {
			t.taskErr = e.Error()
		} else {
			t.taskErr = ""
		}
		procPostMessage.Call(t.hwnd, WM_APP_TOOL_DONE, 0, 0)
	}()
}
func (t *ToolState) finishTask() {
	t.busy = false
	if t.taskErr != "" {
		t.setStatus("Error\r\n" + t.taskErr)
		messageBox(t.hwnd, t.taskErr, "Operation Error", 0x10)
		return
	}
	msg := "Operation completed."
	if t.taskResult != "" {
		msg += "\r\n" + t.taskResult
	}
	t.setStatus(msg)
}

func (t *ToolState) installOfficialPaintkit() (string, error) {
	root := officialA380XRoot()
	downloadDir := filepath.Join(root, "Downloads")
	extractDir := filepath.Join(root, "Paintkit_v0.3")
	rarPath := filepath.Join(downloadDir, "A380X_PAINTKIT_v0.3.rar")
	if err := downloadOfficialFile(officialA380XPaintkitURL, rarPath, func(done, total int64) {
		t.setStatus(downloadProgressText("Official A380X Paintkit Download", done, total))
	}); err != nil {
		return "", err
	}
	tool, kind := findArchiveExtractor()
	if tool == "" {
		_ = exec.Command("explorer.exe", "/select,"+rarPath).Start()
		return "Downloaded the original Paintkit.\r\n" + rarPath + "\r\n\r\nNo RAR extraction tool was found. Extract the file with 7-Zip or WinRAR.", nil
	}
	_ = os.MkdirAll(extractDir, 0755)
	var cmd *exec.Cmd
	if kind == "7zip" {
		cmd = exec.Command(tool, "x", "-y", "-o"+extractDir, rarPath)
	} else {
		cmd = exec.Command(tool, "x", "-ibck", "-y", rarPath, extractDir+string(os.PathSeparator))
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = exec.Command("explorer.exe", "/select,"+rarPath).Start()
		return "", fmt.Errorf("The Paintkit was downloaded, but extraction failed: %w\n%s", err, strings.TrimSpace(string(out)))
	}
	_ = exec.Command("explorer.exe", extractDir).Start()
	return "Official A380X Paintkit installed\r\n" + extractDir, nil
}

func (t *ToolState) installOfficial2024Package() (string, error) {
	root := officialA380XRoot()
	downloadDir := filepath.Join(root, "Downloads")
	zipPath := filepath.Join(downloadDir, "A380X_Native_2024_Livery_Package_v1.1.zip")
	extractDir := filepath.Join(root, "Native_2024_Livery_Creator_Package_v1.1")
	if err := downloadOfficialFile(officialA380X2024PackageURL, zipPath, func(done, total int64) {
		t.setStatus(downloadProgressText("MSFS 2024 Livery Creator Package Download", done, total))
	}); err != nil {
		return "", err
	}
	if err := extractZipSecure(zipPath, extractDir); err != nil {
		return "", err
	}
	_ = exec.Command("explorer.exe", extractDir).Start()
	return "A380X Native MSFS 2024 Livery Creator Package installed\r\n" + extractDir, nil
}

func downloadProgressText(label string, done, total int64) string {
	if total <= 0 {
		return fmt.Sprintf("%s\r\n%.1f MB downloaded", label, float64(done)/(1024*1024))
	}
	pct := float64(done) * 100 / float64(total)
	return fmt.Sprintf("%s\r\n%.1f / %.1f MB  (%.1f%%)", label, float64(done)/(1024*1024), float64(total)/(1024*1024), pct)
}

type progressWriter struct {
	w        io.Writer
	done     int64
	total    int64
	last     time.Time
	progress func(int64, int64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.done += int64(n)
	if p.progress != nil && (time.Since(p.last) >= 500*time.Millisecond || p.done == p.total) {
		p.last = time.Now()
		p.progress(p.done, p.total)
	}
	return n, err
}

func downloadOfficialFile(url, dest string, progress func(int64, int64)) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	part := dest + ".part"
	var start int64
	if st, err := os.Stat(part); err == nil {
		start = st.Size()
	}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "MSFS-Livery-Studio/0.4.2")
	if start > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", start))
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("Download server response error: %s", resp.Status)
	}
	flags := os.O_CREATE | os.O_WRONLY
	if resp.StatusCode == http.StatusPartialContent && start > 0 {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
		start = 0
	}
	f, err := os.OpenFile(part, flags, 0644)
	if err != nil {
		return err
	}
	total := resp.ContentLength
	if total > 0 {
		total += start
	}
	pw := &progressWriter{w: f, done: start, total: total, last: time.Now(), progress: progress}
	_, copyErr := io.Copy(pw, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if total > 0 {
		if st, err := os.Stat(part); err != nil || st.Size() != total {
			if err != nil {
				return err
			}
			return fmt.Errorf("Downloaded size does not match: %d / %d", st.Size(), total)
		}
	}
	_ = os.Remove(dest)
	if err := os.Rename(part, dest); err != nil {
		return err
	}
	if progress != nil {
		progress(total, total)
	}
	return nil
}

func findArchiveExtractor() (string, string) {
	if p, err := exec.LookPath("7z.exe"); err == nil {
		return p, "7zip"
	}
	if p, err := exec.LookPath("7zz.exe"); err == nil {
		return p, "7zip"
	}
	for _, p := range []string{
		filepath.Join(os.Getenv("ProgramFiles"), "7-Zip", "7z.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "7-Zip", "7z.exe"),
	} {
		if _, err := os.Stat(p); err == nil {
			return p, "7zip"
		}
	}
	if p, err := exec.LookPath("WinRAR.exe"); err == nil {
		return p, "winrar"
	}
	for _, p := range []string{
		filepath.Join(os.Getenv("ProgramFiles"), "WinRAR", "WinRAR.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "WinRAR", "WinRAR.exe"),
	} {
		if _, err := os.Stat(p); err == nil {
			return p, "winrar"
		}
	}
	return "", ""
}

func extractZipSecure(zipPath, dest string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := os.MkdirAll(dest, 0755); err != nil {
		return err
	}
	cleanRoot := filepath.Clean(dest) + string(os.PathSeparator)
	for _, f := range r.File {
		out := filepath.Join(dest, filepath.FromSlash(f.Name))
		cleanOut := filepath.Clean(out)
		if cleanOut != filepath.Clean(dest) && !strings.HasPrefix(cleanOut, cleanRoot) {
			return fmt.Errorf("Unsafe path inside ZIP: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(cleanOut, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(cleanOut), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		tmp := cleanOut + ".extracting"
		w, err := os.Create(tmp)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(w, rc)
		rErr, wErr := rc.Close(), w.Close()
		if copyErr != nil {
			_ = os.Remove(tmp)
			return copyErr
		}
		if rErr != nil {
			_ = os.Remove(tmp)
			return rErr
		}
		if wErr != nil {
			_ = os.Remove(tmp)
			return wErr
		}
		_ = os.Remove(cleanOut)
		if err := os.Rename(tmp, cleanOut); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	return nil
}

func (t *ToolState) scanPaintkit(root string) {
	t.startTask("Inspecting the A380X Paintkit files.", func() (string, error) {
		st, err := os.Stat(root)
		if err != nil || !st.IsDir() {
			return "", errors.New("Could not read the Paintkit folder")
		}
		counts := map[string]int{}
		files := []string{}
		err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if info.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			counts[ext]++
			if len(files) < 4000 {
				if rel, e := filepath.Rel(root, path); e == nil {
					files = append(files, filepath.ToSlash(rel))
				}
			}
			return nil
		})
		if err != nil {
			return "", err
		}
		local := os.Getenv("LOCALAPPDATA")
		cfgDir := filepath.Join(local, "MSFS Livery Studio")
		_ = os.MkdirAll(cfgDir, 0755)
		cfg := map[string]any{"aircraft": "FlyByWire A380X", "paintkit_path": root, "scanned_at": time.Now().Format(time.RFC3339), "counts": counts, "files": files}
		b, _ := json.MarshalIndent(cfg, "", "  ")
		_ = os.WriteFile(filepath.Join(cfgDir, "a380x-paintkit-profile.json"), b, 0644)
		keys := make([]string, 0, len(counts))
		for k := range counts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		lines := []string{"Paintkit connected"}
		for _, k := range keys {
			lines = append(lines, fmt.Sprintf("%s: %d", k, counts[k]))
		}
		return strings.Join(lines, "\r\n"), nil
	})
}

type packageFields struct{ Title, Variation, Registration, Manufacturer, Model, Creator, Description, Base string }

func (t *ToolState) packageFields() packageFields {
	return packageFields{t.get(TID_TITLE_EDIT), t.get(TID_VARIATION_EDIT), t.get(TID_REG_EDIT), t.get(TID_MANUFACTURER_EDIT), t.get(TID_MODEL_EDIT), t.get(TID_CREATOR_EDIT), t.get(TID_DESCRIPTION_EDIT), t.get(TID_BASE_EDIT)}
}

func (t *ToolState) buildPackage() (string, error) {
	src, out := t.get(TID_SOURCE_EDIT), t.get(TID_OUTPUT_EDIT)
	f := t.packageFields()
	if src == "" || out == "" || f.Title == "" || f.Variation == "" {
		return "", errors.New("Enter the texture source, output folder, package title, and display name")
	}
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return "", errors.New("Could not read the texture source folder")
	}
	slug := sanitizeName(f.Variation)
	if slug == "" {
		slug = sanitizeName(f.Title)
	}
	if slug == "" {
		return "", errors.New("Could not create a valid package name")
	}
	root := filepath.Join(out, slug)
	sim := filepath.Join(root, "SimObjects", "Airplanes", "FBW_A380X_"+slug)
	tex := filepath.Join(sim, "texture."+slug)
	panel := filepath.Join(sim, "panel."+slug)
	if err := os.MkdirAll(tex, 0755); err != nil {
		return "", err
	}
	if err := os.MkdirAll(panel, 0755); err != nil {
		return "", err
	}
	if err := copyTextureFiles(src, tex); err != nil {
		return "", err
	}
	aircraft := buildAircraftCFG(slug, f)
	if err := os.WriteFile(filepath.Join(sim, "aircraft.cfg"), []byte(aircraft), 0644); err != nil {
		return "", err
	}
	textureCFG := "[fltsim]\r\n"
	if f.Base != "" {
		textureCFG += "fallback.1=..\\..\\" + f.Base + "\\texture\r\n"
	}
	_ = os.WriteFile(filepath.Join(tex, "texture.cfg"), []byte(textureCFG), 0644)
	panelCFG := "[VARIATION]\r\noverride_base_container=1\r\n"
	_ = os.WriteFile(filepath.Join(panel, "panel.cfg"), []byte(panelCFG), 0644)
	manifest := map[string]any{"dependencies": []any{}, "content_type": "AIRCRAFT", "title": f.Title, "manufacturer": f.Manufacturer, "creator": f.Creator, "package_version": "0.4.2", "minimum_game_version": "1.30.12", "release_notes": map[string]any{"neutral": map[string]string{"LastUpdate": "", "OlderHistory": ""}}}
	mb, _ := json.MarshalIndent(manifest, "", "  ")
	_ = os.WriteFile(filepath.Join(root, "manifest.json"), mb, 0644)
	if f.Description != "" {
		_ = os.WriteFile(filepath.Join(root, "README.txt"), []byte(f.Description+"\r\n"), 0644)
	}
	thumb := t.get(TID_THUMB_EDIT)
	if thumb != "" {
		_ = resizeToJPEG(thumb, filepath.Join(sim, "thumbnail.jpg"), 768, 432)
	}
	if err := writeLayout(root); err != nil {
		return "", err
	}
	t.lastPackageRoot = root
	return root, nil
}

func buildAircraftCFG(slug string, f packageFields) string {
	q := func(v string) string { return strings.ReplaceAll(v, "\"", "'") }
	var b strings.Builder
	b.WriteString("[VERSION]\r\nmajor=1\r\nminor=0\r\n\r\n")
	if f.Base != "" {
		b.WriteString("[VARIATION]\r\nbase_container=..\\" + f.Base + "\r\n\r\n")
	}
	b.WriteString("[FLTSIM.0]\r\n")
	b.WriteString("title=\"" + q(f.Title) + "\"\r\n")
	b.WriteString("model=\r\npanel=" + slug + "\r\nsound=\r\ntexture=" + slug + "\r\n")
	b.WriteString("ui_variation=\"" + q(f.Variation) + "\"\r\n")
	if f.Manufacturer != "" {
		b.WriteString("ui_manufacturer=\"" + q(f.Manufacturer) + "\"\r\n")
	}
	if f.Model != "" {
		b.WriteString("ui_type=\"" + q(f.Model) + "\"\r\n")
	}
	if f.Creator != "" {
		b.WriteString("ui_createdby=\"" + q(f.Creator) + "\"\r\n")
	}
	if f.Registration != "" {
		b.WriteString("atc_id=\"" + q(f.Registration) + "\"\r\n")
	}
	b.WriteString("isAirTraffic=0\r\nisUserSelectable=1\r\n")
	return b.String()
}

func sanitizeName(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			if b.Len() > 0 {
				b.WriteByte('_')
			}
		}
	}
	return strings.Trim(b.String(), "_")
}
func copyTextureFiles(src, dst string) error {
	allowed := map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".dds": true, ".ktx2": true, ".json": true, ".flags": true, ".xml": true}
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if !allowed[strings.ToLower(filepath.Ext(path))] {
			return nil
		}
		rel, e := filepath.Rel(src, path)
		if e != nil {
			return e
		}
		out := filepath.Join(dst, rel)
		if e = os.MkdirAll(filepath.Dir(out), 0755); e != nil {
			return e
		}
		in, e := os.Open(path)
		if e != nil {
			return e
		}
		o, e := os.Create(out)
		if e != nil {
			in.Close()
			return e
		}
		_, copyErr := io.Copy(o, in)
		inErr := in.Close()
		outErr := o.Close()
		if copyErr != nil {
			return copyErr
		}
		if inErr != nil {
			return inErr
		}
		return outErr
	})
}

type layoutEntry struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Date int64  `json:"date"`
}

func writeLayout(root string) error {
	var entries []layoutEntry
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(root, path)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		if strings.EqualFold(rel, "layout.json") {
			return nil
		}
		entries = append(entries, layoutEntry{rel, info.Size(), toFileTime(info.ModTime())})
		return nil
	})
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	b, e := json.MarshalIndent(map[string]any{"content": entries}, "", "  ")
	if e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(root, "layout.json"), b, 0644)
}
func toFileTime(t time.Time) int64 { return t.UTC().UnixNano()/100 + 116444736000000000 }

func createTextureSidecars(root string) error {
	if root == "" {
		return errors.New("Select a texture source folder")
	}
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".png" && ext != ".dds" {
			return nil
		}
		if err := os.WriteFile(path+".FLAGS", []byte("_DEFAULT=QUALITYHIGH\r\n"), 0644); err != nil {
			return err
		}
		if ext == ".dds" {
			obj := map[string]any{"SourceFileDate": toFileTime(info.ModTime()), "MaterialStage": "MTL_BITMAP_DECAL0", "Flags": []string{"FL_BITMAP_BILINEAR", "FL_BITMAP_COMPRESSION", "FL_BITMAP_MIPMAP", "FL_BITMAP_PLATFORM_FORMAT", "FL_BITMAP_QUALITY_HIGH"}}
			b, _ := json.MarshalIndent(obj, "", "  ")
			if err := os.WriteFile(path+".json", b, 0644); err != nil {
				return err
			}
		}
		return nil
	})
}

func runTexconv(texconv, src, out string, toDDS bool) error {
	if texconv == "" {
		return errors.New("Select texconv.exe")
	}
	if src == "" {
		return errors.New("Select a texture source folder")
	}
	if out == "" {
		out = filepath.Join(src, "converted")
	}
	if _, err := os.Stat(texconv); err != nil {
		return errors.New("texconv.exe was not found")
	}
	_ = os.MkdirAll(out, 0755)
	ext := ".png"
	if !toDDS {
		ext = ".dds"
	}
	var files []string
	_ = filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.EqualFold(filepath.Ext(path), ext) {
			files = append(files, path)
		}
		return nil
	})
	if len(files) == 0 {
		return errors.New("No files were found to convert")
	}
	for _, f := range files {
		args := []string{"-y", "-m", "0", "-o", out}
		if toDDS {
			args = append(args, "-f", "BC7_UNORM")
		} else {
			args = append(args, "-ft", "png")
		}
		args = append(args, f)
		cmd := exec.Command(texconv, args...)
		if b, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%s\n%s", err, strings.TrimSpace(string(b)))
		}
	}
	return nil
}

func (t *ToolState) createThumbnail() (string, error) {
	in := t.get(TID_THUMB_EDIT)
	if in == "" {
		return "", errors.New("Select a thumbnail image")
	}
	out := t.get(TID_OUTPUT_EDIT)
	if out == "" {
		return "", errors.New("Select an output folder")
	}
	_ = os.MkdirAll(out, 0755)
	p := filepath.Join(out, "thumbnail.jpg")
	if t.lastPackageRoot != "" { // prefer aircraft folder when package exists
		var sim string
		_ = filepath.Walk(filepath.Join(t.lastPackageRoot, "SimObjects", "Airplanes"), func(path string, info os.FileInfo, err error) error {
			if err == nil && info.IsDir() && path != filepath.Join(t.lastPackageRoot, "SimObjects", "Airplanes") && sim == "" {
				sim = path
				return filepath.SkipDir
			}
			return nil
		})
		if sim != "" {
			p = filepath.Join(sim, "thumbnail.jpg")
		}
	}
	return p, resizeToJPEG(in, p, 768, 432)
}
func resizeToJPEG(in, out string, w, h int) error {
	f, e := os.Open(in)
	if e != nil {
		return e
	}
	img, _, e := image.Decode(f)
	f.Close()
	if e != nil {
		return e
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	b := img.Bounds()
	for y := 0; y < h; y++ {
		sy := b.Min.Y + y*b.Dy()/h
		for x := 0; x < w; x++ {
			sx := b.Min.X + x*b.Dx()/w
			dst.Set(x, y, img.At(sx, sy))
		}
	}
	if e = os.MkdirAll(filepath.Dir(out), 0755); e != nil {
		return e
	}
	o, e := os.Create(out)
	if e != nil {
		return e
	}
	defer o.Close()
	return jpeg.Encode(o, dst, &jpeg.Options{Quality: 92})
}

func extractGLTFTextures(path, outRoot string) (string, error) {
	if path == "" {
		return "", errors.New("Select a glTF or GLB file")
	}
	if outRoot == "" {
		outRoot = filepath.Join(filepath.Dir(path), "gltf-extracted")
	}
	out := filepath.Join(outRoot, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	if err := os.MkdirAll(out, 0755); err != nil {
		return "", err
	}
	var doc map[string]any
	var binChunk []byte
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".glb" {
		b, e := os.ReadFile(path)
		if e != nil {
			return "", e
		}
		d, bin, e := parseGLB(b)
		if e != nil {
			return "", e
		}
		doc = d
		binChunk = bin
	} else {
		b, e := os.ReadFile(path)
		if e != nil {
			return "", e
		}
		if e = json.Unmarshal(b, &doc); e != nil {
			return "", e
		}
	}
	imgs, _ := doc["images"].([]any)
	views, _ := doc["bufferViews"].([]any)
	extracted := []map[string]any{}
	for i, v := range imgs {
		im, _ := v.(map[string]any)
		name := stringValue(im["name"])
		if name == "" {
			name = fmt.Sprintf("image_%03d", i+1)
		}
		mime := stringValue(im["mimeType"])
		var data []byte
		source := ""
		if uri := stringValue(im["uri"]); uri != "" {
			source = uri
			if strings.HasPrefix(uri, "data:") {
				comma := strings.Index(uri, ",")
				if comma > 0 {
					data, _ = base64.StdEncoding.DecodeString(uri[comma+1:])
					if mime == "" {
						mime = strings.TrimPrefix(strings.Split(uri[:comma], ";")[0], "data:")
					}
				}
			} else {
				data, _ = os.ReadFile(filepath.Join(filepath.Dir(path), filepath.FromSlash(uri)))
			}
		}
		if data == nil && binChunk != nil {
			idx := intValue(im["bufferView"])
			if idx >= 0 && idx < len(views) {
				bv, _ := views[idx].(map[string]any)
				off := intValue(bv["byteOffset"])
				ln := intValue(bv["byteLength"])
				if off >= 0 && ln > 0 && off+ln <= len(binChunk) {
					data = append([]byte(nil), binChunk[off:off+ln]...)
					source = fmt.Sprintf("bufferView:%d", idx)
				}
			}
		}
		if len(data) == 0 {
			continue
		}
		suffix := mimeExtension(mime, data)
		file := sanitizeName(name)
		if file == "" {
			file = fmt.Sprintf("image_%03d", i+1)
		}
		file += suffix
		_ = os.WriteFile(filepath.Join(out, file), data, 0644)
		extracted = append(extracted, map[string]any{"index": i, "name": name, "file": file, "mime_type": mime, "source": source})
	}
	texMap := buildTextureMap(doc, extracted)
	b, _ := json.MarshalIndent(texMap, "", "  ")
	_ = os.WriteFile(filepath.Join(out, "texture-map.json"), b, 0644)
	return fmt.Sprintf("%s\r\nExtracted images: %d", out, len(extracted)), nil
}
func parseGLB(b []byte) (map[string]any, []byte, error) {
	if len(b) < 20 || string(b[:4]) != "glTF" {
		return nil, nil, errors.New("The file is not a valid GLB")
	}
	off := 12
	var jsonBytes, bin []byte
	for off+8 <= len(b) {
		ln := int(binary.LittleEndian.Uint32(b[off : off+4]))
		typ := binary.LittleEndian.Uint32(b[off+4 : off+8])
		off += 8
		if off+ln > len(b) {
			return nil, nil, errors.New("The GLB chunk length is invalid")
		}
		chunk := b[off : off+ln]
		off += ln
		if typ == 0x4E4F534A {
			jsonBytes = bytes.TrimRight(chunk, "\x00 \t\r\n")
		} else if typ == 0x004E4942 {
			bin = chunk
		}
	}
	if len(jsonBytes) == 0 {
		return nil, nil, errors.New("The GLB JSON chunk is missing")
	}
	var doc map[string]any
	if err := json.Unmarshal(jsonBytes, &doc); err != nil {
		return nil, nil, err
	}
	return doc, bin, nil
}
func buildTextureMap(doc map[string]any, images []map[string]any) map[string]any {
	textures, _ := doc["textures"].([]any)
	materials, _ := doc["materials"].([]any)
	entries := []map[string]any{}
	for i, mv := range materials {
		m, _ := mv.(map[string]any)
		refs := map[string]int{}
		collectTextureRefs(m, "", refs)
		entries = append(entries, map[string]any{"index": i, "name": stringValue(m["name"]), "texture_refs": refs})
	}
	return map[string]any{"images": images, "texture_count": len(textures), "materials": entries}
}
func collectTextureRefs(v any, path string, out map[string]int) {
	switch x := v.(type) {
	case map[string]any:
		for k, vv := range x {
			p := k
			if path != "" {
				p = path + "." + k
			}
			if k == "index" {
				if i := intValue(vv); i >= 0 {
					out[path] = i
				}
			} else {
				collectTextureRefs(vv, p, out)
			}
		}
	case []any:
		for i, vv := range x {
			collectTextureRefs(vv, path+"["+strconv.Itoa(i)+"]", out)
		}
	}
}
func stringValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
func intValue(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case json.Number:
		i, _ := strconv.Atoi(string(x))
		return i
	}
	return -1
}
func mimeExtension(mime string, data []byte) string {
	switch strings.ToLower(mime) {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/ktx2":
		return ".ktx2"
	case "image/vnd-ms.dds":
		return ".dds"
	}
	if len(data) > 4 {
		if bytes.Equal(data[:4], []byte{0x89, 'P', 'N', 'G'}) {
			return ".png"
		}
		if data[0] == 0xFF && data[1] == 0xD8 {
			return ".jpg"
		}
		if string(data[:4]) == "DDS " {
			return ".dds"
		}
	}
	return ".bin"
}

func browseFolder(owner uintptr, title string) string {
	display := make([]uint16, 260)
	bi := BROWSEINFO{HwndOwner: owner, PszDisplayName: &display[0], LpszTitle: u16(title), UlFlags: BIF_RETURNONLYFSDIRS | BIF_EDITBOX | BIF_NEWDIALOGSTYLE}
	pidl, _, _ := toolsSHBrowseForFolder.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return ""
	}
	defer toolsCoTaskMemFree.Call(pidl)
	buf := make([]uint16, 32768)
	ok, _, _ := toolsSHGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&buf[0])))
	if ok == 0 {
		return ""
	}
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return string(utf16.Decode(buf[:n]))
}

var _ color.Color
