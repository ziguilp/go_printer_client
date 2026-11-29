//go:build windows

package pdfium

import "golang.org/x/sys/windows"

// dlOpen 在 Windows 平台通过 LoadLibrary 加载动态库。
func dlOpen(path string) (uintptr, error) {
	h, err := windows.LoadLibrary(path)
	return uintptr(h), err
}

// dlSym 解析符号地址。
func dlSym(handle uintptr, name string) (uintptr, error) {
	return windows.GetProcAddress(windows.Handle(handle), name)
}

// dlClose 卸载动态库。
func dlClose(handle uintptr) {
	_ = windows.FreeLibrary(windows.Handle(handle))
}
