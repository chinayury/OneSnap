<div align="center">

<img src="docs/assets/logo.png" alt="OneSnap logo" width="112" height="112">

# OneSnap

**Capture · Annotate · Save** — a screenshot annotation tool for Windows

[![CI](https://github.com/chinayury/OneSnap/actions/workflows/ci.yml/badge.svg)](https://github.com/chinayury/OneSnap/actions/workflows/ci.yml)
[![Release](https://github.com/chinayury/OneSnap/actions/workflows/release.yml/badge.svg)](https://github.com/chinayury/OneSnap/actions/workflows/release.yml)
[![License](https://img.shields.io/badge/License-AGPL--3.0--or--later-blue.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/Platform-Windows%2010%20%7C%2011%20(x64)-0078D6)](#install)

[Download](#install) · [Quick start](#quick-start) · [Features](#features) · [FAQ](docs/FAQ.md) · [简体中文](README.md)

</div>

Press a hotkey, drag over any part of the screen and land straight in the editor:
arrows, text, step numbers, mosaic/blur, a nice gradient background, then copy or
save with one keystroke.

Built with [Wails](https://wails.io): a native Go backend and a React canvas editor.
Small download, fast start-up, no runtime to install (Windows 10/11 ship WebView2).

![OneSnap demo: import a screenshot, frame the important button, add numbers, an arrow and a caption, mask private data and copy](docs/assets/demo.gif)

## Quick start

1. Download `OneSnap-<version>-Windows-x64.zip` from [Releases](https://github.com/chinayury/OneSnap/releases/latest) and unzip it anywhere;
2. Start `OneSnap.exe`; it keeps running in the system tray (if SmartScreen shows up on the first run, choose **More info → Run anyway**);
3. Press `Ctrl + PrintScreen` and drag over the area you want — the capture opens in the editor;
4. Annotate with the toolbar or shortcuts, then press `Ctrl + C` to copy or `Ctrl + S` to quick-save.

Just want to try the tools? Save the [sample image](docs/assets/sample.png) and drop it into the editor.

## Screenshots

| Editor | Exported result |
| :--: | :--: |
| ![OneSnap editor: a screenshot with a frame, step badges, an arrow, captions and mosaic, with the style panel on the right](docs/assets/screenshot-editor-en.png) | ![Exported image: the annotated capture with rounded corners on a gradient background](docs/assets/screenshot-export.png) |

<details>
<summary>Screenshot library</summary>

![Screenshot library: browse recent captures by time, edit or delete them](docs/assets/screenshot-library.png)

</details>

## Features

**Capture**

- Region capture with a native Win32 overlay: drag across monitors, `Space` moves the selection, `Esc` cancels
- Full-screen and window capture (with live thumbnail picker)
- Import from the clipboard, from a file, or by drag and drop
- Multi-monitor and high-DPI support (per-monitor DPI aware)
- Choose what happens after a capture (Settings → Startup): **open the editor**, or **quick-save** straight to a folder as PNG (no window, tray balloon shows the path)

**Editor**

- Rectangle / ellipse / arrow (straight or curved) / line / text / step number / spotlight
- **Mosaic / blur** to hide sensitive information
- Crop (free ratio plus 16:9 / 4:3 / 1:1 / 9:16 / 3:4 presets)
- Styled background: gradient presets, rounded corners, shadow, border, auto color
- Undo / redo (Ctrl+Z / Ctrl+Shift+Z)

**Export**

- Pick the default format and JPEG quality in Settings → Export. The toolbar can switch between PNG and JPEG for the current image; the save buttons and shortcuts follow it.
- Save as, quick save (automatic naming: timestamp / date / incrementing number), copy to clipboard
- File extensions are optional when saving. Type `.png` for PNG or `.jpg` / `.jpeg` for JPEG in any case; if the extension does not match, rename the file or switch the format in the toolbar.
- After a successful save, **Copy Path** copies the last saved location of the current image
- Screenshot library: browse, edit and delete past captures
- Optional automatic copy after each capture

**System integration**

- Global hotkeys (defaults: `PrintScreen` for full screen, `Ctrl+PrintScreen` for a region, `Ctrl+Shift+PrintScreen` for a window; all customizable)
- System tray: left click opens the library, double click shows the window, right click opens the menu (follows the UI language)
- Start with Windows, close to tray, minimize to tray
- In-app updates: the update window downloads the new version and restarts into it. If anything fails the previous version is restored, with GitHub as the manual fallback. **Later** only closes the reminder; **Skip this version** stops reminding after the choice has been saved.

**Chinese and English**

- Switch between 中文 and English in Settings → General or from the tray menu; takes effect immediately and is remembered
- Every button has a tooltip that follows the UI language
- The selection overlay hints switch language as well

## Shortcuts

| Action | Default | Customizable |
| --- | --- | --- |
| Full-screen capture | `PrintScreen` | ✓ |
| Region capture | `Ctrl+PrintScreen` | ✓ |
| Window capture | `Ctrl+Shift+PrintScreen` | ✓ |
| Save as | `Ctrl+Shift+S` | Fixed |
| Quick save | `Ctrl+S` | Fixed |
| Copy to clipboard | `Ctrl+C` | Fixed |
| Paste clipboard image | `Ctrl+V` | Fixed |
| Import image | `Ctrl+O` | Fixed |
| Switch annotation tool | `V` `R` `E` `A` `L` `T` `N` `S` `M` `B` `C` | Fixed |

## Install

1. Open the [Releases](https://github.com/chinayury/OneSnap/releases/latest) page;
2. Download `OneSnap-<version>-Windows-x64.zip` and unzip it;
3. Run `OneSnap.exe` (Windows SmartScreen may show a warning on the first run; choose **Run anyway**);
4. OneSnap keeps running in the tray — press the global hotkey to capture.

Requirements: Windows 10 (1809+) or Windows 11, x64.

- Portable: unzip and run. The package includes the `LICENSE` text.
- Settings live in `%APPDATA%\OneSnap\config.json`; quick saves go to `Pictures\OneSnap` by default. Both can be changed in Settings.
- No data collection: apart from checking for and downloading updates from GitHub, OneSnap never touches the network, and captures are never uploaded.

See the [FAQ](docs/FAQ.md) for more.

## Build from source

Requirements: Go 1.26+, Node.js 22.12+ (the CI uses the Node 22 line), [Wails CLI v2](https://wails.io/docs/gettingstarted/installation) and the WebView2 Runtime (included in Windows 11).

```bash
git clone https://github.com/chinayury/OneSnap.git
cd OneSnap
wails build
```

The executable ends up at `build/bin/OneSnap.exe`.

Development mode (hot reload):

```bash
wails dev
```

## Project layout

```
├── main.go                  # entry point: single-instance mutex, Wails options
├── app.go                   # every backend API bound to the frontend
├── internal/
│   ├── config/              # settings persistence, start with Windows (registry)
│   ├── hotkeys/             # global hotkeys (RegisterHotKey message loop)
│   ├── overlay/             # native region selection overlay (layered window + GDI)
│   ├── screenshot/          # screen and window capture, clipboard image I/O
│   ├── windows/             # window enumeration and thumbnails
│   ├── library/             # screenshot library scan and thumbnails
│   ├── tray/                # system tray menu
│   └── updater/             # GitHub Releases update check and install
├── frontend/                # React + TypeScript + Konva editor
│   └── src/components/      # toolbars, canvas, annotation shapes, settings, library
├── docs/                    # architecture, release process, FAQ, research notes, dev log
├── .github/                 # CI / Release workflows, issue and PR templates
└── build/                   # icons and Windows build resources
```

## Differences from upstream

OneSnap is a heavily reworked fork of WinShot (thanks to [mrgoonie/winshot](https://github.com/mrgoonie/winshot)).
Main changes:

- New **mosaic / blur** annotation tools
- Localized overlay hints and tray menu (real GDI font rendering with DPI scaling)
- Removed cloud upload (Cloudflare R2 / Google Drive) and the AWS/Google SDK dependencies to focus on local use
- Fixed settings saves that wiped unrelated editor and window preferences
- Fixed bounds checks in clipboard DIB parsing and cleaned up unsafe pointer usage for Go vet
- New icon, documentation and build/release pipeline

## Contributing

- Questions, bugs and ideas: check the [FAQ](docs/FAQ.md) first, then use an [issue template](https://github.com/chinayury/OneSnap/issues/new/choose).
- Code: read the [contributing guide](CONTRIBUTING.md), fork the repository, branch from `main` and open a pull request.
- Security issues: follow the [security policy](SECURITY.md) and report them privately.
- Please follow the [code of conduct](CODE_OF_CONDUCT.md); see [SUPPORT.md](SUPPORT.md) for where to get help.

## Roadmap

- [ ] Pin to screen: keep a capture always on top
- [ ] Scrolling capture
- [ ] GIF / MP4 recording
- [x] Chinese and English interface

## Support the project

OneSnap is maintained by one person in their spare time and is free. If it saves you
time, a ⭐ Star, a recommendation to a friend, or an issue or pull request means a lot.

## License and information

Developer: 智维ITMSKY (Zhiwei ITMSKY)

Copyright: Copyright (C) 2026 智维ITMSKY

Website: http://www.itmsky.com

License: GNU Affero General Public License v3.0 or later (AGPL-3.0-or-later, see [LICENSE](LICENSE))

SPDX-License-Identifier: AGPL-3.0-or-later

> This program is free software: you can redistribute it and/or modify it under the terms of the GNU Affero General Public License as published by the Free Software Foundation, either version 3 of the License, or (at your option) any later version.
> This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU Affero General Public License for more details.
> If you modify this program and let the public use it over a network (SaaS, web sites, APIs and other online services), you must offer the complete corresponding source of the modified version to the users of that service.
> You should have received a copy of the GNU Affero General Public License along with this program; if not, see <https://www.gnu.org/licenses/>.
