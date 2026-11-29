//go:build !windows

package pdfium

import "github.com/ebitengine/purego"

// dlOpen 在 Unix 平台通过 dlopen 加载动态库。
func dlOpen(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_LOCAL)
}

// dlSym 解析符号地址。
func dlSym(handle uintptr, name string) (uintptr, error) {
	return purego.Dlsym(handle, name)
}

// dlClose 卸载动态库。
func dlClose(handle uintptr) {
	_ = purego.Dlclose(handle)
}
