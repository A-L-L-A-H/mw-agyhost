//go:build windows

package notify

import (
	"testing"

	"golang.org/x/sys/windows"
)

// TestNotifyProcsResolveInDeclaredDLL guards against the class of startup
// panic where a Win32 entry point is looked up in the wrong DLL: a
// LazyProc.Call runs mustFind and panics the whole process when the
// procedure is missing from the module it was bound to.
func TestNotifyProcsResolveInDeclaredDLL(t *testing.T) {
	cases := []struct {
		dll  string
		proc string
	}{
		{"user32.dll", "RegisterClassExW"},
		{"user32.dll", "CreateWindowExW"},
		{"user32.dll", "DefWindowProcW"},
		{"user32.dll", "GetMessageW"},
		{"user32.dll", "DispatchMessageW"},
		{"user32.dll", "PostMessageW"},
		{"user32.dll", "DestroyWindow"},
		{"user32.dll", "UnregisterClassW"},
		{"user32.dll", "LoadIconW"},
		{"user32.dll", "SetWindowLongPtrW"},
		{"kernel32.dll", "GetModuleHandleW"},
		{"shell32.dll", "Shell_NotifyIconW"},
	}
	for _, c := range cases {
		p := windows.NewLazySystemDLL(c.dll).NewProc(c.proc)
		if err := p.Find(); err != nil {
			t.Errorf("%s!%s does not resolve: %v", c.dll, c.proc, err)
		}
	}
}
