import { useState, useRef, useCallback, useEffect, useMemo } from 'react';
import { useUndoRedo } from './hooks/use-undo-redo';
import Konva from 'konva';
import { TitleBar } from './components/title-bar';
import { CaptureToolbar } from './components/capture-toolbar';
import { WindowPicker } from './components/window-picker';
import { LibraryWindow } from './components/library-window';
import { EditorCanvas } from './components/editor-canvas';
import { SettingsPanel } from './components/settings-panel';
import { SettingsModal } from './components/settings-modal';
import { UpdateModal } from './components/update-modal';
import { StatusBar } from './components/status-bar';
import { AnnotationToolbar } from './components/annotation-toolbar';
import { ExportToolbar } from './components/export-toolbar';
import { CropToolbar } from './components/crop-toolbar';
import { CaptureResult, CaptureMode, WindowInfo, Annotation, EditorTool, OutputRatio, CropArea, CropAspectRatio, CropState, BorderType, LibraryImage, ExportFormat, HotkeyConfig } from './types';
import {
  CaptureFullscreen,
  CaptureWindow,
  SaveImage,
  QuickSave,
  MinimizeToTray,
  PrepareRegionCapture,
  FinishRegionCapture,
  UpdateWindowSize,
  GetConfig,
  GetEditorConfig,
  SaveEditorConfig,
  OpenImage,
  GetClipboardImage,
  CopyImageToClipboard,
  InvalidateClipboardWrite,
  CheckForUpdate,
  GetSkippedVersion,
  OpenInEditor,
} from '../wailsjs/go/main/App';
import { updater } from '../wailsjs/go/models';
import { EventsOn, EventsOff, WindowGetSize } from '../wailsjs/runtime/runtime';
import { extractDominantEdgeColor } from './utils/extract-edge-color';
import { LangContext, Lang, translate, isLang, MsgKey } from './i18n';

// Default editor settings (used before Go config loads)
const DEFAULT_EDITOR_SETTINGS = {
  padding: 40,
  cornerRadius: 12,
  shadowSize: 20,
  backgroundColor: 'linear-gradient(135deg, #667eea 0%, #764ba2 100%)',
  outputRatio: 'auto' as OutputRatio,
  showBackground: true,
  inset: 0,
  autoBackground: true,
  borderEnabled: false,
  borderWeight: 2,
  borderColor: '#000000',
  borderOpacity: 100,
  borderType: 'center' as BorderType,
};

const EMPTY_CROP_STATE: CropState = {
  originalImage: null,
  originalAnnotations: [],
  lastCropArea: null,
};

// Helper to parse ratio string into numeric ratio
function parseRatio(ratio: OutputRatio): number | null {
  if (ratio === 'auto') return null;
  const [w, h] = ratio.split(':').map(Number);
  return w / h;
}

// Calculate output dimensions based on ratio, screenshot, and padding
function calculateOutputDimensions(
  screenshotWidth: number,
  screenshotHeight: number,
  padding: number,
  outputRatio: OutputRatio
): { totalWidth: number; totalHeight: number } {
  const targetRatio = parseRatio(outputRatio);

  if (targetRatio === null) {
    // Auto mode: include padding if set, otherwise raw screenshot size
    if (padding > 0) {
      return {
        totalWidth: screenshotWidth + padding * 2,
        totalHeight: screenshotHeight + padding * 2
      };
    }
    return { totalWidth: screenshotWidth, totalHeight: screenshotHeight };
  }

  // Calculate dimensions to fit the screenshot with padding while maintaining target ratio
  const minWidth = screenshotWidth + padding * 2;
  const minHeight = screenshotHeight + padding * 2;
  const minAspect = minWidth / minHeight;

  if (targetRatio > minAspect) {
    // Target is wider - expand width to match ratio
    return {
      totalWidth: Math.round(minHeight * targetRatio),
      totalHeight: minHeight,
    };
  } else {
    // Target is taller - expand height to match ratio
    return {
      totalWidth: minWidth,
      totalHeight: Math.round(minWidth / targetRatio),
    };
  }
}

// Helper to constrain crop area to aspect ratio
function constrainToAspectRatio(area: CropArea, ratio: CropAspectRatio): CropArea {
  if (ratio === 'free') return area;
  // Guard against zero dimensions
  if (area.width <= 0 || area.height <= 0) return area;

  const ratios: Record<CropAspectRatio, number> = {
    'free': 0,
    '16:9': 16 / 9,
    '4:3': 4 / 3,
    '1:1': 1,
    '9:16': 9 / 16,
    '3:4': 3 / 4,
  };

  const targetRatio = ratios[ratio];
  const currentRatio = area.width / area.height;

  if (currentRatio > targetRatio) {
    // Too wide, adjust width
    return { ...area, width: area.height * targetRatio };
  } else {
    // Too tall, adjust height
    return { ...area, height: area.width / targetRatio };
  }
}

function App() {
  const stageRef = useRef<Konva.Stage>(null);
  const [currentScreenshot, setScreenshot] = useState<CaptureResult | null>(null);
  const [isCapturing, setIsCapturing] = useState(false);
  const [showWindowPicker, setShowWindowPicker] = useState(false);
  const [showLibrary, setShowLibrary] = useState(false);
  const [statusMessage, setStatusMessage] = useState<string | undefined>();

  // UI language (persisted in Go config; switchable in Settings > General or from the tray)
  const [savedLang, setSavedLang] = useState<Lang | null>(null);
  const lang = savedLang ?? 'zh';
  const t = useCallback((key: MsgKey, params?: Record<string, string | number>) => translate(lang, key, params), [lang]);

  // Editor settings (loaded from Go config on startup)
  const [padding, setPadding] = useState(DEFAULT_EDITOR_SETTINGS.padding);
  const [cornerRadius, setCornerRadius] = useState(DEFAULT_EDITOR_SETTINGS.cornerRadius);
  const [shadowSize, setShadowSize] = useState(DEFAULT_EDITOR_SETTINGS.shadowSize);
  const [backgroundColor, setBackgroundColor] = useState(DEFAULT_EDITOR_SETTINGS.backgroundColor);
  const [outputRatio, setOutputRatio] = useState<OutputRatio>(DEFAULT_EDITOR_SETTINGS.outputRatio);
  const [showBackground, setShowBackground] = useState(DEFAULT_EDITOR_SETTINGS.showBackground);
  const [inset, setInset] = useState(DEFAULT_EDITOR_SETTINGS.inset);
  const [autoBackground, setAutoBackground] = useState(DEFAULT_EDITOR_SETTINGS.autoBackground);
  const [extractedColor, setExtractedColor] = useState<string | null>(null);
  const [insetBackgroundColor, setInsetBackgroundColor] = useState<string | null>(null);
  const [borderEnabled, setBorderEnabled] = useState(DEFAULT_EDITOR_SETTINGS.borderEnabled);
  const [borderWeight, setBorderWeight] = useState(DEFAULT_EDITOR_SETTINGS.borderWeight);
  const [borderColor, setBorderColor] = useState(DEFAULT_EDITOR_SETTINGS.borderColor);
  const [borderOpacity, setBorderOpacity] = useState(DEFAULT_EDITOR_SETTINGS.borderOpacity);
  const [borderType, setBorderType] = useState<BorderType>(DEFAULT_EDITOR_SETTINGS.borderType);
  const [editorSettingsLoaded, setEditorSettingsLoaded] = useState(false);
  // Stores settings when background is hidden, so they can be restored
  const [savedBackgroundSettings, setSavedBackgroundSettings] = useState<{
    padding: number;
    cornerRadius: number;
    outputRatio: OutputRatio;
  } | null>(null);

  // Annotation state with undo/redo support
  const [activeTool, setActiveTool] = useState<EditorTool>('select');
  const {
    state: annotations,
    set: setAnnotations,
    undo: undoAnnotations,
    redo: redoAnnotations,
    reset: resetAnnotations,
    canUndo,
    canRedo,
  } = useUndoRedo<Annotation[]>([]);
  const [selectedAnnotationId, setSelectedAnnotationId] = useState<string | null>(null);
  const [strokeColor, setStrokeColor] = useState<string | null>('#ef4444'); // null = no stroke
  const [fillColor, setFillColor] = useState<string | null>(null); // null = transparent
  const [strokeWidth, setStrokeWidth] = useState(4);
  const [shapeCornerRadius, setShapeCornerRadius] = useState(0); // For rectangle annotations
  const [fontSize, setFontSize] = useState(48);
  const [fontStyle, setFontStyle] = useState<'normal' | 'bold' | 'italic' | 'bold italic'>('normal');

  // Compute next available number (finds lowest positive integer not in use)
  const nextNumber = useMemo(() => {
    const usedNumbers = new Set(
      annotations
        .filter(a => a.type === 'number' && a.number !== undefined)
        .map(a => a.number as number)
    );
    // Find the lowest positive integer not in use
    let num = 1;
    while (usedNumbers.has(num)) {
      num++;
    }
    return num;
  }, [annotations]);

  // Crop state - snapshot-based workflow
  const [cropMode, setCropMode] = useState(false);
  const [cropArea, setCropArea] = useState<CropArea | null>(null);
  const [cropAspectRatio, setCropAspectRatio] = useState<CropAspectRatio>('free');
  const [isDrawingCrop, setIsDrawingCrop] = useState(false);
  const [cropState, setCropState] = useState<CropState>(EMPTY_CROP_STATE);
  const cropPreview = cropMode ? cropState.originalImage : null;
  const screenshot = cropPreview ?? currentScreenshot;
  const canvasAnnotations = cropPreview ? cropState.originalAnnotations : annotations;

  // Export state
  const [isExporting, setIsExporting] = useState(false);
  const [renderedScreenshot, setRenderedScreenshot] = useState<CaptureResult | null>(null);
  const screenshotReady = !!screenshot && screenshot === renderedScreenshot;
  const imageExportDisabled = cropMode || isExporting || !screenshotReady;
  const [lastSavedPath, setLastSavedPath] = useState<string | null>(null);
  const editorImageGeneration = useRef(0);
  const [hotkeys, setHotkeys] = useState<HotkeyConfig>();
  const [exportFormat = 'png', setExportFormat] = useState<ExportFormat>();
  const [jpegQuality = 95, setJpegQuality] = useState<number>();

  // Auto-copy state: tracks when a fresh capture needs auto-copy after canvas renders
  const [pendingAutoCopy, setPendingAutoCopy] = useState(false);
  const autoCopyController = useRef<AbortController | null>(null);
  const cancelAutoCopy = useCallback(() => {
    autoCopyController.current?.abort();
    setPendingAutoCopy(false);
  }, []);

  // Settings modal state
  const [showSettings, setShowSettings] = useState(false);

  // Update modal state
  const [updateInfo, setUpdateInfo] = useState<updater.UpdateInfo | null>(null);

  const editorShortcutsEnabled = !(showLibrary || showSettings || showWindowPicker || updateInfo);

  // Load editor settings from Go config on startup
  useEffect(() => {
    const loadEditorSettings = async () => {
      try {
        const cfg = await GetEditorConfig();
        if (cfg) {
          if (cfg.padding !== undefined) setPadding(cfg.padding);
          if (cfg.cornerRadius !== undefined) setCornerRadius(cfg.cornerRadius);
          if (cfg.shadowSize !== undefined) setShadowSize(cfg.shadowSize);
          if (cfg.backgroundColor) setBackgroundColor(cfg.backgroundColor);
          if (cfg.outputRatio) setOutputRatio(cfg.outputRatio as OutputRatio);
          if (cfg.showBackground !== undefined) setShowBackground(cfg.showBackground);
          if (cfg.inset !== undefined) setInset(cfg.inset);
          if (cfg.autoBackground !== undefined) setAutoBackground(cfg.autoBackground);
          if (cfg.insetBackgroundColor) setInsetBackgroundColor(cfg.insetBackgroundColor);
          if (cfg.shapeCornerRadius !== undefined) setShapeCornerRadius(cfg.shapeCornerRadius);
          if (cfg.borderEnabled !== undefined) setBorderEnabled(cfg.borderEnabled);
          if (cfg.borderWeight !== undefined) setBorderWeight(cfg.borderWeight);
          if (cfg.borderColor) setBorderColor(cfg.borderColor);
          if (cfg.borderOpacity !== undefined) setBorderOpacity(cfg.borderOpacity);
          if (cfg.borderType) setBorderType(cfg.borderType as BorderType);
        }
      } catch (err) {
        console.error('Failed to load editor settings:', err);
      }
      setEditorSettingsLoaded(true);
    };
    loadEditorSettings();
  }, []);

  // Persist editor settings to Go config when they change (after initial load)
  useEffect(() => {
    if (!editorSettingsLoaded) return;
    SaveEditorConfig({
      padding,
      cornerRadius,
      shadowSize,
      backgroundColor,
      outputRatio,
      showBackground,
      inset,
      autoBackground,
      insetBackgroundColor: insetBackgroundColor || undefined,
      shapeCornerRadius,
      borderEnabled,
      borderWeight,
      borderColor,
      borderOpacity,
      borderType,
    }).catch(err => {
      console.error('Failed to save editor settings:', err);
    });
  }, [padding, cornerRadius, shadowSize, backgroundColor, outputRatio, showBackground, inset, autoBackground, insetBackgroundColor, shapeCornerRadius, borderEnabled, borderWeight, borderColor, borderOpacity, borderType, editorSettingsLoaded]);

  // Load toolbar preferences and the UI language on startup
  useEffect(() => {
    EventsOn('lang:changed', (language: unknown) => {
      if (isLang(language)) setSavedLang(language);
    });
    const loadPreferences = async () => {
      try {
        const cfg = await GetConfig();
        // A choice made while the config was loading takes precedence.
        const defaultFormat = cfg.export?.defaultFormat === 'jpeg' ? 'jpeg' : 'png';
        setHotkeys(current => current ?? cfg.hotkeys);
        setExportFormat(current => current ?? defaultFormat);
        setJpegQuality(current => current ?? (cfg.export?.jpegQuality || 95));
        const language = cfg.language;
        if (isLang(language)) {
          setSavedLang(current => current ?? language);
        }
      } catch (err) {
        console.error('Failed to load preferences:', err);
      }
    };
    loadPreferences();
    return () => EventsOff('lang:changed');
  }, []);

  // Check for updates on startup
  useEffect(() => {
    const checkForUpdates = async () => {
      try {
        const cfg = await GetConfig();
        if (!cfg.update?.checkOnStartup) return;

        const currentVersion = __APP_VERSION__;
        const info = await CheckForUpdate(currentVersion);

        if (info && info.available) {
          // Check if user skipped this version
          const skippedVersion = await GetSkippedVersion();
          if (skippedVersion === info.latestVersion) return;

          setUpdateInfo(info);
        }
      } catch (err) {
        console.error('Failed to check for updates:', err);
      }
    };

    // Delay check to not slow down app startup
    const timer = setTimeout(checkForUpdates, 2000);
    return () => clearTimeout(timer);
  }, []);

  // Auto-extract edge color when screenshot changes
  useEffect(() => {
    if (!screenshot) {
      setExtractedColor(null);
      return;
    }

    // Load image for color extraction
    const img = new Image();
    img.src = `data:image/png;base64,${screenshot.data}`;
    img.onload = () => {
      const color = extractDominantEdgeColor(img);
      setExtractedColor(color);

      // Apply auto-color if enabled
      if (autoBackground) {
        setBackgroundColor(color);
        setInsetBackgroundColor(color);
      }
    };
  }, [screenshot]); // Intentionally exclude autoBackground to prevent re-extraction

  // Handler for autoBackground toggle - apply extracted color when switching to auto
  const handleAutoBackgroundChange = useCallback((auto: boolean) => {
    setAutoBackground(auto);
    if (auto && extractedColor) {
      setBackgroundColor(extractedColor);
      setInsetBackgroundColor(extractedColor);
    }
  }, [extractedColor]);

  // Handle background visibility toggle
  const handleShowBackgroundChange = useCallback((show: boolean) => {
    if (show) {
      // Restore previous settings when showing background
      if (savedBackgroundSettings !== null) {
        setPadding(savedBackgroundSettings.padding);
        setCornerRadius(savedBackgroundSettings.cornerRadius);
        setOutputRatio(savedBackgroundSettings.outputRatio);
        setSavedBackgroundSettings(null);
      }
    } else {
      // Save current settings and reset when hiding background
      setSavedBackgroundSettings({ padding, cornerRadius, outputRatio });
      setPadding(0);
      setCornerRadius(0);
      setOutputRatio('auto');
    }
    setShowBackground(show);
  }, [padding, cornerRadius, outputRatio, savedBackgroundSettings]);

  // Track window size for persistence on close
  // Use Wails WindowGetSize API for accurate DPI-aware dimensions
  useEffect(() => {
    let resizeTimeout: ReturnType<typeof setTimeout>;
    const updateSize = async () => {
      try {
        const size = await WindowGetSize();
        UpdateWindowSize(size.w, size.h);
      } catch {
        // Fallback to window dimensions if Wails API fails
        UpdateWindowSize(window.outerWidth, window.outerHeight);
      }
    };
    const handleResize = () => {
      clearTimeout(resizeTimeout);
      resizeTimeout = setTimeout(updateSize, 200);
    };
    window.addEventListener('resize', handleResize);
    // Initial size report
    updateSize();
    return () => {
      clearTimeout(resizeTimeout);
      window.removeEventListener('resize', handleResize);
    };
  }, []);

  const replaceEditorImage = useCallback(async (image: CaptureResult | null, savedPath: string | null = null) => {
    editorImageGeneration.current++;
    cancelAutoCopy();
    try { await InvalidateClipboardWrite(); } catch { /* backend may be unavailable */ }
    setScreenshot(image);
    resetAnnotations([]);
    setSelectedAnnotationId(null);
    setActiveTool('select');
    setCropState(EMPTY_CROP_STATE);
    setCropArea(null);
    setCropMode(false);
    setIsDrawingCrop(false);
    setLastSavedPath(savedPath);
  }, [cancelAutoCopy, resetAnnotations]);

  const handleCapture = useCallback(async (mode: CaptureMode) => {
    if (mode === 'window') {
      setShowWindowPicker(true);
      return;
    }

    if (mode === 'region') {
      // Native overlay handles region capture - just trigger it
      try {
        await PrepareRegionCapture();
        // Selection result comes via 'region:selected' event
      } catch (error) {
        console.error('Failed to start region capture:', error);
        setStatusMessage(t('status.region.failed'));
        setTimeout(() => setStatusMessage(undefined), 3000);
      }
      return;
    }

    setIsCapturing(true);
    setStatusMessage(t('status.capturing'));

    try {
      let result: CaptureResult;

      if (mode === 'fullscreen') {
        result = await CaptureFullscreen() as CaptureResult;
      } else {
        throw new Error('Invalid capture mode');
      }

      replaceEditorImage(result);
      // Show capture success notification
      setStatusMessage(t('status.fullscreen.captured'));
      setTimeout(() => setStatusMessage(undefined), 2000);

      // Trigger auto-copy of styled canvas (handled by useEffect)
      setPendingAutoCopy(true);
    } catch (error) {
      console.error('Capture failed:', error);
      setStatusMessage(t('status.capture.failed'));
      setTimeout(() => setStatusMessage(undefined), 3000);
    }

    setIsCapturing(false);
  }, [replaceEditorImage, t]);

  const handleWindowSelect = async (window: WindowInfo) => {
    setShowWindowPicker(false);
    setIsCapturing(true);
    setStatusMessage(t('status.capturing'));

    try {
      const result = await CaptureWindow(window.handle) as CaptureResult;
      replaceEditorImage(result);
      // Show capture success notification
      setStatusMessage(t('status.window.captured'));
      setTimeout(() => setStatusMessage(undefined), 2000);

      // Trigger auto-copy of styled canvas (handled by useEffect)
      setPendingAutoCopy(true);
    } catch (error) {
      console.error('Window capture failed:', error);
      setStatusMessage(t('status.capture.failed'));
      setTimeout(() => setStatusMessage(undefined), 3000);
    }

    setIsCapturing(false);
  };

  // Handle native overlay selection result (already cropped by backend)
  const handleNativeRegionSelect = useCallback((width: number, height: number, screenshotData: string) => {
    replaceEditorImage({ width, height, data: screenshotData });
    // Show capture success notification
    setStatusMessage(t('status.region.captured'));
    setTimeout(() => setStatusMessage(undefined), 2000);

    // Restore window to normal state
    FinishRegionCapture();

    // Trigger auto-copy of styled canvas (handled by useEffect)
    setPendingAutoCopy(true);
  }, [replaceEditorImage, t]);

  const handleClear = useCallback(() => {
    replaceEditorImage(null);
    setStatusMessage(undefined);
  }, [replaceEditorImage]);

  const handleImportImage = useCallback(async () => {
    setStatusMessage(t('status.import.open'));

    try {
      const result = await OpenImage();

      if (!result) {
        // User cancelled
        setStatusMessage(undefined);
        return;
      }

      replaceEditorImage(result);
      setStatusMessage(t('status.import.done'));
      setTimeout(() => setStatusMessage(undefined), 2000);
    } catch (error) {
      console.error('Import failed:', error);
      setStatusMessage('Failed to import image');
      setTimeout(() => setStatusMessage(undefined), 3000);
    }
  }, [replaceEditorImage, t]);

  const handleClipboardCapture = useCallback(async () => {
    try {
      const result = await GetClipboardImage();

      if (!result) {
        setStatusMessage(t('status.clipboard.none'));
        setTimeout(() => setStatusMessage(undefined), 3000);
        return;
      }

      replaceEditorImage(result);
      setStatusMessage(t('status.clipboard.pasted'));
      setTimeout(() => setStatusMessage(undefined), 2000);
    } catch (error) {
      console.error('Clipboard paste failed:', error);
      setStatusMessage(t('status.clipboard.none'));
      setTimeout(() => setStatusMessage(undefined), 3000);
    }
  }, [replaceEditorImage, t]);

  // Drag & drop state
  const [isDragging, setIsDragging] = useState(false);

  // Handle drag & drop image import
  const handleDrop = useCallback((e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setIsDragging(false);

    const files = e.dataTransfer.files;
    if (files.length === 0) return;

    const file = files[0];
    // Check if it's an image file
    if (!file.type.startsWith('image/')) {
      setStatusMessage(t('status.drop.invalid'));
      setTimeout(() => setStatusMessage(undefined), 3000);
      return;
    }

    // Read file as base64
    const reader = new FileReader();
    reader.onload = () => {
      const img = new Image();
      img.onload = () => {
        // Extract base64 data without the data:image/xxx;base64, prefix
        const base64Data = (reader.result as string).split(',')[1];
        const result: CaptureResult = {
          width: img.width,
          height: img.height,
          data: base64Data,
        };
        replaceEditorImage(result);
        setStatusMessage(t('status.imported', { name: file.name }));
        setTimeout(() => setStatusMessage(undefined), 2000);
      };
      img.onerror = () => {
        setStatusMessage(t('status.load.failed'));
        setTimeout(() => setStatusMessage(undefined), 3000);
      };
      img.src = reader.result as string;
    };
    reader.onerror = () => {
      setStatusMessage(t('status.read.failed'));
      setTimeout(() => setStatusMessage(undefined), 3000);
    };
    reader.readAsDataURL(file);
  }, [replaceEditorImage, t]);

  const handleDragOver = useCallback((e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
  }, []);

  const handleDragEnter = useCallback((e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setIsDragging(true);
  }, []);

  const handleDragLeave = useCallback((e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    // Only set dragging to false if leaving the main container
    if (e.currentTarget === e.target) {
      setIsDragging(false);
    }
  }, []);

  // Listen for global hotkey events and native overlay events from backend
  useEffect(() => {
    const handleFullscreen = () => {
      handleCapture('fullscreen');
    };
    const handleRegion = async () => {
      // Native overlay handles region capture - just trigger it
      try {
        await PrepareRegionCapture();
        // Selection result comes via 'region:selected' event
      } catch (error) {
        console.error('Failed to start region capture:', error);
        setStatusMessage(t('status.region.failed'));
        setTimeout(() => setStatusMessage(undefined), 3000);
      }
    };
    const handleWindow = () => {
      setShowWindowPicker(true);
    };

    // Handle native overlay selection result (already cropped)
    const handleRegionSelected = (data: {
      width: number;
      height: number;
      screenshot: string;
    }) => {
      handleNativeRegionSelect(data.width, data.height, data.screenshot);
    };

    // Handle tray library event (left-click on tray icon)
    const handleTrayLibrary = () => {
      setShowLibrary(true);
    };

    EventsOn('hotkey:fullscreen', handleFullscreen);
    EventsOn('hotkey:region', handleRegion);
    EventsOn('hotkey:window', handleWindow);
    EventsOn('region:selected', handleRegionSelected);
    EventsOn('tray:library', handleTrayLibrary);

    return () => {
      EventsOff('hotkey:fullscreen');
      EventsOff('hotkey:region');
      EventsOff('hotkey:window');
      EventsOff('region:selected');
      EventsOff('tray:library');
    };
  }, [handleCapture, handleNativeRegionSelect]);

  // Handle minimize to tray
  const handleMinimizeToTray = useCallback(() => {
    MinimizeToTray();
  }, []);

  // Library handlers
  const handleLibraryClose = useCallback(() => {
    setShowLibrary(false);
  }, []);

  const handleLibraryEdit = useCallback(async (image: LibraryImage) => {
    // Close library first
    setShowLibrary(false);

    try {
      const result = await OpenInEditor(image.filepath);
      if (result) {
        replaceEditorImage(result, image.filepath);
        setStatusMessage(t('status.opened.library'));
        setTimeout(() => setStatusMessage(undefined), 2000);
      }
    } catch (error) {
      console.error('Failed to open image:', error);
      setStatusMessage(t('status.open.failed'));
      setTimeout(() => setStatusMessage(undefined), 3000);
    }
  }, [replaceEditorImage, t]);

  const handleLibraryCapture = useCallback(() => {
    setShowLibrary(false);
    // Small delay ensures library closes before capture UI appears
    setTimeout(() => {
      handleCapture('region');
    }, 100);
  }, [handleCapture]);

  // Annotation handlers
  const handleAnnotationAdd = useCallback((annotation: Annotation) => {
    setAnnotations((prev) => [...prev, annotation]);
  }, []);

  const handleAnnotationSelect = useCallback((id: string | null) => {
    setSelectedAnnotationId(id);
  }, []);

  const handleAnnotationUpdate = useCallback((id: string, updates: Partial<Annotation>) => {
    setAnnotations((prev) =>
      prev.map((ann) => (ann.id === id ? { ...ann, ...updates } : ann))
    );
  }, []);

  // Update selected annotation color when stroke color changes
  const handleStrokeColorChange = useCallback((color: string | null) => {
    setStrokeColor(color);
    if (selectedAnnotationId) {
      const selectedAnnotation = annotations.find(a => a.id === selectedAnnotationId);
      // Only apply no-stroke to shapes that support it (rectangle, ellipse)
      if (color === null && selectedAnnotation?.type !== 'rectangle' && selectedAnnotation?.type !== 'ellipse') {
        return; // Don't allow no-stroke for non-shape annotations
      }
      handleAnnotationUpdate(selectedAnnotationId, { stroke: color || undefined });
    }
  }, [selectedAnnotationId, annotations, handleAnnotationUpdate]);

  // Update selected annotation fill color when fill color changes
  const handleFillColorChange = useCallback((color: string | null) => {
    setFillColor(color);
    if (selectedAnnotationId) {
      const selectedAnnotation = annotations.find(a => a.id === selectedAnnotationId);
      // Only apply fill to shapes that support it (rectangle, ellipse)
      if (selectedAnnotation?.type === 'rectangle' || selectedAnnotation?.type === 'ellipse') {
        handleAnnotationUpdate(selectedAnnotationId, { fill: color || undefined });
      }
    }
  }, [selectedAnnotationId, annotations, handleAnnotationUpdate]);

  // Update selected annotation stroke width when it changes
  const handleStrokeWidthChange = useCallback((width: number) => {
    setStrokeWidth(width);
    if (selectedAnnotationId) {
      handleAnnotationUpdate(selectedAnnotationId, { strokeWidth: width });
    }
  }, [selectedAnnotationId, handleAnnotationUpdate]);

  // Update selected rectangle corner radius when it changes
  const handleShapeCornerRadiusChange = useCallback((radius: number) => {
    setShapeCornerRadius(radius);
    if (selectedAnnotationId) {
      const selectedAnnotation = annotations.find(a => a.id === selectedAnnotationId);
      if (selectedAnnotation?.type === 'rectangle') {
        handleAnnotationUpdate(selectedAnnotationId, { cornerRadius: radius });
      }
    }
  }, [selectedAnnotationId, annotations, handleAnnotationUpdate]);

  // Update selected text annotation font size when it changes
  const handleFontSizeChange = useCallback((size: number) => {
    setFontSize(size);
    if (selectedAnnotationId) {
      const selectedAnnotation = annotations.find(a => a.id === selectedAnnotationId);
      if (selectedAnnotation?.type === 'text') {
        handleAnnotationUpdate(selectedAnnotationId, { fontSize: size });
      }
    }
  }, [selectedAnnotationId, annotations, handleAnnotationUpdate]);

  // Update selected text annotation font style when it changes
  const handleFontStyleChange = useCallback((style: 'normal' | 'bold' | 'italic' | 'bold italic') => {
    setFontStyle(style);
    if (selectedAnnotationId) {
      const selectedAnnotation = annotations.find(a => a.id === selectedAnnotationId);
      if (selectedAnnotation?.type === 'text') {
        handleAnnotationUpdate(selectedAnnotationId, { fontStyle: style });
      }
    }
  }, [selectedAnnotationId, annotations, handleAnnotationUpdate]);

  // Update selected arrow annotation curved property
  const handleCurvedChange = useCallback((curved: boolean) => {
    if (selectedAnnotationId) {
      const selectedAnnotation = annotations.find(a => a.id === selectedAnnotationId);
      if (selectedAnnotation?.type === 'arrow') {
        handleAnnotationUpdate(selectedAnnotationId, { curved });
      }
    }
  }, [selectedAnnotationId, annotations, handleAnnotationUpdate]);

  const handleDeleteSelected = useCallback(() => {
    if (selectedAnnotationId) {
      setAnnotations((prev) => prev.filter((ann) => ann.id !== selectedAnnotationId));
      setSelectedAnnotationId(null);
    }
  }, [selectedAnnotationId]);

  // Crop handlers - snapshot-based workflow
  const handleCropToolSelect = useCallback(async () => {
    if (cropMode) return;
    editorImageGeneration.current++;
    cancelAutoCopy();
    try { await InvalidateClipboardWrite(); } catch { /* backend may be unavailable */ }
    setActiveTool('crop');
    setCropMode(true);
    setCropArea(cropState.lastCropArea);
  }, [cancelAutoCopy, cropMode, cropState.lastCropArea]);

  const handleCropChange = useCallback((area: CropArea) => {
    setCropArea(area);
  }, []);

  // Apply crop by capturing the crop region as a new image
  const handleCropApply = useCallback(async () => {
    if (!cropArea || !screenshot || !screenshotReady) return;

    const stage = stageRef.current;
    if (!stage) return;

    // Save original state if not already saved
    const originalImage = cropState.originalImage || screenshot;

    // Save current stage properties
    const oldScaleX = stage.scaleX();
    const oldScaleY = stage.scaleY();
    const oldX = stage.x();
    const oldY = stage.y();
    const oldWidth = stage.width();
    const oldHeight = stage.height();

    // Hide crop overlay group before capturing (named 'crop-overlay' in CropOverlay component)
    const cropOverlay = stage.findOne('.crop-overlay');
    if (cropOverlay) {
      cropOverlay.hide();
    }

    // Reset stage for accurate export at 1:1 scale
    stage.scaleX(1);
    stage.scaleY(1);
    stage.x(0);
    stage.y(0);

    // Ensure stage is large enough to contain crop region
    const neededWidth = cropArea.x + cropArea.width;
    const neededHeight = cropArea.y + cropArea.height;
    stage.width(Math.max(oldWidth, neededWidth));
    stage.height(Math.max(oldHeight, neededHeight));

    // Capture the crop region as base64
    const dataUrl = stage.toDataURL({
      mimeType: 'image/png',
      quality: 1,
      pixelRatio: 1,
      x: cropArea.x,
      y: cropArea.y,
      width: cropArea.width,
      height: cropArea.height,
    });

    // Restore crop overlay visibility
    if (cropOverlay) {
      cropOverlay.show();
    }

    // Restore stage properties
    stage.scaleX(oldScaleX);
    stage.scaleY(oldScaleY);
    stage.x(oldX);
    stage.y(oldY);
    stage.width(oldWidth);
    stage.height(oldHeight);

    // Extract base64 data from data URL
    const base64Data = dataUrl.split(',')[1];

    // Create new cropped screenshot
    const croppedImage: CaptureResult = {
      width: Math.round(cropArea.width),
      height: Math.round(cropArea.height),
      data: base64Data,
    };

    // Adjust annotations: reposition relative to crop origin and filter out-of-bounds
    const adjustedAnnotations = canvasAnnotations
      .map(ann => ({
        ...ann,
        x: ann.x - cropArea.x,
        y: ann.y - cropArea.y,
        // Adjust points for arrows/lines
        points: ann.points ? [...ann.points] : undefined,
      }))
      .filter(ann => {
        // Keep annotation if it's at least partially visible in crop region
        const annRight = ann.x + ann.width;
        const annBottom = ann.y + ann.height;
        return annRight > 0 && ann.x < cropArea.width && annBottom > 0 && ann.y < cropArea.height;
      });

    // Update crop state
    setCropState({
      originalImage,
      originalAnnotations: canvasAnnotations,
      lastCropArea: cropArea,
    });

    // Set cropped image as current screenshot
    editorImageGeneration.current++;
    try { await InvalidateClipboardWrite(); } catch { /* backend may be unavailable */ }
    setScreenshot(croppedImage);
    // Reset annotations with new positions (clears undo history since canvas context changed)
    resetAnnotations(adjustedAnnotations);

    // Exit crop mode
    setCropMode(false);
    setCropArea(null);
    setActiveTool('select');
  }, [cropArea, screenshot, screenshotReady, canvasAnnotations, cropState.originalImage, resetAnnotations]);

  const handleCropCancel = useCallback(async () => {
    editorImageGeneration.current++;
    try { await InvalidateClipboardWrite(); } catch { /* backend may be unavailable */ }
    setCropMode(false);
    setCropArea(null);
    setIsDrawingCrop(false);
    setActiveTool('select');
  }, []);

  const handleCropAspectRatioChange = useCallback((ratio: CropAspectRatio) => {
    setCropAspectRatio(ratio);
    // If cropArea exists, constrain to new ratio
    if (cropArea) {
      const constrained = constrainToAspectRatio(cropArea, ratio);
      setCropArea(constrained);
    }
  }, [cropArea]);

  // Reset crop - restore original image
  const handleCropReset = useCallback(async () => {
    editorImageGeneration.current++;
    try { await InvalidateClipboardWrite(); } catch { /* backend may be unavailable */ }
    if (cropState.originalImage) {
      setScreenshot(cropState.originalImage);
      // Reset annotations to original (clears undo history since canvas context changed)
      resetAnnotations(cropState.originalAnnotations);
    }
    setCropState(EMPTY_CROP_STATE);
    setCropArea(null);
    setCropMode(false);
    setActiveTool('select');
  }, [cropState, resetAnnotations]);

  // Tool change handler
  const handleToolChange = useCallback((tool: EditorTool) => {
    if (tool === 'crop') {
      handleCropToolSelect();
    } else {
      if (cropMode) {
        handleCropCancel();
      }
      setActiveTool(tool);
    }
  }, [cropMode, handleCropToolSelect, handleCropCancel]);

  // Keyboard shortcuts
  useEffect(() => {
    if (!editorShortcutsEnabled) return;

    const handleKeyDown = (e: KeyboardEvent) => {
      // Skip if typing in an input field
      if (e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement) {
        return;
      }

      // Undo/Redo shortcuts (Ctrl+Z, Ctrl+Shift+Z, Ctrl+Y)
      if (!cropMode && e.ctrlKey && !e.altKey && !e.metaKey) {
        if (e.key === 'z' || e.key === 'Z') {
          e.preventDefault();
          if (e.shiftKey) {
            redoAnnotations();
          } else {
            undoAnnotations();
          }
          return;
        }
        if (e.key === 'y' || e.key === 'Y') {
          e.preventDefault();
          redoAnnotations();
          return;
        }
      }

      if (e.key === 'Delete' || e.key === 'Backspace') {
        if (!cropMode && selectedAnnotationId) {
          handleDeleteSelected();
        }
      } else if (e.key === 'Escape') {
        // Cancel crop mode if active
        if (cropMode) {
          handleCropCancel();
        } else {
          setSelectedAnnotationId(null);
          setActiveTool('select');
        }
      } else if (!e.ctrlKey && !e.altKey && !e.metaKey) {
        // Tool shortcuts (single keys without modifiers)
        const key = e.key.toLowerCase();
        switch (key) {
          case 'v':
            handleToolChange('select');
            break;
          case 'r':
            handleToolChange('rectangle');
            break;
          case 'e':
            handleToolChange('ellipse');
            break;
          case 'a':
            handleToolChange('arrow');
            break;
          case 'l':
            handleToolChange('line');
            break;
          case 't':
            handleToolChange('text');
            break;
          case 'n':
            handleToolChange('number');
            break;
          case 's':
            handleToolChange('spotlight');
            break;
          case 'm':
            handleToolChange('mosaic');
            break;
          case 'b':
            handleToolChange('blur');
            break;
          case 'c':
            handleCropToolSelect();
            break;
        }
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [editorShortcutsEnabled, selectedAnnotationId, handleDeleteSelected, handleToolChange, cropMode, handleCropCancel, handleCropToolSelect, undoAnnotations, redoAnnotations]);

  // Export helpers - simplified since cropped image is now the current screenshot
  const getCanvasDataUrl = useCallback((format: ExportFormat): string | null => {
    const stage = stageRef.current;
    if (!stage || !screenshot) return null;

    const mimeType = format === 'jpeg' ? 'image/jpeg' : 'image/png';
    // Use configured quality for JPEG (0-100 from config, convert to 0-1 for canvas API)
    const quality = format === 'jpeg' ? jpegQuality / 100 : 1;

    // Calculate the actual output dimensions
    const { totalWidth, totalHeight } = calculateOutputDimensions(
      screenshot.width,
      screenshot.height,
      padding,
      outputRatio
    );

    // Hide all Transformer nodes before export (selection handles)
    const transformers = stage.find('Transformer');
    transformers.forEach((tr) => tr.hide());

    // Save current stage properties
    const oldScaleX = stage.scaleX();
    const oldScaleY = stage.scaleY();
    const oldX = stage.x();
    const oldY = stage.y();

    // Reset stage transform for accurate export at 1:1 scale
    stage.scaleX(1);
    stage.scaleY(1);
    stage.x(0);
    stage.y(0);

    // Export only the canvas content area (not the full stage which may be larger)
    const dataUrl = stage.toDataURL({
      mimeType,
      quality,
      pixelRatio: 1,
      x: 0,
      y: 0,
      width: totalWidth,
      height: totalHeight,
    });

    // Restore stage properties
    stage.scaleX(oldScaleX);
    stage.scaleY(oldScaleY);
    stage.x(oldX);
    stage.y(oldY);

    // Restore Transformer visibility
    transformers.forEach((tr) => tr.show());

    return dataUrl;
  }, [screenshot, padding, outputRatio, jpegQuality]);

  const getBase64FromDataUrl = (dataUrl: string): string => {
    return dataUrl.split(',')[1];
  };

  // Export handlers
  const handleSave = useCallback(async () => {
    const imageGeneration = editorImageGeneration.current;
    const dataUrl = getCanvasDataUrl(exportFormat);
    if (!dataUrl) {
      setStatusMessage(t('status.export.no.canvas'));
      return;
    }

    setIsExporting(true);
    setStatusMessage(t('status.saving'));

    try {
      const base64Data = getBase64FromDataUrl(dataUrl);
      const result = await SaveImage(base64Data, exportFormat);

      if (imageGeneration !== editorImageGeneration.current) return;
      if (result.canceled) {
        setStatusMessage(undefined);
        return;
      }
      if (result.success) {
        setLastSavedPath(result.filePath);
        setStatusMessage(t('status.saved', { path: result.filePath }));
      } else {
        setStatusMessage(result.error || t('status.save.failed'));
      }
    } catch (error) {
      if (imageGeneration !== editorImageGeneration.current) return;
      console.error('Save failed:', error);
      setStatusMessage(t('status.save.failed'));
    } finally {
      setIsExporting(false);
    }

    setTimeout(() => {
      if (imageGeneration === editorImageGeneration.current) setStatusMessage(undefined);
    }, 3000);
  }, [exportFormat, getCanvasDataUrl, t]);

  const handleQuickSave = useCallback(async () => {
    const imageGeneration = editorImageGeneration.current;
    const isCurrentImage = () => imageGeneration === editorImageGeneration.current;
    const dataUrl = getCanvasDataUrl(exportFormat);
    if (!dataUrl) {
      setStatusMessage(t('status.export.no.canvas'));
      return;
    }

    setIsExporting(true);
    setStatusMessage(t('status.saving'));

    let message: string;
    try {
      const base64Data = getBase64FromDataUrl(dataUrl);
      const result = await QuickSave(base64Data, exportFormat);
      if (!isCurrentImage()) return;

      if (result.success) {
        setLastSavedPath(result.filePath);
        try {
          await navigator.clipboard.writeText(result.filePath);
          message = t('status.saved.copied', { path: result.filePath });
        } catch {
          message = t('status.saved', { path: result.filePath });
        }
      } else {
        message = result.error || t('status.quick.failed');
      }
    } catch (error) {
      console.error('Quick save failed:', error);
      message = t('status.quick.failed');
    } finally {
      setIsExporting(false);
    }

    if (!isCurrentImage()) return;
    setStatusMessage(message);
    setTimeout(() => {
      if (isCurrentImage()) setStatusMessage(undefined);
    }, 3000);
  }, [exportFormat, getCanvasDataUrl, t]);

  // Copy file path to clipboard
  const handleCopyPath = useCallback(async () => {
    if (!lastSavedPath) {
      setStatusMessage(t('status.path.none'));
      setTimeout(() => setStatusMessage(undefined), 2000);
      return;
    }

    try {
      await navigator.clipboard.writeText(lastSavedPath);
      setStatusMessage(t('status.path.copied'));
      setTimeout(() => setStatusMessage(undefined), 2000);
    } catch (error) {
      console.error('Copy path failed:', error);
      setStatusMessage(t('status.path.failed'));
      setTimeout(() => setStatusMessage(undefined), 2000);
    }
  }, [lastSavedPath, t]);

  // Helper to copy styled canvas to clipboard (used by auto-copy and manual copy)
  const copyStyledCanvasToClipboard = useCallback(async (signal?: AbortSignal): Promise<boolean> => {
    const stage = stageRef.current;
    if (!stage || !screenshot) return false;

    try {
      // Calculate the actual output dimensions
      const { totalWidth, totalHeight } = calculateOutputDimensions(
        screenshot.width,
        screenshot.height,
        padding,
        outputRatio
      );

      // Hide all Transformer nodes before export (selection handles)
      const transformers = stage.find('Transformer');
      transformers.forEach((tr) => tr.hide());

      // Save current stage properties
      const oldScaleX = stage.scaleX();
      const oldScaleY = stage.scaleY();
      const oldX = stage.x();
      const oldY = stage.y();

      // Reset stage transform for accurate export at 1:1 scale
      stage.scaleX(1);
      stage.scaleY(1);
      stage.x(0);
      stage.y(0);

      // Export only the canvas content area (not the full stage which may be larger)
      const canvas = stage.toCanvas({
        pixelRatio: 1,
        x: 0,
        y: 0,
        width: totalWidth,
        height: totalHeight,
      });

      // Restore stage properties
      stage.scaleX(oldScaleX);
      stage.scaleY(oldScaleY);
      stage.x(oldX);
      stage.y(oldY);

      // Restore Transformer visibility
      transformers.forEach((tr) => tr.show());

      const blob = await new Promise<Blob | null>((resolve) => {
        canvas.toBlob(resolve, 'image/png');
      });

      if (!blob || signal?.aborted) return false;

      // Convert the PNG blob to base64 and hand it to the Go backend, which
      // writes it to the Windows clipboard via Win32. This works even when
      // the window does not have focus (e.g. right after a global hotkey
      // capture), unlike the WebView2 navigator.clipboard API.
      const dataUrl = await new Promise<string>((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => resolve(reader.result as string);
        reader.onerror = () => reject(reader.error);
        reader.readAsDataURL(blob);
      });
      if (signal?.aborted) return false;

      const base64 = getBase64FromDataUrl(dataUrl);
      await CopyImageToClipboard(base64);
      return true;
    } catch (error) {
      console.error('Failed to copy styled canvas:', error);
      return false;
    }
  }, [screenshot, padding, outputRatio]);

  // Manual copy to clipboard handler (uses helper)
  const handleCopyToClipboard = useCallback(async () => {
    if (!stageRef.current || !screenshot) {
      setStatusMessage(t('status.copy.none'));
      return;
    }

    setIsExporting(true);
    setStatusMessage(t('status.copying'));

    const success = await copyStyledCanvasToClipboard();

    if (success) {
      setStatusMessage(t('status.copied'));
    } else {
      setStatusMessage(t('status.copy.failed'));
    }

    setIsExporting(false);
    setTimeout(() => setStatusMessage(undefined), 2000);
  }, [screenshot, copyStyledCanvasToClipboard, t]);

  // Auto-copy styled canvas to clipboard after capture completes
  useEffect(() => {
    if (!pendingAutoCopy || !screenshotReady) return;

    const controller = new AbortController();
    autoCopyController.current = controller;
    const { signal } = controller;

    const performAutoCopy = async () => {
      try {
        const cfg = await GetConfig();
        if (signal.aborted) return;

        if (!cfg.export?.autoCopyToClipboard) {
          setPendingAutoCopy(false);
          return;
        }

        // Allow the remaining canvas effects to settle after the screenshot mounts.
        await new Promise(resolve => setTimeout(resolve, 300));
        if (signal.aborted) return;

        const success = await copyStyledCanvasToClipboard(signal);
        if (signal.aborted) return;

        if (success) {
          setStatusMessage(t('status.copied'));
          setTimeout(() => setStatusMessage(undefined), 2000);
        }
      } catch (err) {
        console.error('Auto-copy failed:', err);
      }

      if (!signal.aborted) {
        setPendingAutoCopy(false);
      }
    };

    performAutoCopy();

    return () => {
      controller.abort();
      autoCopyController.current = null;
    };
  }, [pendingAutoCopy, screenshotReady, copyStyledCanvasToClipboard, t]);

  // Keyboard shortcuts for export, import, and clipboard paste
  useEffect(() => {
    if (!editorShortcutsEnabled) return;

    const handleExportKeyDown = (e: KeyboardEvent) => {
      // Skip if typing in an input field
      if (e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement) {
        return;
      }

      // Ctrl+O for import
      if (e.ctrlKey && e.key === 'o') {
        e.preventDefault();
        handleImportImage();
        return;
      }

      // Ctrl+V replaces the current image with the clipboard image
      if (e.ctrlKey && e.key === 'v') {
        e.preventDefault();
        handleClipboardCapture();
        return;
      }

      if (!screenshot) return;

      if (e.ctrlKey && e.key.toLowerCase() === 's') {
        e.preventDefault();
        if (imageExportDisabled) return;
        if (e.shiftKey) {
          handleSave();
        } else {
          handleQuickSave();
        }
      } else if (e.ctrlKey && e.key === 'c') {
        e.preventDefault();
        if (imageExportDisabled) return;
        handleCopyToClipboard();
      }
    };

    window.addEventListener('keydown', handleExportKeyDown);
    return () => window.removeEventListener('keydown', handleExportKeyDown);
  }, [editorShortcutsEnabled, imageExportDisabled, screenshot, handleSave, handleQuickSave, handleCopyToClipboard, handleImportImage, handleClipboardCapture]);

  return (
    <LangContext.Provider value={lang}>
    <div
      className="flex flex-col h-screen bg-transparent relative"
      onDrop={handleDrop}
      onDragOver={handleDragOver}
      onDragEnter={handleDragEnter}
      onDragLeave={handleDragLeave}
    >
      {/* Drag & drop overlay */}
      {isDragging && (
        <div className="absolute inset-0 z-50 flex items-center justify-center bg-violet-500/20 backdrop-blur-sm border-2 border-dashed border-violet-400 rounded-lg m-2 pointer-events-none">
          <div className="text-center">
            <div className="text-4xl mb-2">📷</div>
            <div className="text-lg font-semibold text-violet-200">{t('drop.title')}</div>
            <div className="text-sm text-violet-300/70">{t('drop.formats')}</div>
          </div>
        </div>
      )}
      <TitleBar onMinimize={handleMinimizeToTray} />
      <CaptureToolbar
        hotkeys={hotkeys}
        onCapture={handleCapture}
        isCapturing={isCapturing}
        hasScreenshot={!!screenshot}
        onClear={handleClear}
        onMinimize={handleMinimizeToTray}
        onOpenSettings={() => setShowSettings(true)}
        onImportImage={handleImportImage}
        onClipboardCapture={handleClipboardCapture}
      />

      {screenshot && !cropMode && (
        <>
          <AnnotationToolbar
            activeTool={activeTool}
            strokeColor={strokeColor}
            fillColor={fillColor}
            strokeWidth={strokeWidth}
            cornerRadius={shapeCornerRadius}
            fontSize={fontSize}
            fontStyle={fontStyle}
            onToolChange={handleToolChange}
            onColorChange={handleStrokeColorChange}
            onFillColorChange={handleFillColorChange}
            onStrokeWidthChange={handleStrokeWidthChange}
            onCornerRadiusChange={handleShapeCornerRadiusChange}
            onFontSizeChange={handleFontSizeChange}
            onFontStyleChange={handleFontStyleChange}
            onCurvedChange={handleCurvedChange}
            onDeleteSelected={handleDeleteSelected}
            hasSelection={!!selectedAnnotationId}
            selectedAnnotation={selectedAnnotationId ? annotations.find(a => a.id === selectedAnnotationId) : undefined}
            canUndo={canUndo}
            canRedo={canRedo}
            onUndo={undoAnnotations}
            onRedo={redoAnnotations}
          />
        </>
      )}

      {screenshot && cropMode && (
        <div className="flex justify-center py-2">
          <CropToolbar
            aspectRatio={cropAspectRatio}
            onAspectRatioChange={handleCropAspectRatioChange}
            onApply={handleCropApply}
            onCancel={handleCropCancel}
            onReset={handleCropReset}
            canApply={screenshotReady && !!cropArea && cropArea.width >= 20 && cropArea.height >= 20}
            canReset={cropState.originalImage !== null}
          />
        </div>
      )}

      <div className="flex flex-1 overflow-hidden">
        <EditorCanvas
          shortcutsEnabled={editorShortcutsEnabled}
          screenshot={screenshot}
          onRenderedScreenshotChange={setRenderedScreenshot}
          padding={padding}
          cornerRadius={cornerRadius}
          shadowSize={shadowSize}
          backgroundColor={backgroundColor}
          outputRatio={outputRatio}
          inset={inset}
          insetBackgroundColor={insetBackgroundColor ?? extractedColor ?? undefined}
          borderEnabled={borderEnabled}
          borderWeight={borderWeight}
          borderColor={borderColor}
          borderOpacity={borderOpacity}
          borderType={borderType}
          stageRef={stageRef}
          activeTool={activeTool}
          annotations={canvasAnnotations}
          selectedAnnotationId={cropMode ? null : selectedAnnotationId}
          strokeColor={strokeColor}
          fillColor={fillColor}
          strokeWidth={strokeWidth}
          shapeCornerRadius={shapeCornerRadius}
          fontSize={fontSize}
          fontStyle={fontStyle}
          nextNumber={nextNumber}
          onAnnotationAdd={handleAnnotationAdd}
          onAnnotationSelect={handleAnnotationSelect}
          onAnnotationUpdate={handleAnnotationUpdate}
          onToolChange={handleToolChange}
          // Crop props
          cropMode={cropMode}
          cropArea={cropArea}
          cropAspectRatio={cropAspectRatio}
          isDrawingCrop={isDrawingCrop}
          onCropChange={handleCropChange}
          onCropStart={handleCropChange}
          onDrawingCropChange={setIsDrawingCrop}
        />

        {screenshot && (
          <SettingsPanel
            padding={padding}
            cornerRadius={cornerRadius}
            shadowSize={shadowSize}
            backgroundColor={backgroundColor}
            outputRatio={outputRatio}
            showBackground={showBackground}
            imageWidth={screenshot.width}
            imageHeight={screenshot.height}
            inset={inset}
            autoBackground={autoBackground}
            extractedColor={extractedColor}
            insetBackgroundColor={insetBackgroundColor}
            borderEnabled={borderEnabled}
            borderWeight={borderWeight}
            borderColor={borderColor}
            borderOpacity={borderOpacity}
            borderType={borderType}
            onPaddingChange={setPadding}
            onCornerRadiusChange={setCornerRadius}
            onShadowSizeChange={setShadowSize}
            onBackgroundChange={setBackgroundColor}
            onOutputRatioChange={setOutputRatio}
            onShowBackgroundChange={handleShowBackgroundChange}
            onInsetChange={setInset}
            onAutoBackgroundChange={handleAutoBackgroundChange}
            onInsetBackgroundColorChange={setInsetBackgroundColor}
            onBorderEnabledChange={setBorderEnabled}
            onBorderWeightChange={setBorderWeight}
            onBorderColorChange={setBorderColor}
            onBorderOpacityChange={setBorderOpacity}
            onBorderTypeChange={setBorderType}
          />
        )}
      </div>

      {screenshot && (
        <ExportToolbar
          format={exportFormat}
          onFormatChange={setExportFormat}
          onSave={handleSave}
          onQuickSave={handleQuickSave}
          onCopyToClipboard={handleCopyToClipboard}
          onCopyPath={handleCopyPath}
          onOpenLibrary={() => setShowLibrary(true)}
          lastSavedPath={lastSavedPath}
          isExporting={isExporting}
          imageExportDisabled={imageExportDisabled}
        />
      )}

      <StatusBar screenshot={screenshot} message={statusMessage} />

      <WindowPicker
        isOpen={showWindowPicker}
        onClose={() => setShowWindowPicker(false)}
        onSelect={handleWindowSelect}
      />

      <LibraryWindow
        isOpen={showLibrary}
        onClose={handleLibraryClose}
        onCapture={handleLibraryCapture}
        onEdit={handleLibraryEdit}
      />

      <SettingsModal
        isOpen={showSettings}
        onClose={() => setShowSettings(false)}
        lang={lang}
        onHotkeysSaved={setHotkeys}
        onDefaultFormatSaved={setExportFormat}
        onJpegQualitySaved={setJpegQuality}
      />

      {updateInfo && (
        <UpdateModal updateInfo={updateInfo} onClose={() => setUpdateInfo(null)} />
      )}
    </div>
    </LangContext.Provider>
  );
}

export default App;
