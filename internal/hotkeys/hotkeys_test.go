package hotkeys

import "testing"

// TestIsSystemReserved verifies paste/copy/save style shortcuts are blocked
// from being registered as global capture hotkeys.
func TestIsSystemReserved(t *testing.T) {
	tests := []struct {
		name string
		mods uint
		key  uint
		want bool
	}{
		// Pasted shortcuts must be reserved.
		{"Ctrl+V", ModCtrl, 0x56, true},
		{"Ctrl+C", ModCtrl, 0x43, true},
		{"Ctrl+X", ModCtrl, 0x58, true},
		{"Ctrl+Z", ModCtrl, 0x5A, true},
		{"Ctrl+A", ModCtrl, 0x41, true},
		{"Ctrl+S", ModCtrl, 0x53, true},
		{"Ctrl+O", ModCtrl, 0x4F, true},
		{"Ctrl+F", ModCtrl, 0x46, true},
		{"Ctrl+T", ModCtrl, 0x54, true},
		{"Ctrl+N", ModCtrl, 0x4E, true},
		{"Ctrl+W", ModCtrl, 0x57, true},
		{"Ctrl+P", ModCtrl, 0x50, true},
		{"Ctrl+Tab", ModCtrl, 0x09, true},
		{"Ctrl+Enter", ModCtrl, 0x0D, true},
		{"Ctrl+Alt+Delete", ModCtrl | ModAlt, 0x2E, true},
		{"Alt+Tab", ModAlt, 0x09, true},
		{"Win+V", ModWin, 0x56, true},
		{"Win+Shift+V", ModWin | ModShift, 0x56, true},
		{"Shift+Insert", ModShift, 0x2D, true},
		{"Ctrl+Insert", ModCtrl, 0x2D, true},
		{"Shift+Delete", ModShift, 0x2E, true},
		{"Shift+F10", ModShift, 0x79, true},
		{"Alt+Esc", ModAlt, 0x1B, true},
		{"Ctrl+Esc", ModCtrl, 0x1B, true},
		{"Alt+F4", ModAlt, 0x73, true},
		{"Tab bare", 0, 0x09, true},
		{"Enter bare", 0, 0x0D, true},
		{"Escape bare", 0, 0x1B, true},
		{"Backspace bare", 0, 0x08, true},
		{"Delete bare", 0, 0x2E, true},
		{"Arrow bare", 0, 0x26, true},
		{"Shift+V", ModShift, 0x56, true},
		{"Ctrl+H", ModCtrl, 0x48, true},
		{"Ctrl+1", ModCtrl, 0x31, true},
		// Bare letters/digits would hijack typing.
		{"V bare", 0, 0x56, true},
		{"5 bare", 0, 0x35, true},
		{"Space bare", 0, 0x20, true},

		// These remain valid capture hotkeys.
		{"PrintScreen", 0, VK_SNAPSHOT, false},
		{"Ctrl+PrintScreen", ModCtrl, VK_SNAPSHOT, false},
		{"Ctrl+Shift+PrintScreen", ModCtrl | ModShift, VK_SNAPSHOT, false},
		// Ctrl+Shift+V is "paste as plain text" in many apps; keep it reserved
		// together with the other Ctrl+letter clipboard shortcuts.
		{"Ctrl+Shift+V", ModCtrl | ModShift, 0x56, true},
		{"Alt+V", ModAlt, 0x56, false},
		{"Ctrl+Alt+V", ModCtrl | ModAlt, 0x56, false},
		{"F5", 0, VK_F5, false},
		{"Ctrl+F5", ModCtrl, VK_F5, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsSystemReserved(tc.mods, tc.key); got != tc.want {
				t.Errorf("IsSystemReserved(%#x, %#x) = %v, want %v", tc.mods, tc.key, got, tc.want)
			}
		})
	}
}

// TestValidateHotkeyBinding verifies the string-level validation used by the
// settings UI and SaveConfig.
func TestValidateHotkeyBinding(t *testing.T) {
	tests := []struct {
		binding string
		want    string
	}{
		{"", ""},
		{"PrintScreen", ""},
		{"Ctrl+PrintScreen", ""},
		{"Ctrl+Shift+PrintScreen", ""},
		{"F12", ""},
		{"Ctrl+V", "reserved"},
		{"V", "reserved"},
		{"Ctrl+C", "reserved"},
		{"Win+V", "reserved"},
		{"Shift+Insert", "reserved"},
		{"Tab", "reserved"},
		{"Alt+F4", "reserved"},
		{"Ctrl+Shift+V", "reserved"},
		{"NotAKey", "invalid"},
		{"Ctrl+NotAKey", "invalid"},
	}

	for _, tc := range tests {
		if got := ValidateHotkeyBinding(tc.binding); got != tc.want {
			t.Errorf("ValidateHotkeyBinding(%q) = %q, want %q", tc.binding, got, tc.want)
		}
	}
}
