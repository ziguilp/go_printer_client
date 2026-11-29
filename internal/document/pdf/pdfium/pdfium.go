// Package pdfium 通过动态加载 pdfium 原生库实现 PDF 渲染（主要用于 Windows 静默打印）。
//
// 设计要点：
//   - 使用 purego 动态加载（无 cgo），保证六平台交叉编译不受影响；
//   - 原生库（pdfium.dll / libpdfium.dylib / libpdfium.so）随安装包附带，
//     运行时按可执行文件目录、系统库路径顺序查找；
//   - 所有绑定函数均使用整数/指针 ABI（页面尺寸通过 FPDF_GetPageSizeByIndex
//     的出参获取），避免浮点返回值在不同平台调用约定下的兼容问题。
//
// 许可证：pdfium 为 BSD 许可（见 THIRD_PARTY_NOTICES.md）。
package pdfium

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Library 封装已加载的 pdfium 动态库及所需函数符号。
type Library struct {
	handle uintptr
	mu     sync.Mutex // pdfium 全局初始化/渲染非并发安全，串行化调用

	initLibrary        func()
	destroyLibrary     func()
	loadMemDocument    func(data unsafe.Pointer, size int32, password uintptr) uintptr
	closeDocument      func(doc uintptr)
	getPageCount       func(doc uintptr) int32
	getPageSizeByIndex func(doc uintptr, index int32, width, height unsafe.Pointer) int32
	loadPage           func(doc uintptr, index int32) uintptr
	closePage          func(page uintptr)
	bitmapCreateEx     func(width, height, format int32, buffer unsafe.Pointer, stride int32) uintptr
	bitmapDestroy      func(bmp uintptr)
	bitmapGetBuffer    func(bmp uintptr) unsafe.Pointer
	renderPageBitmap   func(bmp, page uintptr, startX, startY, sizeX, sizeY, rotate, flags int32)
}

var (
	defaultLib  *Library
	defaultOnce sync.Once
	defaultErr  error
)

// libNames 返回当前平台的 pdfium 库文件名候选。
func libNames() []string {
	switch runtime.GOOS {
	case "windows":
		return []string{"pdfium.dll"}
	case "darwin":
		return []string{"libpdfium.dylib"}
	default:
		return []string{"libpdfium.so"}
	}
}

// searchPaths 返回库文件搜索路径：可执行文件目录 > 可执行文件目录/lib > 系统默认。
func searchPaths() []string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		dirs = append(dirs, exeDir, filepath.Join(exeDir, "lib"))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd, filepath.Join(wd, "lib"))
	}
	// 开发/测试环境可通过环境变量指定库目录
	if p := os.Getenv("PDFIUM_LIB_DIR"); p != "" {
		dirs = append([]string{p}, dirs...)
	}
	// Linux 安装包固定库路径（deb/rpm 安装到 /usr/lib/print-agent）
	if runtime.GOOS == "linux" {
		dirs = append(dirs, "/usr/lib/print-agent")
	}
	return dirs
}

// Open 从指定路径加载 pdfium 库。path 为空时按搜索路径自动查找。
func Open(path string) (*Library, error) {
	var candidates []string
	if path != "" {
		candidates = []string{path}
	} else {
		for _, dir := range searchPaths() {
			for _, name := range libNames() {
				candidates = append(candidates, filepath.Join(dir, name))
			}
		}
		// 最后尝试系统库搜索（dlopen/LoadLibrary 默认路径）
		candidates = append(candidates, libNames()...)
	}

	var handle uintptr
	var lastErr error
	for _, c := range candidates {
		h, err := dlOpen(c)
		if err == nil && h != 0 {
			handle = h
			break
		}
		lastErr = err
	}
	if handle == 0 {
		return nil, fmt.Errorf("pdfium: 未找到原生库（已尝试 %d 个路径）: %w", len(candidates), lastErr)
	}

	lib := &Library{handle: handle}
	// 绑定所需符号；全部为整数/指针签名，跨平台 ABI 安全
	bind := []struct {
		name string
		fn   interface{}
	}{
		{"FPDF_InitLibrary", &lib.initLibrary},
		{"FPDF_DestroyLibrary", &lib.destroyLibrary},
		{"FPDF_LoadMemDocument", &lib.loadMemDocument},
		{"FPDF_CloseDocument", &lib.closeDocument},
		{"FPDF_GetPageCount", &lib.getPageCount},
		{"FPDF_GetPageSizeByIndex", &lib.getPageSizeByIndex},
		{"FPDF_LoadPage", &lib.loadPage},
		{"FPDF_ClosePage", &lib.closePage},
		{"FPDFBitmap_CreateEx", &lib.bitmapCreateEx},
		{"FPDFBitmap_Destroy", &lib.bitmapDestroy},
		{"FPDFBitmap_GetBuffer", &lib.bitmapGetBuffer},
		{"FPDF_RenderPageBitmap", &lib.renderPageBitmap},
	}
	for _, b := range bind {
		if _, err := dlSym(handle, b.name); err != nil {
			return nil, fmt.Errorf("pdfium: 符号 %s 解析失败: %w", b.name, err)
		}
		purego.RegisterLibFunc(b.fn, handle, b.name)
	}
	lib.initLibrary()
	return lib, nil
}

// Default 返回进程级共享实例（懒加载）。库不存在时返回错误，调用方应降级处理。
func Default() (*Library, error) {
	defaultOnce.Do(func() {
		defaultLib, defaultErr = Open("")
	})
	return defaultLib, defaultErr
}

// Close 释放库资源。
func (l *Library) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.handle != 0 {
		l.destroyLibrary()
		dlClose(l.handle)
		l.handle = 0
	}
}

// PageCount 返回 PDF 页数。
func (l *Library) PageCount(data []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	doc, err := l.loadDoc(data)
	if err != nil {
		return 0, err
	}
	defer l.closeDocument(doc)
	return int(l.getPageCount(doc)), nil
}

// loadDoc 从内存加载文档（调用方需持有锁）。
func (l *Library) loadDoc(data []byte) (uintptr, error) {
	if len(data) == 0 {
		return 0, fmt.Errorf("pdfium: 空文档")
	}
	doc := l.loadMemDocument(unsafe.Pointer(&data[0]), int32(len(data)), 0)
	if doc == 0 {
		return 0, fmt.Errorf("pdfium: 文档加载失败（可能已加密或损坏）")
	}
	return doc, nil
}

// Render 将 PDF 全部页面按指定 DPI 渲染为 RGBA 图像。
// 这是 Windows GDI 打印管线的输入；macOS/Linux 通常直接把 PDF 交给 CUPS。
func (l *Library) Render(data []byte, dpi int) ([]*image.RGBA, error) {
	if dpi <= 0 {
		dpi = 300
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	doc, err := l.loadDoc(data)
	if err != nil {
		return nil, err
	}
	defer l.closeDocument(doc)

	count := int(l.getPageCount(doc))
	if count == 0 {
		return nil, fmt.Errorf("pdfium: 文档无页面")
	}
	pages := make([]*image.RGBA, 0, count)
	for i := 0; i < count; i++ {
		img, err := l.renderPage(doc, int32(i), dpi)
		if err != nil {
			return nil, fmt.Errorf("pdfium: 第 %d 页渲染失败: %w", i+1, err)
		}
		pages = append(pages, img)
	}
	return pages, nil
}

// renderPage 渲染单页（调用方需持有锁）。
func (l *Library) renderPage(doc uintptr, index int32, dpi int) (*image.RGBA, error) {
	// 页面尺寸单位为 PostScript 点（1/72 英寸），通过出参获取避免浮点返回值
	var wPt, hPt float64
	if l.getPageSizeByIndex(doc, index, unsafe.Pointer(&wPt), unsafe.Pointer(&hPt)) == 0 {
		return nil, fmt.Errorf("获取页面尺寸失败")
	}
	w := int(wPt/72.0*float64(dpi) + 0.5)
	h := int(hPt/72.0*float64(dpi) + 0.5)
	if w <= 0 || h <= 0 || w > 20000 || h > 20000 {
		return nil, fmt.Errorf("页面尺寸异常: %dx%d", w, h)
	}

	page := l.loadPage(doc, index)
	if page == 0 {
		return nil, fmt.Errorf("页面加载失败")
	}
	defer l.closePage(page)

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	// 预填白色背景：pdfium 默认输出透明背景，打印必须为白底
	for i := 0; i < len(img.Pix); i++ {
		img.Pix[i] = 0xFF
	}
	// FPDFBitmap_BGRA = 4；pdfium 输出 BGRA 字节序
	const bgraFormat = 4
	bmp := l.bitmapCreateEx(int32(w), int32(h), bgraFormat, unsafe.Pointer(&img.Pix[0]), int32(img.Stride))
	if bmp == 0 {
		return nil, fmt.Errorf("位图创建失败")
	}
	defer l.bitmapDestroy(bmp)

	// FPDF_ANNOT=0x01 渲染批注；输出为 BGRA 字节序，随后在 Go 侧转换为 RGBA
	const flags = 0x01
	l.renderPageBitmap(bmp, page, 0, 0, int32(w), int32(h), 0, flags)

	// BGRA -> RGBA：交换每像素的 B 与 R 分量
	pix := img.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		pix[i], pix[i+2] = pix[i+2], pix[i]
	}
	return img, nil
}
