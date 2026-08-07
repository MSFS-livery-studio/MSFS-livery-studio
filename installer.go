//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

//go:embed build/payload.exe
var appExe []byte

//go:embed README.md
var readme []byte

//go:embed build/a380x_profile.zip
var a380xProfileZip []byte

const (
	productName = "MSFS Livery Studio"
	version     = "0.5.1"
	windowTitle = "MSFS Livery Studio Setup"

	WM_CREATE       = 0x0001
	WM_DESTROY      = 0x0002
	WM_CLOSE        = 0x0010
	WM_COMMAND      = 0x0111
	WM_SETFONT      = 0x0030
	WM_APP_PROGRESS = 0x8001
	WM_APP_DONE     = 0x8002
	WM_USER         = 0x0400

	WS_OVERLAPPED  = 0x00000000
	WS_CAPTION     = 0x00C00000
	WS_SYSMENU     = 0x00080000
	WS_MINIMIZEBOX = 0x00020000
	WS_VISIBLE     = 0x10000000
	WS_CHILD       = 0x40000000
	WS_TABSTOP     = 0x00010000

	BS_PUSHBUTTON = 0x00000000
	SS_LEFT       = 0x00000000
	SS_CENTER     = 0x00000001

	SW_SHOW = 5

	COLOR_WINDOW    = 5
	IDC_ARROW       = 32512
	IDI_APPLICATION = 32512

	PBM_SETPOS      = WM_USER + 2
	PBM_SETRANGE32  = WM_USER + 6
	PBM_SETSTATE    = WM_USER + 16
	PBM_SETBARCOLOR = WM_USER + 9
	PBST_NORMAL     = 1

	ID_FINISH = 1001

	CREATE_NO_WINDOW = 0x08000000
)

type POINT struct{ X, Y int32 }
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
type INITCOMMONCONTROLSEX struct {
	DwSize uint32
	DwICC  uint32
}

type setupUIState struct {
	mu       sync.Mutex
	hwnd     uintptr
	progress uintptr
	status   uintptr
	detail   uintptr
	finish   uintptr
	font     uintptr
	fontBold uintptr
	percent  int
	text     string
	errText  string
	appPath  string
	done     bool
}

var setupUI setupUIState

var (
	user32                   = syscall.NewLazyDLL("user32.dll")
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	gdi32                    = syscall.NewLazyDLL("gdi32.dll")
	comctl32                 = syscall.NewLazyDLL("comctl32.dll")
	procRegisterClassEx      = user32.NewProc("RegisterClassExW")
	procCreateWindowEx       = user32.NewProc("CreateWindowExW")
	procDefWindowProc        = user32.NewProc("DefWindowProcW")
	procShowWindow           = user32.NewProc("ShowWindow")
	procUpdateWindow         = user32.NewProc("UpdateWindow")
	procGetMessage           = user32.NewProc("GetMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procDispatchMessage      = user32.NewProc("DispatchMessageW")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procPostMessage          = user32.NewProc("PostMessageW")
	procLoadCursor           = user32.NewProc("LoadCursorW")
	procLoadIcon             = user32.NewProc("LoadIconW")
	procSendMessage          = user32.NewProc("SendMessageW")
	procSetWindowText        = user32.NewProc("SetWindowTextW")
	procEnableWindow         = user32.NewProc("EnableWindow")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procGetSystemMetrics     = user32.NewProc("GetSystemMetrics")
	procMessageBox           = user32.NewProc("MessageBoxW")
	procSetProcessDPIAware   = user32.NewProc("SetProcessDPIAware")
	procCreateFont           = gdi32.NewProc("CreateFontW")
	procDeleteObject         = gdi32.NewProc("DeleteObject")
	procGetModuleHandle      = kernel32.NewProc("GetModuleHandleW")
	procInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")
)

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func messageBox(owner uintptr, text, title string, flags uint32) int {
	r, _, _ := procMessageBox.Call(owner, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), uintptr(flags))
	return int(r)
}

func main() {
	runtime.LockOSThread()
	if len(os.Args) > 1 && os.Args[1] == "--uninstall" {
		uninstall()
		return
	}
	showInstaller()
}

func showInstaller() {
	procSetProcessDPIAware.Call()
	icc := INITCOMMONCONTROLSEX{DwSize: uint32(unsafe.Sizeof(INITCOMMONCONTROLSEX{})), DwICC: 0x00000020}
	procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))

	hinst, _, _ := procGetModuleHandle.Call(0)
	className := u16("MSFSLiveryStudioSetupV050")
	cursor, _, _ := procLoadCursor.Call(0, IDC_ARROW)
	icon, _, _ := procLoadIcon.Call(0, IDI_APPLICATION)
	wc := WNDCLASSEX{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEX{})),
		LpfnWndProc:   syscall.NewCallback(setupWndProc),
		HInstance:     hinst,
		HIcon:         icon,
		HCursor:       cursor,
		HbrBackground: uintptr(COLOR_WINDOW + 1),
		LpszClassName: className,
		HIconSm:       icon,
	}
	if r, _, _ := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		messageBox(0, "Could not initialize the setup window.", windowTitle, 0x10)
		return
	}

	const width, height = 620, 285
	screenW, _, _ := procGetSystemMetrics.Call(0)
	screenH, _, _ := procGetSystemMetrics.Call(1)
	x := (int(screenW) - width) / 2
	y := (int(screenH) - height) / 2
	style := uintptr(WS_OVERLAPPED | WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX | WS_VISIBLE)
	hwnd, _, err := procCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(u16(windowTitle))),
		style,
		uintptr(x), uintptr(y), width, height,
		0, 0, hinst, 0,
	)
	if hwnd == 0 {
		messageBox(0, "Could not create the setup window.\n"+err.Error(), windowTitle, 0x10)
		return
	}
	setupUI.hwnd = hwnd
	procShowWindow.Call(hwnd, SW_SHOW)
	procUpdateWindow.Call(hwnd)

	var msg MSG
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func setupWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case WM_CREATE:
		setupUI.hwnd = hwnd
		createSetupControls(hwnd)
		go installWorker()
		return 0
	case WM_APP_PROGRESS:
		applyProgressToWindow()
		return 0
	case WM_APP_DONE:
		applyProgressToWindow()
		setupUI.mu.Lock()
		errText := setupUI.errText
		appPath := setupUI.appPath
		setupUI.mu.Unlock()
		procEnableWindow.Call(setupUI.finish, 1)
		procSetWindowText.Call(setupUI.finish, uintptr(unsafe.Pointer(u16("Finish"))))
		if errText != "" {
			messageBox(hwnd, "Installation failed.\n\n"+errText+"\n\nSee %TEMP%\\MSFS_Livery_Studio_Setup.log for details.", windowTitle, 0x10)
		} else if messageBox(hwnd, "MSFS Livery Studio was installed successfully.\n\nLaunch it now?", windowTitle, 0x44) == 6 {
			cmd := exec.Command(appPath)
			cmd.Dir = filepath.Dir(appPath)
			if err := cmd.Start(); err != nil {
				messageBox(hwnd, "The application could not be launched automatically.\n\nUse the desktop shortcut instead.\n\n"+err.Error(), windowTitle, 0x30)
			}
		}
		return 0
	case WM_COMMAND:
		if int(wParam&0xFFFF) == ID_FINISH {
			setupUI.mu.Lock()
			done := setupUI.done
			setupUI.mu.Unlock()
			if done {
				procDestroyWindow.Call(hwnd)
			}
		}
		return 0
	case WM_CLOSE:
		setupUI.mu.Lock()
		done := setupUI.done
		setupUI.mu.Unlock()
		if done {
			procDestroyWindow.Call(hwnd)
		} else {
			messageBox(hwnd, "Installation is still in progress. Please wait until it finishes.", windowTitle, 0x40)
		}
		return 0
	case WM_DESTROY:
		if setupUI.font != 0 {
			procDeleteObject.Call(setupUI.font)
		}
		if setupUI.fontBold != 0 {
			procDeleteObject.Call(setupUI.fontBold)
		}
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func createSetupControls(hwnd uintptr) {
	hinst, _, _ := procGetModuleHandle.Call(0)
	setupUI.font = createFont(17, 400)
	setupUI.fontBold = createFont(24, 700)
	create := func(class, text string, style uintptr, x, y, w, h, id int, font uintptr) uintptr {
		ctrl, _, _ := procCreateWindowEx.Call(
			0,
			uintptr(unsafe.Pointer(u16(class))),
			uintptr(unsafe.Pointer(u16(text))),
			uintptr(WS_CHILD|WS_VISIBLE)|style,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			hwnd, uintptr(id), hinst, 0,
		)
		if font != 0 {
			procSendMessage.Call(ctrl, WM_SETFONT, font, 1)
		}
		return ctrl
	}

	create("STATIC", "Installing MSFS Livery Studio", SS_LEFT, 28, 24, 550, 34, 0, setupUI.fontBold)
	setupUI.detail = create("STATIC", "The application is being installed for the current Windows user.", SS_LEFT, 30, 66, 550, 24, 0, setupUI.font)
	setupUI.progress = create("msctls_progress32", "", 0x00000001, 30, 108, 550, 24, 0, 0)
	procSendMessage.Call(setupUI.progress, PBM_SETRANGE32, 0, 100)
	procSendMessage.Call(setupUI.progress, PBM_SETSTATE, PBST_NORMAL, 0)
	procSendMessage.Call(setupUI.progress, PBM_SETBARCOLOR, 0, 0x0043A02E)
	setupUI.status = create("STATIC", "Preparing installation…", SS_LEFT, 30, 144, 550, 48, 0, setupUI.font)
	setupUI.finish = create("BUTTON", "Please wait", BS_PUSHBUTTON|WS_TABSTOP, 452, 206, 128, 36, ID_FINISH, setupUI.font)
	procEnableWindow.Call(setupUI.finish, 0)
}

func createFont(size, weight int) uintptr {
	font, _, _ := procCreateFont.Call(
		^uintptr(size-1), 0, 0, 0, uintptr(weight),
		0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(u16("Segoe UI"))),
	)
	return font
}

func updateProgress(percent int, text string) {
	setupUI.mu.Lock()
	setupUI.percent = percent
	setupUI.text = text
	hwnd := setupUI.hwnd
	setupUI.mu.Unlock()
	if hwnd != 0 {
		procPostMessage.Call(hwnd, WM_APP_PROGRESS, 0, 0)
	}
}

func applyProgressToWindow() {
	setupUI.mu.Lock()
	percent := setupUI.percent
	text := setupUI.text
	done := setupUI.done
	errText := setupUI.errText
	setupUI.mu.Unlock()
	if setupUI.progress != 0 {
		procSendMessage.Call(setupUI.progress, PBM_SETPOS, uintptr(percent), 0)
	}
	if setupUI.status != 0 {
		if done && errText == "" {
			text = "Installation complete."
		} else if done && errText != "" {
			text = "Installation failed."
		}
		procSetWindowText.Call(setupUI.status, uintptr(unsafe.Pointer(u16(text))))
	}
}

func installWorker() {
	appPath, err := performInstall()
	setupUI.mu.Lock()
	setupUI.done = true
	setupUI.appPath = appPath
	if err != nil {
		setupUI.errText = err.Error()
		setupUI.percent = 100
		setupUI.text = "Installation failed."
	} else {
		setupUI.percent = 100
		setupUI.text = "Installation complete."
	}
	hwnd := setupUI.hwnd
	setupUI.mu.Unlock()
	procPostMessage.Call(hwnd, WM_APP_DONE, 0, 0)
}

func performInstall() (string, error) {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("could not locate the user profile: %w", err)
		}
		local = filepath.Join(home, "AppData", "Local")
	}

	rootDir := filepath.Join(local, "Programs", productName)
	versionDir := filepath.Join(rootDir, "app-"+version)
	appPath := filepath.Join(versionDir, productName+".exe")
	readmePath := filepath.Join(rootDir, "README.txt")
	uninstallPath := filepath.Join(rootDir, "Uninstall.exe")
	logPath := filepath.Join(os.TempDir(), "MSFS_Livery_Studio_Setup.log")

	writeLog(logPath, "install start: "+versionDir)
	updateProgress(5, "Closing any running copy of MSFS Livery Studio…")
	_ = runHidden("taskkill", "/IM", productName+".exe", "/T", "/F")
	time.Sleep(250 * time.Millisecond)

	updateProgress(12, "Creating the installation folder…")
	if err := os.MkdirAll(versionDir, 0755); err != nil {
		return "", installError(logPath, "could not create the installation folder", versionDir, err)
	}

	updateProgress(24, "Writing the application files…")
	tmpPath := appPath + ".installing"
	_ = os.Remove(tmpPath)
	if err := os.WriteFile(tmpPath, appExe, 0755); err != nil {
		return "", installError(logPath, "could not write the application executable", tmpPath, err)
	}

	updateProgress(40, "Verifying the application files…")
	if err := verifyFile(tmpPath, appExe); err != nil {
		_ = os.Remove(tmpPath)
		return "", installError(logPath, "application file verification failed", tmpPath, err)
	}
	_ = os.Remove(appPath)
	if err := os.Rename(tmpPath, appPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", installError(logPath, "could not move the application to its final location", appPath, err)
	}

	updateProgress(52, "Installing documentation and version information…")
	if err := os.WriteFile(readmePath, readme, 0644); err != nil {
		writeLog(logPath, "warning: readme write failed: "+err.Error())
	}
	if err := os.WriteFile(filepath.Join(rootDir, "current.txt"), []byte(version+"\r\n"+appPath+"\r\n"), 0644); err != nil {
		writeLog(logPath, "warning: current marker failed: "+err.Error())
	}

	updateProgress(63, "Installing the A380X surface projection profile…")
	profileRoot := filepath.Join(local, "MSFS Livery Studio", "Profiles")
	if err := installA380XProfile(profileRoot); err != nil {
		return "", installError(logPath, "could not install the built-in A380X profile", profileRoot, err)
	}
	writeLog(logPath, "A380X surface profile installed: "+filepath.Join(profileRoot, "A380X"))

	updateProgress(72, "Creating the uninstaller and user folders…")
	self, err := os.Executable()
	if err == nil {
		if b, readErr := os.ReadFile(self); readErr == nil {
			if writeErr := os.WriteFile(uninstallPath, b, 0755); writeErr != nil {
				writeLog(logPath, "warning: uninstaller write failed: "+writeErr.Error())
			}
		}
	}
	home, _ := os.UserHomeDir()
	documents := filepath.Join(home, "Documents", productName)
	for _, name := range []string{"Projects", "Exports", "Logs"} {
		if err := os.MkdirAll(filepath.Join(documents, name), 0755); err != nil {
			writeLog(logPath, "warning: documents folder failed: "+err.Error())
		}
	}

	updateProgress(82, "Creating Start menu and desktop shortcuts…")
	startMenu := filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs")
	desktop := filepath.Join(home, "Desktop")
	if err := createShortcut(filepath.Join(startMenu, productName+".lnk"), appPath, versionDir); err != nil {
		writeLog(logPath, "warning: start menu shortcut failed: "+err.Error())
	}
	if err := createShortcut(filepath.Join(desktop, productName+".lnk"), appPath, versionDir); err != nil {
		writeLog(logPath, "warning: desktop shortcut failed: "+err.Error())
	}

	updateProgress(90, "Registering the application with Windows…")
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\MSFS Livery Studio`
	_ = runHidden("reg", "add", key, "/v", "DisplayName", "/t", "REG_SZ", "/d", productName, "/f")
	_ = runHidden("reg", "add", key, "/v", "DisplayVersion", "/t", "REG_SZ", "/d", version, "/f")
	_ = runHidden("reg", "add", key, "/v", "Publisher", "/t", "REG_SZ", "/d", "MSFS Livery Studio", "/f")
	_ = runHidden("reg", "add", key, "/v", "InstallLocation", "/t", "REG_SZ", "/d", rootDir, "/f")
	_ = runHidden("reg", "add", key, "/v", "DisplayIcon", "/t", "REG_SZ", "/d", appPath, "/f")
	_ = runHidden("reg", "add", key, "/v", "UninstallString", "/t", "REG_SZ", "/d", `"`+uninstallPath+`" --uninstall`, "/f")
	_ = runHidden("reg", "add", `HKCU\Software\Classes\.mlsproj`, "/ve", "/t", "REG_SZ", "/d", "MSFSLiveryStudio.Project", "/f")
	_ = runHidden("reg", "add", `HKCU\Software\Classes\MSFSLiveryStudio.Project\DefaultIcon`, "/ve", "/t", "REG_SZ", "/d", appPath+",0", "/f")
	_ = runHidden("reg", "add", `HKCU\Software\Classes\MSFSLiveryStudio.Project\shell\open\command`, "/ve", "/t", "REG_SZ", "/d", `"`+appPath+`" "%1"`, "/f")

	updateProgress(97, "Removing obsolete application versions…")
	cleanupOldVersions(rootDir, versionDir, logPath)
	writeLog(logPath, "install complete: "+appPath)
	updateProgress(100, "Installation complete.")
	return appPath, nil
}

func uninstall() {
	local := os.Getenv("LOCALAPPDATA")
	rootDir := filepath.Join(local, "Programs", productName)
	if messageBox(0, "Remove MSFS Livery Studio?\n\nProjects and exported files in Documents will be preserved.", "MSFS Livery Studio Uninstall", 0x21) != 1 {
		return
	}
	_ = runHidden("taskkill", "/IM", productName+".exe", "/T", "/F")
	home, _ := os.UserHomeDir()
	_ = os.Remove(filepath.Join(home, "Desktop", productName+".lnk"))
	_ = os.Remove(filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", productName+".lnk"))
	_ = runHidden("reg", "delete", `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\MSFS Livery Studio`, "/f")
	_ = runHidden("reg", "delete", `HKCU\Software\Classes\.mlsproj`, "/f")
	_ = runHidden("reg", "delete", `HKCU\Software\Classes\MSFSLiveryStudio.Project`, "/f")
	cmdline := fmt.Sprintf(`timeout /t 2 /nobreak >nul & rmdir /s /q "%s"`, strings.ReplaceAll(rootDir, `"`, ``))
	cmd := hiddenCommand("cmd", "/C", cmdline)
	_ = cmd.Start()
	messageBox(0, "Uninstallation has started.\n\nProjects and exported files will not be deleted.", "MSFS Livery Studio Uninstall", 0x40)
}

func installA380XProfile(profileRoot string) error {
	zr, err := zip.NewReader(bytes.NewReader(a380xProfileZip), int64(len(a380xProfileZip)))
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		clean := filepath.Clean(filepath.FromSlash(f.Name))
		if clean == "." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) || clean == ".." {
			return fmt.Errorf("invalid embedded profile path: %s", f.Name)
		}
		out := filepath.Join(profileRoot, clean)
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(out, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(out), 0755); err != nil {
			return err
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		tmp := out + ".installing"
		w, err := os.Create(tmp)
		if err != nil {
			r.Close()
			return err
		}
		_, copyErr := io.Copy(w, r)
		rErr := r.Close()
		wErr := w.Close()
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
		_ = os.Remove(out)
		if err := os.Rename(tmp, out); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	return nil
}

func verifyFile(path string, expected []byte) error {
	actual, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	a := sha256.Sum256(actual)
	e := sha256.Sum256(expected)
	if a != e {
		return fmt.Errorf("SHA-256 mismatch: expected %s, got %s", hex.EncodeToString(e[:]), hex.EncodeToString(a[:]))
	}
	return nil
}

func cleanupOldVersions(rootDir, keepDir, logPath string) {
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "app-") {
			continue
		}
		p := filepath.Join(rootDir, entry.Name())
		if strings.EqualFold(p, keepDir) {
			continue
		}
		if err := os.RemoveAll(p); err != nil {
			writeLog(logPath, "warning: old version cleanup failed: "+p+": "+err.Error())
		}
	}
}

func installError(logPath, text, path string, err error) error {
	detail := fmt.Sprintf("%s\n\nPath:\n%s\n\nError:\n%s\n\nSetup log:\n%s", text, path, err.Error(), logPath)
	writeLog(logPath, detail)
	return fmt.Errorf("%s", detail)
}

func writeLog(path, line string) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s %s\r\n", time.Now().Format(time.RFC3339), line)
}

func createShortcut(path, target, workdir string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	ps := fmt.Sprintf(`$s=(New-Object -ComObject WScript.Shell).CreateShortcut('%s');$s.TargetPath='%s';$s.WorkingDirectory='%s';$s.IconLocation='%s,0';$s.Save()`, psQuote(path), psQuote(target), psQuote(workdir), psQuote(target))
	cmd := hiddenCommand("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-Command", ps)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func psQuote(s string) string { return strings.ReplaceAll(s, "'", "''") }

func hiddenCommand(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: CREATE_NO_WINDOW}
	return cmd
}

func runHidden(name string, args ...string) error {
	return hiddenCommand(name, args...).Run()
}
