package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/image/bmp"
	"golang.org/x/image/webp"
	"onesnap/internal/config"
	"onesnap/internal/hotkeys"
	"onesnap/internal/library"
	"onesnap/internal/overlay"
	"onesnap/internal/screenshot"
	"onesnap/internal/tray"
	"onesnap/internal/updater"
	winEnum "onesnap/internal/windows"
)

// Version is set at build time via ldflags
var Version = "dev"

var errStaleLibraryScan = errors.New("stale library scan")

// App struct
type App struct {
	ctx              context.Context
	hotkeyManager    *hotkeys.HotkeyManager
	overlayManager   *overlay.Manager
	trayIcon         *tray.TrayIcon
	config           atomic.Pointer[config.Config] // Stores immutable settings snapshots.
	configWriteMu    sync.Mutex
	lastWidth        int
	lastHeight       int
	preCaptureWidth  int // Window size before capture (protected from resize events)
	preCaptureHeight int
	preCaptureX      int  // Window X position before capture
	preCaptureY      int  // Window Y position before capture
	isCapturing      bool // Flag to prevent resize events during capture
	isWindowHidden   bool // Track window visibility state

	// Update flow state
	updatingMu       sync.Mutex
	updateInProgress bool
	updateCancel     context.CancelFunc
	preparedUpdateMu sync.Mutex
	preparedUpdate   *updater.PreparedUpdate
	restarting       atomic.Bool // True while an update restart is in flight

	// Invalidates clipboard writes that are still waiting for the OS clipboard.
	clipboardGeneration atomic.Uint64

	// Library scan cancellation state.
	libraryScanMu               sync.Mutex
	libraryScanCancel           context.CancelFunc
	libraryScanLatestID         int
	libraryScanActiveID         int
	libraryScanCancelledThrough int
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{}
}

// startup is called when the app starts
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		cfg = config.Default()
	}
	a.config.Store(cfg)

	// Initialize hotkey manager
	a.hotkeyManager = hotkeys.NewHotkeyManager()
	a.hotkeyManager.SetCallback(a.onHotkey)

	// Register hotkeys from config
	a.registerHotkeysFromConfig()
	a.hotkeyManager.Start()

	// Initialize overlay manager for native region selection
	a.overlayManager = overlay.NewManager()
	if err := a.overlayManager.Start(); err != nil {
		// Log warning but continue - will fall back to React overlay
		println("Warning: failed to start overlay manager:", err.Error())
	}

	// Initialize system tray with version in tooltip
	a.trayIcon = tray.NewTrayIcon("OneSnap " + Version)
	a.trayIcon.SetCallback(a.onTrayMenu)
	a.trayIcon.SetLanguage(cfg.Language)
	a.trayIcon.SetOnShow(func() {
		runtime.WindowShow(a.ctx)
		a.isWindowHidden = false
		runtime.WindowSetAlwaysOnTop(a.ctx, true)
		runtime.WindowSetAlwaysOnTop(a.ctx, false)
	})
	a.trayIcon.Start()

	// Initialize window size tracking with config values
	a.lastWidth = cfg.Window.Width
	a.lastHeight = cfg.Window.Height

	// Track hidden state if app started minimized to tray (set via Wails StartHidden option)
	if cfg.Startup.MinimizeToTray {
		a.isWindowHidden = true
	}
}

// shutdown is called when the app is closing
func (a *App) shutdown(ctx context.Context) {
	// Save window size before closing using tracked values
	if a.config.Load() != nil && a.lastWidth >= 800 && a.lastHeight >= 600 {
		_ = a.updateConfig(func(cfg *config.Config) {
			cfg.Window.Width = a.lastWidth
			cfg.Window.Height = a.lastHeight
		})
	}

	// Cleanup resources
	if a.hotkeyManager != nil {
		a.hotkeyManager.Stop()
		a.hotkeyManager.UnregisterAll()
	}
	if a.overlayManager != nil {
		a.overlayManager.Stop()
	}
	if a.trayIcon != nil {
		a.trayIcon.Stop()
	}
}

// onHotkey handles global hotkey events
func (a *App) onHotkey(id int) {
	switch id {
	case hotkeys.HotkeyFullscreen:
		// Quick-save mode: capture and save silently, no editor window
		if a.config.Load().Startup.CaptureMode == "quicksave" {
			go a.quickSaveFullscreen()
			return
		}
		runtime.EventsEmit(a.ctx, "hotkey:fullscreen")
	case hotkeys.HotkeyRegion:
		runtime.EventsEmit(a.ctx, "hotkey:region")
	case hotkeys.HotkeyWindow:
		// Quick-save mode: capture the foreground window silently
		if a.config.Load().Startup.CaptureMode == "quicksave" {
			go a.quickSaveForegroundWindow()
			return
		}
		runtime.EventsEmit(a.ctx, "hotkey:window")
	}
}

// quickSaveFullscreen captures the display under the cursor and saves it
// without opening the editor window (quick-save mode).
func (a *App) quickSaveFullscreen() {
	result, err := screenshot.CaptureFullscreen()
	if err != nil {
		a.notifyQuickSaveFailure(err)
		return
	}
	data, err := base64.StdEncoding.DecodeString(result.Data)
	if err != nil {
		a.notifyQuickSaveFailure(err)
		return
	}
	a.saveAndNotify(data, ".png")
}

// quickSaveForegroundWindow captures the current foreground window and
// saves it without opening the editor window (quick-save mode).
func (a *App) quickSaveForegroundWindow() {
	result, err := screenshot.CaptureWindowByCoords(screenshot.GetForegroundWindow())
	if err != nil {
		a.notifyQuickSaveFailure(err)
		return
	}
	data, err := base64.StdEncoding.DecodeString(result.Data)
	if err != nil {
		a.notifyQuickSaveFailure(err)
		return
	}
	a.saveAndNotify(data, ".png")
}

// saveAndNotify writes image bytes to the quick-save folder and shows a
// localized tray balloon with the saved path (or the failure reason).
func (a *App) saveAndNotify(data []byte, ext string) {
	filePath, err := a.quickSaveFile(data, ext)
	if a.trayIcon == nil {
		return
	}
	if err != nil {
		a.trayIcon.ShowBalloon("OneSnap", a.quickSaveFailText(err))
		return
	}
	a.trayIcon.ShowBalloon("OneSnap", a.quickSaveSavedText(filePath))
}

func (a *App) notifyQuickSaveFailure(err error) {
	if a.trayIcon != nil {
		a.trayIcon.ShowBalloon("OneSnap", a.quickSaveFailText(err))
	}
}

// quickSaveSavedText / quickSaveFailText return localized balloon texts.
func (a *App) quickSaveSavedText(path string) string {
	if a.config.Load().Language == "en" {
		return "Saved: " + path
	}
	return "已保存：" + path
}

func (a *App) quickSaveFailText(err error) string {
	if a.config.Load().Language == "en" {
		return "Quick save failed: " + err.Error()
	}
	return "快速保存失败：" + err.Error()
}

// quickSaveFile writes image bytes to the configured quick-save folder using
// the configured naming pattern. Returns the full file path.
func (a *App) quickSaveFile(data []byte, ext string) (string, error) {
	quickSave := a.config.Load().QuickSave
	saveDir := quickSave.Folder
	if saveDir == "" {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get home directory: %w", err)
		}
		saveDir = filepath.Join(homeDir, "Pictures", "OneSnap")
	}

	// Create save directory if it doesn't exist
	if err := os.MkdirAll(saveDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create save directory: %w", err)
	}

	now := time.Now()
	pattern := quickSave.Pattern
	stem := "onesnap_" + now.Format("2006-01-02_15-04-05")
	if pattern == "date" {
		stem = "onesnap_" + now.Format("2006-01-02")
	}

	for index := 0; ; index++ {
		name := stem
		if pattern == "increment" {
			name = fmt.Sprintf("onesnap_%03d", index+1)
		} else if index > 0 {
			name = fmt.Sprintf("%s_%d", stem, index)
		}
		filePath := filepath.Join(saveDir, name+ext)
		file, err := os.OpenFile(filePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("failed to create screenshot: %w", err)
		}
		_, writeErr := file.Write(data)
		closeErr := file.Close()
		if err := errors.Join(writeErr, closeErr); err != nil {
			os.Remove(filePath)
			return "", fmt.Errorf("failed to save file: %w", err)
		}
		return filePath, nil
	}
}

// onTrayMenu handles tray menu selections
func (a *App) onTrayMenu(menuID int) {
	switch menuID {
	case tray.MenuFullscreen:
		runtime.EventsEmit(a.ctx, "hotkey:fullscreen")
	case tray.MenuRegion:
		runtime.EventsEmit(a.ctx, "hotkey:region")
	case tray.MenuWindow:
		runtime.EventsEmit(a.ctx, "hotkey:window")
	case tray.MenuLibrary:
		// Show main window first so library modal has context
		runtime.WindowShow(a.ctx)
		a.isWindowHidden = false
		// Emit event to open library window
		runtime.EventsEmit(a.ctx, "tray:library")
	case tray.MenuLanguage:
		err := a.changeLanguage(func(current string) string {
			if current == "en" {
				return "zh"
			}
			return "en"
		})
		if err != nil && a.trayIcon != nil {
			message := "保存界面语言失败，请重试"
			if a.config.Load().Language == "en" {
				message = "Failed to save the display language. Please try again."
			}
			a.trayIcon.ShowBalloon("OneSnap", message)
		}
	case tray.MenuQuit:
		// Quit the application - use goroutine to avoid blocking tray menu
		go func() {
			// First try graceful shutdown via runtime.Quit
			// This may not work reliably on Windows from a goroutine
			runtime.Quit(a.ctx)

			// Fallback: force exit after a short delay if Quit didn't work
			time.Sleep(500 * time.Millisecond)
			os.Exit(0)
		}()
	}
}

// UpdateWindowSize tracks the current window size for persistence
func (a *App) UpdateWindowSize(width, height int) {
	// Skip updates during capture to preserve pre-capture size
	if a.isCapturing {
		return
	}
	if width >= 800 && height >= 600 {
		a.lastWidth = width
		a.lastHeight = height
	}
}

// MinimizeToTray hides the window (minimize to tray)
func (a *App) MinimizeToTray() {
	runtime.WindowHide(a.ctx)
	a.isWindowHidden = true
}

// OnBeforeClose is called when the window close button is clicked
// Returns true to prevent the default close behavior (if close-to-tray is enabled)
func (a *App) OnBeforeClose(ctx context.Context) bool {
	// During an update restart we must exit completely; the apply script
	// waits for this process to end before replacing the exe.
	if a.restarting.Load() {
		return false
	}
	if cfg := a.config.Load(); cfg != nil && cfg.Startup.CloseToTray {
		// Hide window instead of closing
		runtime.WindowHide(ctx)
		a.isWindowHidden = true
		return true // Prevent default close
	}
	return false // Allow normal close
}

// VirtualScreenBounds represents the combined bounds of all monitors
type VirtualScreenBounds struct {
	X      int `json:"x"` // Can be negative (monitor left of primary)
	Y      int `json:"y"` // Can be negative (monitor above primary)
	Width  int `json:"width"`
	Height int `json:"height"`
}

// RegionCaptureData holds the fullscreen screenshot and display info for region selection
type RegionCaptureData struct {
	Screenshot   *screenshot.CaptureResult `json:"screenshot"`
	ScreenX      int                       `json:"screenX"`
	ScreenY      int                       `json:"screenY"`
	Width        int                       `json:"width"`
	Height       int                       `json:"height"`
	ScaleRatio   float64                   `json:"scaleRatio"`   // DPI scale ratio (physical/logical)
	PhysicalW    int                       `json:"physicalW"`    // Actual screenshot width
	PhysicalH    int                       `json:"physicalH"`    // Actual screenshot height
	DisplayIndex int                       `json:"displayIndex"` // Index of the captured display
}

// PrepareRegionCapture prepares for region selection using native Win32 overlay
func (a *App) PrepareRegionCapture() (*RegionCaptureData, error) {
	// Set capturing flag to prevent resize events from overwriting saved size
	a.isCapturing = true

	// Save current window position before hiding
	a.preCaptureX, a.preCaptureY = runtime.WindowGetPosition(a.ctx)

	// Save current window size before hiding (protected from resize events)
	width, height := runtime.WindowGetSize(a.ctx)
	if width >= 800 && height >= 600 {
		a.preCaptureWidth = width
		a.preCaptureHeight = height
	} else if a.lastWidth >= 800 && a.lastHeight >= 600 {
		// Fallback to last tracked size
		a.preCaptureWidth = a.lastWidth
		a.preCaptureHeight = a.lastHeight
	} else {
		// Default fallback
		a.preCaptureWidth = 1200
		a.preCaptureHeight = 800
	}

	// Only hide and wait if window is currently visible
	wasVisible := !a.isWindowHidden
	cfg := a.config.Load()
	quickSave := cfg.Startup.CaptureMode == "quicksave"
	if !a.isWindowHidden {
		runtime.WindowHide(a.ctx)
		a.isWindowHidden = true
		// Wait for window to fully hide (250ms for DWM compositor)
		time.Sleep(250 * time.Millisecond)
	}

	// Get the virtual screen bounds first
	screenX, screenY, virtualWidth, virtualHeight := screenshot.GetVirtualScreenBounds()

	// Capture raw RGBA (faster - no PNG encode)
	rgbaImg, err := screenshot.CaptureVirtualScreenRaw()
	if err != nil {
		runtime.WindowShow(a.ctx)
		a.isCapturing = false
		return nil, err
	}

	// Calculate scale ratio between physical screenshot and logical window size
	scaleRatio := float64(rgbaImg.Bounds().Dx()) / float64(virtualWidth)
	if scaleRatio < 1.0 {
		scaleRatio = 1.0
	}

	// Show native overlay and get result channel
	bounds := image.Rect(screenX, screenY, screenX+virtualWidth, screenY+virtualHeight)
	resultCh := a.overlayManager.Show(rgbaImg, bounds, scaleRatio, cfg.Language)

	// Wait for selection result in goroutine
	go func() {
		selResult := <-resultCh
		if selResult.Cancelled {
			// User cancelled - restore window only if it was visible before capture
			if wasVisible {
				runtime.WindowShow(a.ctx)
				a.isWindowHidden = false
			}
			a.isCapturing = false
			return
		}

		// Scale coordinates to physical pixels
		scaledX := int(float64(selResult.X) * scaleRatio)
		scaledY := int(float64(selResult.Y) * scaleRatio)
		scaledW := int(float64(selResult.Width) * scaleRatio)
		scaledH := int(float64(selResult.Height) * scaleRatio)

		// Crop to selected region before encoding (much faster - smaller image)
		croppedImg := rgbaImg.SubImage(image.Rect(scaledX, scaledY, scaledX+scaledW, scaledY+scaledH))

		var buf bytes.Buffer
		if err := png.Encode(&buf, croppedImg); err != nil {
			if wasVisible {
				runtime.WindowShow(a.ctx)
				a.isWindowHidden = false
			}
			a.isCapturing = false
			return
		}

		if quickSave {
			// Quick-save mode: save silently with a tray balloon, no editor window
			a.saveAndNotify(buf.Bytes(), ".png")
			// Restore the window only if it was visible before the capture
			if wasVisible {
				runtime.WindowShow(a.ctx)
				a.isWindowHidden = false
			}
			a.isCapturing = false
			return
		}

		// Emit cropped image directly - no need for frontend to crop again
		runtime.EventsEmit(a.ctx, "region:selected", map[string]interface{}{
			"width":      scaledW,
			"height":     scaledH,
			"screenshot": base64.StdEncoding.EncodeToString(buf.Bytes()),
		})
	}()

	// Return minimal data (actual selection comes via event)
	return &RegionCaptureData{
		Screenshot:   nil, // Not needed - selection via event
		ScreenX:      screenX,
		ScreenY:      screenY,
		Width:        virtualWidth,
		Height:       virtualHeight,
		ScaleRatio:   scaleRatio,
		PhysicalW:    rgbaImg.Bounds().Dx(),
		PhysicalH:    rgbaImg.Bounds().Dy(),
		DisplayIndex: 0,
	}, nil
}

// imageToRGBA converts an image.Image to *image.RGBA
func imageToRGBA(img image.Image) *image.RGBA {
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}
	bounds := img.Bounds()
	rgba := image.NewRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			rgba.Set(x, y, img.At(x, y))
		}
	}
	return rgba
}

// FinishRegionCapture restores the window to normal state after region selection
func (a *App) FinishRegionCapture() {
	// Simply show window and clear capturing flag
	// Native overlay doesn't modify main window, so just show it
	runtime.WindowShow(a.ctx)
	a.isWindowHidden = false
	a.isCapturing = false
}

// ShowWindow shows the main window
func (a *App) ShowWindow() {
	runtime.WindowShow(a.ctx)
	a.isWindowHidden = false
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	runtime.WindowSetAlwaysOnTop(a.ctx, false)
}

// CaptureFullscreen captures the display where the cursor is currently located
func (a *App) CaptureFullscreen() (*screenshot.CaptureResult, error) {
	return screenshot.CaptureFullscreen()
}

// CaptureRegion captures a specific region of the screen
func (a *App) CaptureRegion(x, y, width, height int) (*screenshot.CaptureResult, error) {
	return screenshot.CaptureRegion(x, y, width, height)
}

// CaptureDisplay captures a specific display by index
func (a *App) CaptureDisplay(displayIndex int) (*screenshot.CaptureResult, error) {
	return screenshot.CaptureDisplay(displayIndex)
}

// CaptureWindow captures a specific window by handle
func (a *App) CaptureWindow(hwnd int) (*screenshot.CaptureResult, error) {
	result, err := screenshot.CaptureWindowByCoords(uintptr(hwnd))

	// Bring OneSnap back to front after capture
	runtime.WindowShow(a.ctx)
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	time.Sleep(50 * time.Millisecond)
	runtime.WindowSetAlwaysOnTop(a.ctx, false)

	return result, err
}

// GetDisplayCount returns the number of active displays
func (a *App) GetDisplayCount() int {
	return screenshot.GetDisplayCount()
}

// GetActiveDisplayIndex returns the index of the display where the cursor is located
func (a *App) GetActiveDisplayIndex() int {
	return screenshot.GetMonitorAtCursor()
}

// GetVirtualScreenBounds returns the combined bounds of all monitors (virtual desktop)
func (a *App) GetVirtualScreenBounds() VirtualScreenBounds {
	x, y, w, h := screenshot.GetVirtualScreenBounds()
	return VirtualScreenBounds{X: x, Y: y, Width: w, Height: h}
}

// DisplayBounds represents the bounds of a display
type DisplayBounds struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// GetDisplayBounds returns the bounds of a display
func (a *App) GetDisplayBounds(displayIndex int) DisplayBounds {
	bounds := screenshot.GetDisplayBounds(displayIndex)
	return DisplayBounds{
		X:      bounds.Min.X,
		Y:      bounds.Min.Y,
		Width:  bounds.Dx(),
		Height: bounds.Dy(),
	}
}

// GetWindowList returns a list of all visible windows
func (a *App) GetWindowList() ([]winEnum.WindowInfo, error) {
	return winEnum.EnumWindows()
}

// GetWindowListWithThumbnails returns a list of all visible windows with thumbnails
func (a *App) GetWindowListWithThumbnails() ([]winEnum.WindowInfoWithThumbnail, error) {
	// Use 160x120 for thumbnails (4:3 aspect, good balance of quality and speed)
	return winEnum.EnumWindowsWithThumbnails(160, 120)
}

// GetWindowInfo returns information about a specific window
func (a *App) GetWindowInfo(hwnd int) (*winEnum.WindowInfo, error) {
	return winEnum.GetWindowInfo(uintptr(hwnd))
}

// SaveImageResult represents the result of saving an image
type SaveImageResult struct {
	Success  bool   `json:"success"`
	FilePath string `json:"filePath"`
	Error    string `json:"error,omitempty"`
	Canceled bool   `json:"canceled,omitempty"`
}

// The first extension is also the default for filenames without a suffix.
func exportFileType(format string) (name string, extensions []string) {
	switch strings.ToLower(format) {
	case "jpeg", "jpg":
		return "JPEG", []string{".jpg", ".jpeg"}
	default:
		return "PNG", []string{".png"}
	}
}

// SaveImage saves a base64 encoded image to a file using a save dialog
func (a *App) SaveImage(imageData string, format string) SaveImageResult {
	name, extensions := exportFileType(format)
	filePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Save Screenshot",
		DefaultFilename: "screenshot" + extensions[0],
		Filters: []runtime.FileFilter{{
			DisplayName: name + " Image",
			Pattern:     "*" + strings.Join(extensions, ";*"),
		}},
	})

	if err != nil {
		return SaveImageResult{Success: false, Error: err.Error()}
	}

	if filePath == "" {
		return SaveImageResult{Canceled: true}
	}

	// The editor already encoded the canvas. Never rename a confirmed path
	// or overwrite a file with bytes in a different format.
	ext := filepath.Ext(filePath)
	if ext == "" {
		filePath += extensions[0]
	} else if !slices.Contains(extensions, strings.ToLower(ext)) {
		if cfg := a.config.Load(); cfg != nil && cfg.Language == "en" {
			return SaveImageResult{Error: "Not saved. For " + name + ", use " + strings.Join(extensions, " or ") + ". To switch formats, use the toolbar."}
		}
		return SaveImageResult{Error: "未保存。" + name + " 请使用 " + strings.Join(extensions, " 或 ") + " 后缀，也可在工具栏切换格式。"}
	}

	// Decode base64 data
	data, err := base64.StdEncoding.DecodeString(imageData)
	if err != nil {
		return SaveImageResult{Success: false, Error: "Failed to decode image data: " + err.Error()}
	}

	err = saveImageFile(filePath, data, ext != "")
	if err != nil {
		return SaveImageResult{Success: false, Error: "Failed to save file: " + err.Error()}
	}

	return SaveImageResult{Success: true, FilePath: filePath}
}

// QuickSave saves a base64 encoded image to the configured directory
func (a *App) QuickSave(imageData string, format string) SaveImageResult {
	_, extensions := exportFileType(format)

	// Decode base64 data
	data, err := base64.StdEncoding.DecodeString(imageData)
	if err != nil {
		return SaveImageResult{Success: false, Error: "Failed to decode image data: " + err.Error()}
	}

	filePath, err := a.quickSaveFile(data, extensions[0])
	if err != nil {
		return SaveImageResult{Success: false, Error: err.Error()}
	}

	return SaveImageResult{Success: true, FilePath: filePath}
}

// HotkeyConfig represents a hotkey configuration
type HotkeyConfig struct {
	Fullscreen string `json:"fullscreen"`
	Region     string `json:"region"`
	Window     string `json:"window"`
}

// GetHotkeyConfig returns the current hotkey configuration
func (a *App) GetHotkeyConfig() HotkeyConfig {
	return HotkeyConfig(a.config.Load().Hotkeys)
}

// ValidateHotkeyBinding returns "" when the hotkey string is safe to register
// globally, or a machine-readable code ("invalid" / "reserved") when it
// cannot be parsed or would hijack a Windows/system shortcut such as
// Ctrl+V (paste). The frontend maps the codes to localized messages.
func (a *App) ValidateHotkeyBinding(binding string) string {
	return hotkeys.ValidateHotkeyBinding(binding)
}

// GetConfig returns the current application configuration
func (a *App) GetConfig() *config.Config {
	cfg := a.config.Load()
	if cfg == nil {
		return nil
	}
	snapshot := *cfg
	snapshot.BackgroundImages = slices.Clone(cfg.BackgroundImages)
	return &snapshot
}

// updateConfig serializes independent writers so each starts from the last successful save.
func (a *App) updateConfig(edit func(*config.Config)) error {
	a.configWriteMu.Lock()
	defer a.configWriteMu.Unlock()
	pending := *a.config.Load()
	edit(&pending)
	return a.saveConfigLocked(&pending)
}

// saveConfigLocked publishes the snapshot only after the write succeeds.
func (a *App) saveConfigLocked(pending *config.Config) error {
	if err := pending.Save(); err != nil {
		return err
	}
	a.config.Store(pending)
	return nil
}

// SaveConfig saves the application configuration
// The settings modal only manages hotkeys/startup/quicksave/export/update-check
// groups; everything else (editor prefs, window size, background images,
// skipped update version) is preserved to avoid wiping unrelated settings.
func (a *App) SaveConfig(cfg *config.Config) error {
	if cfg == nil {
		return nil
	}

	// Refuse system-reserved hotkeys (e.g. Ctrl+V paste) so the app never
	// hijacks shortcuts other programs rely on.
	for _, binding := range []string{cfg.Hotkeys.Fullscreen, cfg.Hotkeys.Region, cfg.Hotkeys.Window} {
		if code := hotkeys.ValidateHotkeyBinding(binding); code != "" {
			if code == "reserved" {
				return errors.New("reserved hotkey: that combination is used by Windows or other apps (e.g. Ctrl+V to paste)")
			}
			return errors.New("invalid hotkey: could not parse \"" + binding + "\"")
		}
	}

	a.configWriteMu.Lock()
	defer a.configWriteMu.Unlock()
	previous := a.config.Load()
	pending := *previous
	pending.Hotkeys = cfg.Hotkeys
	pending.Startup = cfg.Startup
	pending.QuickSave = cfg.QuickSave
	pending.Export = cfg.Export
	pending.Update.CheckOnStartup = cfg.Update.CheckOnStartup
	if err := pending.Save(); err != nil {
		return err
	}

	if pending.Startup.LaunchOnStartup != previous.Startup.LaunchOnStartup {
		if err := config.SetStartupEnabled(pending.Startup.LaunchOnStartup); err != nil {
			if restoreErr := previous.Save(); restoreErr != nil {
				return errors.Join(err, fmt.Errorf("restore previous settings: %w", restoreErr))
			}
			return err
		}
	}

	a.config.Store(&pending)
	if pending.Hotkeys != previous.Hotkeys {
		a.hotkeyManager.UnregisterAll()
		a.registerHotkeysFromConfig()
	}

	return nil
}

// SaveLanguage persists the UI language selected in Settings.
func (a *App) SaveLanguage(language string) error {
	if language != "zh" && language != "en" {
		return fmt.Errorf("unsupported language: %s", language)
	}
	return a.changeLanguage(func(string) string { return language })
}

// Keep tray toggles and explicit selections in the same order on disk and in the UI.
func (a *App) changeLanguage(selectLanguage func(string) string) error {
	a.configWriteMu.Lock()
	defer a.configWriteMu.Unlock()
	pending := *a.config.Load()
	pending.Language = selectLanguage(pending.Language)
	if err := a.saveConfigLocked(&pending); err != nil {
		return err
	}
	if a.trayIcon != nil {
		a.trayIcon.SetLanguage(pending.Language)
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "lang:changed", pending.Language)
	}
	return nil
}

// SelectFolder opens a folder selection dialog
func (a *App) SelectFolder() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select Save Folder",
	})
}

// registerHotkeysFromConfig registers hotkeys based on current config
func (a *App) registerHotkeysFromConfig() {
	bindings := a.config.Load().Hotkeys
	// Parse and register fullscreen hotkey. System-reserved combinations
	// (e.g. Ctrl+V paste) are skipped so a previously saved config cannot
	// hijack shortcuts other apps need.
	if mods, key, ok := hotkeys.ParseHotkeyString(bindings.Fullscreen); ok && !hotkeys.IsSystemReserved(mods, key) {
		a.hotkeyManager.Register(hotkeys.HotkeyFullscreen, mods, key)
	}

	// Parse and register region hotkey
	if mods, key, ok := hotkeys.ParseHotkeyString(bindings.Region); ok && !hotkeys.IsSystemReserved(mods, key) {
		a.hotkeyManager.Register(hotkeys.HotkeyRegion, mods, key)
	}

	// Parse and register window hotkey
	if mods, key, ok := hotkeys.ParseHotkeyString(bindings.Window); ok && !hotkeys.IsSystemReserved(mods, key) {
		a.hotkeyManager.Register(hotkeys.HotkeyWindow, mods, key)
	}
}

// GetBackgroundImages returns the list of saved background images (base64 data URLs)
func (a *App) GetBackgroundImages() []string {
	cfg := a.config.Load()
	if cfg == nil || cfg.BackgroundImages == nil {
		return []string{}
	}
	return slices.Clone(cfg.BackgroundImages)
}

// SaveBackgroundImages saves the list of background images to persistent config
func (a *App) SaveBackgroundImages(images []string) error {
	if a.config.Load() == nil {
		return nil
	}
	return a.updateConfig(func(cfg *config.Config) { cfg.BackgroundImages = slices.Clone(images) })
}

// OpenImage opens a file dialog to select an image and returns it as a CaptureResult
func (a *App) OpenImage() (*screenshot.CaptureResult, error) {
	// Show open file dialog
	filePath, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Open Image",
		Filters: []runtime.FileFilter{
			{DisplayName: "Image Files", Pattern: "*.png;*.jpg;*.jpeg;*.gif;*.bmp;*.webp"},
			{DisplayName: "PNG Images", Pattern: "*.png"},
			{DisplayName: "JPEG Images", Pattern: "*.jpg;*.jpeg"},
			{DisplayName: "GIF Images", Pattern: "*.gif"},
			{DisplayName: "BMP Images", Pattern: "*.bmp"},
			{DisplayName: "WebP Images", Pattern: "*.webp"},
		},
	})

	if err != nil {
		return nil, err
	}

	if filePath == "" {
		return nil, nil // User cancelled
	}

	// Read file
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	// Decode image to get dimensions
	var img image.Image
	ext := strings.ToLower(filepath.Ext(filePath))

	switch ext {
	case ".png":
		img, err = png.Decode(bytes.NewReader(data))
	case ".jpg", ".jpeg":
		img, err = jpeg.Decode(bytes.NewReader(data))
	case ".gif":
		img, err = gif.Decode(bytes.NewReader(data))
	case ".bmp":
		img, err = bmp.Decode(bytes.NewReader(data))
	case ".webp":
		img, err = webp.Decode(bytes.NewReader(data))
	default:
		// Try to decode as any supported format
		img, _, err = image.Decode(bytes.NewReader(data))
	}

	if err != nil {
		return nil, err
	}

	bounds := img.Bounds()

	// Re-encode as PNG for consistent handling in frontend
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}

	// Return as base64 encoded PNG
	return &screenshot.CaptureResult{
		Width:  bounds.Dx(),
		Height: bounds.Dy(),
		Data:   base64.StdEncoding.EncodeToString(buf.Bytes()),
	}, nil
}

// GetClipboardImage reads an image from the Windows clipboard
func (a *App) GetClipboardImage() (*screenshot.CaptureResult, error) {
	return screenshot.GetClipboardImage()
}

// CopyImageToClipboard writes a base64-encoded PNG image to the Windows
// clipboard. Unlike the WebView2 navigator.clipboard API, this works even
// when the window does not have focus (e.g. right after a global hotkey
// capture), which is what makes Ctrl+V paste into other apps work.
func (a *App) CopyImageToClipboard(imageBase64 string) error {
	data, err := base64.StdEncoding.DecodeString(imageBase64)
	if err != nil {
		return fmt.Errorf("CopyImageToClipboard: invalid base64: %w", err)
	}
	generation := a.clipboardGeneration.Add(1)
	return screenshot.WritePngToClipboardForGeneration(data, generation, a.clipboardGeneration.Load)
}

// InvalidateClipboardWrite cancels any clipboard write that is still waiting
// for the OS clipboard after the editor image changes.
func (a *App) InvalidateClipboardWrite() {
	a.clipboardGeneration.Add(1)
}

// CheckForUpdate checks GitHub for a newer version
func (a *App) CheckForUpdate(currentVersion string) (*updater.UpdateInfo, error) {
	return updater.CheckForUpdate(currentVersion)
}

// DownloadUpdate downloads and validates the latest release package in the
// background. Progress is emitted via "update:progress"; success emits a
// one-time token via "update:staged". Failure emits "update:failed" or
// "update:cancelled" and always releases the in-progress guard.
func (a *App) DownloadUpdate(info *updater.UpdateInfo) error {
	if info == nil || info.DownloadURL == "" {
		return errors.New("no valid download URL")
	}
	if info.DownloadDigest == "" {
		return errors.New("update package has no SHA-256 digest")
	}

	a.updatingMu.Lock()
	if a.updateInProgress {
		a.updatingMu.Unlock()
		return errors.New("an update is already in progress")
	}
	a.updateInProgress = true
	a.preparedUpdateMu.Lock()
	a.preparedUpdate = nil
	a.preparedUpdateMu.Unlock()
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	a.updateCancel = cancel
	a.updatingMu.Unlock()

	go func() {
		currentExe, err := os.Executable()
		var prep *updater.PreparedUpdate
		if err != nil {
			err = fmt.Errorf("unable to locate the running executable: %w", err)
		} else {
			prep, err = updater.PrepareUpdate(ctx, os.Getpid(), currentExe, info, func(downloaded, total int64) {
				runtime.EventsEmit(a.ctx, "update:progress", map[string]int64{"downloaded": downloaded, "total": total})
			})
			if err == nil && ctx.Err() != nil {
				os.Remove(prep.StagedExe)
				err = ctx.Err()
			}
			if err == nil {
				a.preparedUpdateMu.Lock()
				a.preparedUpdate = prep
				a.preparedUpdateMu.Unlock()
			}
		}

		a.updatingMu.Lock()
		a.updateCancel = nil
		a.updateInProgress = false
		a.updatingMu.Unlock()
		cancel()
		if err != nil {
			if errors.Is(err, context.Canceled) {
				runtime.EventsEmit(a.ctx, "update:cancelled", nil)
			} else {
				runtime.EventsEmit(a.ctx, "update:failed", err.Error())
			}
			return
		}
		runtime.EventsEmit(a.ctx, "update:staged", prep.Token)
	}()

	return nil
}

// CancelUpdate cancels an in-flight download. The backend emits
// "update:cancelled" after the partial file and in-progress state are cleaned.
func (a *App) CancelUpdate() {
	a.updatingMu.Lock()
	cancel := a.updateCancel
	a.updatingMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// RestartForUpdate accepts only the one-time token returned by the backend
// after a validated package was staged. It starts a fixed encoded PowerShell
// command, waits for its ready handshake, and only then quits the app.
func (a *App) RestartForUpdate(token string) error {
	if token == "" {
		return errors.New("missing update token")
	}
	if !a.restarting.CompareAndSwap(false, true) {
		return errors.New("an update restart is already in progress")
	}

	a.preparedUpdateMu.Lock()
	prep := a.preparedUpdate
	if prep == nil || prep.Token != token {
		a.preparedUpdateMu.Unlock()
		a.restarting.Store(false)
		return errors.New("invalid or expired update token")
	}
	a.preparedUpdate = nil
	a.preparedUpdateMu.Unlock()

	command, err := updater.BuildApplyCommand(prep, os.Getpid())
	if err != nil {
		a.restarting.Store(false)
		return err
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-EncodedCommand", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		a.restarting.Store(false)
		return fmt.Errorf("failed to start update command: %w", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	readyPath := filepath.Join(prep.UpdateRoot, "apply-ready-"+prep.Token+".txt")
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(readyPath); err == nil {
			go func() {
				time.Sleep(500 * time.Millisecond)
				runtime.Quit(a.ctx)
			}()
			return nil
		}
		select {
		case err := <-done:
			a.restarting.Store(false)
			return fmt.Errorf("update command exited before ready: %w", err)
		case <-time.After(100 * time.Millisecond):
		}
	}
	_ = cmd.Process.Kill()
	a.restarting.Store(false)
	return errors.New("update command did not become ready")
}

// OpenURL opens a URL in the default browser
func (a *App) OpenURL(url string) {
	runtime.BrowserOpenURL(a.ctx, url)
}

// SetSkippedVersion sets a version to skip for update notifications
func (a *App) SetSkippedVersion(version string) error {
	return a.updateConfig(func(cfg *config.Config) { cfg.Update.SkippedVersion = version })
}

// GetSkippedVersion returns the version that user chose to skip
func (a *App) GetSkippedVersion() string {
	return a.config.Load().Update.SkippedVersion
}

// GetEditorConfig returns the current editor panel settings
func (a *App) GetEditorConfig() *config.EditorConfig {
	editor := a.config.Load().Editor
	return &editor
}

// SaveEditorConfig saves editor panel settings to persistent config
func (a *App) SaveEditorConfig(editor *config.EditorConfig) error {
	if editor == nil {
		return nil
	}
	return a.updateConfig(func(cfg *config.Config) { cfg.Editor = *editor })
}

// ==================== Screenshot Library ====================

// GetLibraryImages returns all screenshots from QuickSave folder. requestID is
// a monotonic frontend sequence number; stale calls are rejected before they
// can cancel or replace a newer scan.
func (a *App) GetLibraryImages(requestID int) ([]library.LibraryImage, error) {
	a.libraryScanMu.Lock()
	if requestID < a.libraryScanLatestID || requestID <= a.libraryScanCancelledThrough {
		a.libraryScanMu.Unlock()
		return nil, errStaleLibraryScan
	}
	a.libraryScanLatestID = requestID
	if a.libraryScanActiveID == requestID {
		a.libraryScanMu.Unlock()
		return nil, errors.New("library scan is already in progress")
	}
	if a.libraryScanCancel != nil {
		a.libraryScanCancel()
	}
	a.libraryScanActiveID = requestID
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	scanCtx, cancel := context.WithCancel(ctx)
	a.libraryScanCancel = cancel
	a.libraryScanMu.Unlock()
	defer func() {
		a.libraryScanMu.Lock()
		if a.libraryScanActiveID == requestID {
			a.libraryScanCancel = nil
			a.libraryScanActiveID = 0
		}
		a.libraryScanMu.Unlock()
		cancel()
	}()

	folder := a.config.Load().QuickSave.Folder
	if folder == "" {
		// Fallback to default location
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to get home directory: %w", err)
		}
		folder = filepath.Join(homeDir, "Pictures", "OneSnap")
	}

	opts := library.DefaultScanOptions()
	return library.ScanFolderContext(scanCtx, folder, opts)
}

// CancelLibraryScan stops thumbnail work for a closed or superseded library
// window. Stale cancellations cannot cancel a newer request.
func (a *App) CancelLibraryScan(requestID int) {
	a.libraryScanMu.Lock()
	defer a.libraryScanMu.Unlock()
	if requestID < a.libraryScanLatestID {
		return
	}
	if requestID > a.libraryScanLatestID {
		a.libraryScanLatestID = requestID
	}
	if requestID > a.libraryScanCancelledThrough {
		a.libraryScanCancelledThrough = requestID
	}
	if a.libraryScanActiveID != 0 && a.libraryScanActiveID <= requestID {
		if a.libraryScanCancel != nil {
			a.libraryScanCancel()
		}
		a.libraryScanCancel = nil
		a.libraryScanActiveID = 0
	}
}

// OpenInEditor loads an image file into the editor
// Security: validates path is within QuickSave folder
func (a *App) OpenInEditor(imagePath string) (*screenshot.CaptureResult, error) {
	// Validate path is within QuickSave folder (prevent directory traversal)
	folder := a.config.Load().QuickSave.Folder
	if folder == "" {
		homeDir, _ := os.UserHomeDir()
		folder = filepath.Join(homeDir, "Pictures", "OneSnap")
	}

	absPath, err := filepath.Abs(imagePath)
	if err != nil {
		return nil, fmt.Errorf("invalid path: %w", err)
	}

	absFolder, err := filepath.Abs(folder)
	if err != nil {
		return nil, fmt.Errorf("invalid folder path: %w", err)
	}

	// Security check: ensure file is within QuickSave folder
	if !strings.HasPrefix(absPath, absFolder+string(filepath.Separator)) {
		return nil, fmt.Errorf("access denied: file outside QuickSave folder")
	}

	// Read file
	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	// Decode image
	var img image.Image
	ext := strings.ToLower(filepath.Ext(absPath))

	switch ext {
	case ".png":
		img, err = png.Decode(bytes.NewReader(data))
	case ".jpg", ".jpeg":
		img, err = jpeg.Decode(bytes.NewReader(data))
	default:
		img, _, err = image.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}

	bounds := img.Bounds()

	// Re-encode as PNG for consistent handling in frontend
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("failed to encode image: %w", err)
	}

	return &screenshot.CaptureResult{
		Width:  bounds.Dx(),
		Height: bounds.Dy(),
		Data:   base64.StdEncoding.EncodeToString(buf.Bytes()),
	}, nil
}

// DeleteScreenshot removes a screenshot file from disk
// Security: validates path is within QuickSave folder
func (a *App) DeleteScreenshot(imagePath string) error {
	// Validate path is within QuickSave folder (prevent directory traversal)
	folder := a.config.Load().QuickSave.Folder
	if folder == "" {
		homeDir, _ := os.UserHomeDir()
		folder = filepath.Join(homeDir, "Pictures", "OneSnap")
	}

	absPath, err := filepath.Abs(imagePath)
	if err != nil {
		return fmt.Errorf("invalid path: %w", err)
	}

	absFolder, err := filepath.Abs(folder)
	if err != nil {
		return fmt.Errorf("invalid folder path: %w", err)
	}

	// Security check: ensure file is within QuickSave folder
	if !strings.HasPrefix(absPath, absFolder+string(filepath.Separator)) {
		return fmt.Errorf("access denied: file outside QuickSave folder")
	}

	return os.Remove(absPath)
}
