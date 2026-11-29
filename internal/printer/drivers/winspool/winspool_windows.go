//go:build windows

// Package winspool 通过 Win32 Spooler API 实现 Windows 系统打印（无 cgo，纯 syscall）。
//
// 能力：
//   - EnumPrintersW 枚举系统打印机（含 USB 与网络映射打印机）；
//   - RAW 通道：StartDocPrinter/WritePrinter 直送 ESC/POS、ZPL、TSPL 等原始指令；
//   - GDI 通道：CreateDCW + StretchDIBits 渲染图像/PDF 位图，实现静默打印；
//   - DeviceCapabilitiesW 检测纸张、双面、彩色等能力。
//
// 注意：Windows Service（Session 0）与当前用户的打印机可见性存在差异，
// 详见 docs/security.md 与 docs/testing.md 的人工验证步骤。
package winspool

import (
	"fmt"
	"image"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winspool = windows.NewLazySystemDLL("winspool.drv")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")

	procEnumPrintersW        = winspool.NewProc("EnumPrintersW")
	procOpenPrinterW         = winspool.NewProc("OpenPrinterW")
	procClosePrinter         = winspool.NewProc("ClosePrinter")
	procStartDocPrinterW     = winspool.NewProc("StartDocPrinterW")
	procEndDocPrinter        = winspool.NewProc("EndDocPrinter")
	procStartPagePrinter     = winspool.NewProc("StartPagePrinter")
	procEndPagePrinter       = winspool.NewProc("EndPagePrinter")
	procWritePrinter         = winspool.NewProc("WritePrinter")
	procGetPrinterW          = winspool.NewProc("GetPrinterW")
	procDeviceCapabilitiesW  = winspool.NewProc("DeviceCapabilitiesW")

	procCreateDCW      = gdi32.NewProc("CreateDCW")
	procDeleteDC       = gdi32.NewProc("DeleteDC")
	procStartDocW      = gdi32.NewProc("StartDocW")
	procEndDoc         = gdi32.NewProc("EndDoc")
	procStartPage      = gdi32.NewProc("StartPage")
	procEndPage        = gdi32.NewProc("EndPage")
	procStretchDIBits  = gdi32.NewProc("StretchDIBits")
	procGetDeviceCaps  = gdi32.NewProc("GetDeviceCaps")
	procAbortDoc       = gdi32.NewProc("AbortDoc")
)

// PRINTER_ENUM 标志
const (
	printerEnumLocal       = 0x02
	printerEnumConnections = 0x04
)

// 打印机状态位（PRINTER_STATUS_*）
const (
	StatusPaused         = 0x00000001
	StatusError          = 0x00000002
	StatusPaperJam       = 0x00000008
	StatusPaperOut       = 0x00000010
	StatusOffline        = 0x00000080
	StatusBusy           = 0x00000200
	StatusPrinting       = 0x00000400
	StatusOutputBinFull  = 0x00000800
	StatusNotAvailable   = 0x00001000
	StatusTonerLow       = 0x00020000
	StatusNoToner        = 0x00040000
	StatusDoorOpen       = 0x00400000
	StatusPowerSave      = 0x01000000
)

// printerInfo2 对应 PRINTER_INFO_2W。
type printerInfo2 struct {
	ServerName          *uint16
	PrinterName         *uint16
	ShareName           *uint16
	PortName            *uint16
	DriverName          *uint16
	Comment             *uint16
	Location            *uint16
	DevMode             uintptr
	SepFile             *uint16
	PrintProcessor      *uint16
	Datatype            *uint16
	Parameters          *uint16
	SecurityDescriptor  uintptr
	Attributes          uint32
	Priority            uint32
	DefaultPriority     uint32
	StartTime           uint32
	UntilTime           uint32
	Status              uint32
	CJobs               uint32
	AveragePPM          uint32
}

// docInfo1 对应 DOC_INFO_1W。
type docInfo1 struct {
	DocName    *uint16
	OutputFile *uint16
	Datatype   *uint16
}

// PrinterInfo 是枚举到的系统打印机信息。
type PrinterInfo struct {
	Name       string
	Driver     string
	Port       string
	Comment    string
	Location   string
	Status     uint32
	Jobs       uint32
	IsDefault  bool
}

// List 枚举本机系统打印机（本地 + 已连接的网络打印机）。
func List() ([]PrinterInfo, error) {
	var needed, returned uint32
	flags := uint32(printerEnumLocal | printerEnumConnections)
	// 第一次调用获取所需缓冲区大小
	procEnumPrintersW.Call(uintptr(flags), 0, 2, 0, 0,
		uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if needed == 0 {
		return nil, nil // 无打印机
	}
	buf := make([]byte, needed)
	r, _, err := procEnumPrintersW.Call(uintptr(flags), 0, 2,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(needed),
		uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if r == 0 {
		return nil, fmt.Errorf("winspool: EnumPrinters 失败: %w", err)
	}
	// 默认打印机名
	defName, _ := defaultPrinterName()

	infos := make([]PrinterInfo, 0, returned)
	stride := unsafe.Sizeof(printerInfo2{})
	for i := uint32(0); i < returned; i++ {
		pi := (*printerInfo2)(unsafe.Pointer(&buf[uintptr(i)*stride]))
		name := windows.UTF16PtrToString(pi.PrinterName)
		infos = append(infos, PrinterInfo{
			Name:      name,
			Driver:    windows.UTF16PtrToString(pi.DriverName),
			Port:      windows.UTF16PtrToString(pi.PortName),
			Comment:   windows.UTF16PtrToString(pi.Comment),
			Location:  windows.UTF16PtrToString(pi.Location),
			Status:    pi.Status,
			Jobs:      pi.CJobs,
			IsDefault: name == defName,
		})
	}
	return infos, nil
}

// defaultPrinterName 通过 GetDefaultPrinterW 获取默认打印机。
func defaultPrinterName() (string, error) {
	proc := winspool.NewProc("GetDefaultPrinterW")
	var size uint32
	proc.Call(0, uintptr(unsafe.Pointer(&size)))
	if size == 0 {
		return "", fmt.Errorf("无默认打印机")
	}
	buf := make([]uint16, size)
	r, _, err := proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return "", err
	}
	return windows.UTF16ToString(buf), nil
}

// openPrinter 打开打印机句柄。
func openPrinter(name string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	var h windows.Handle
	r, _, e := procOpenPrinterW.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&h)), 0)
	if r == 0 {
		return 0, fmt.Errorf("winspool: OpenPrinter(%s) 失败: %w", name, e)
	}
	return h, nil
}

// PrintRAW 通过 Spooler RAW 通道发送原始字节（ESC/POS、ZPL、TSPL、PCL 等）。
// 数据原样送达打印机驱动/端口，不做任何渲染。
func PrintRAW(printerName, docName string, data []byte) error {
	h, err := openPrinter(printerName)
	if err != nil {
		return err
	}
	defer procClosePrinter.Call(uintptr(h))

	doc, _ := windows.UTF16PtrFromString(docName)
	dtype, _ := windows.UTF16PtrFromString("RAW")
	di := docInfo1{DocName: doc, Datatype: dtype}
	r, _, e := procStartDocPrinterW.Call(uintptr(h), 1, uintptr(unsafe.Pointer(&di)))
	if r == 0 {
		return fmt.Errorf("winspool: StartDocPrinter 失败: %w", e)
	}
	defer procEndDocPrinter.Call(uintptr(h))

	if r, _, e := procStartPagePrinter.Call(uintptr(h)); r == 0 {
		return fmt.Errorf("winspool: StartPagePrinter 失败: %w", e)
	}
	var written uint32
	if len(data) > 0 {
		r, _, e = procWritePrinter.Call(uintptr(h), uintptr(unsafe.Pointer(&data[0])),
			uintptr(len(data)), uintptr(unsafe.Pointer(&written)))
		if r == 0 {
			return fmt.Errorf("winspool: WritePrinter 失败: %w", e)
		}
		if int(written) != len(data) {
			return fmt.Errorf("winspool: 写入不完整 %d/%d", written, len(data))
		}
	}
	if r, _, e := procEndPagePrinter.Call(uintptr(h)); r == 0 {
		return fmt.Errorf("winspool: EndPagePrinter 失败: %w", e)
	}
	return nil
}

// docInfoW 对应 GDI DOCINFOW。
type docInfoW struct {
	CbSize     int32
	DocName    *uint16
	OutputFile *uint16
	Datatype   *uint16
	FwType     uint32
}

// bitmapInfoHeader 对应 BITMAPINFOHEADER。
type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// GDI 设备能力索引
const (
	horzRes         = 8  // 可打印区域宽（像素）
	vertRes         = 10 // 可打印区域高（像素）
	logPixelsX      = 88 // DPI X
	logPixelsY      = 90 // DPI Y
	physicalWidth   = 110
	physicalHeight  = 111
	physicalOffsetX = 112
	physicalOffsetY = 113
)

// ImageOptions 控制 GDI 图像打印排版。
type ImageOptions struct {
	// FitPage 为 true 时按可打印区域等比缩放居中；false 按物理尺寸 1:1（DPI 匹配）。
	FitPage bool
}

// PrintImages 通过 GDI 将 RGBA 位图逐页打印（静默，无对话框）。
// 用于 PDF 渲染结果与图片打印。
func PrintImages(printerName, docName string, pages []*image.RGBA, opts ImageOptions) error {
	if len(pages) == 0 {
		return fmt.Errorf("winspool: 无页面")
	}
	namePtr, err := windows.UTF16PtrFromString(printerName)
	if err != nil {
		return err
	}
	driverPtr, _ := windows.UTF16PtrFromString("WINSPOOL")
	// CreateDCW 直接对打印机名建立 GDI 设备上下文
	hdc, _, e := procCreateDCW.Call(uintptr(unsafe.Pointer(driverPtr)),
		uintptr(unsafe.Pointer(namePtr)), 0, 0)
	if hdc == 0 {
		return fmt.Errorf("winspool: CreateDC(%s) 失败: %w", printerName, e)
	}
	defer procDeleteDC.Call(hdc)

	doc, _ := windows.UTF16PtrFromString(docName)
	di := docInfoW{CbSize: int32(unsafe.Sizeof(docInfoW{})), DocName: doc}
	if r, _, e := procStartDocW.Call(hdc, uintptr(unsafe.Pointer(&di))); r <= 0 {
		return fmt.Errorf("winspool: StartDoc 失败: %w", e)
	}

	// 可打印区域与物理页面参数
	printW := getCap(hdc, horzRes)
	printH := getCap(hdc, vertRes)
	offX := getCap(hdc, physicalOffsetX)
	offY := getCap(hdc, physicalOffsetY)

	for i, page := range pages {
		if r, _, e := procStartPage.Call(hdc); r <= 0 {
			procAbortDoc.Call(hdc)
			return fmt.Errorf("winspool: StartPage(%d) 失败: %w", i+1, e)
		}
		if err := drawPage(hdc, page, printW, printH, offX, offY, opts); err != nil {
			procAbortDoc.Call(hdc)
			return fmt.Errorf("winspool: 第 %d 页绘制失败: %w", i+1, err)
		}
		if r, _, e := procEndPage.Call(hdc); r <= 0 {
			procAbortDoc.Call(hdc)
			return fmt.Errorf("winspool: EndPage(%d) 失败: %w", i+1, e)
		}
	}
	if r, _, e := procEndDoc.Call(hdc); r <= 0 {
		return fmt.Errorf("winspool: EndDoc 失败: %w", e)
	}
	return nil
}

func getCap(hdc uintptr, index int32) int32 {
	r, _, _ := procGetDeviceCaps.Call(hdc, uintptr(index))
	return int32(r)
}

// drawPage 将 RGBA 页转换为 32 位 DIB 并 StretchDIBits 到打印机 DC。
func drawPage(hdc uintptr, img *image.RGBA, printW, printH, offX, offY int32, opts ImageOptions) error {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return fmt.Errorf("页面尺寸异常")
	}
	// RGBA -> BGRA（GDI 32 位 DIB 字节序），行序自顶向下（biHeight 为负）
	bgra := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		src := img.Pix[y*img.Stride : y*img.Stride+w*4]
		dst := bgra[y*w*4 : (y+1)*w*4]
		for x := 0; x < w; x++ {
			si := x * 4
			dst[si+0] = src[si+2] // B
			dst[si+1] = src[si+1] // G
			dst[si+2] = src[si+0] // R
			dst[si+3] = 0xFF      // A
		}
	}
	bmi := bitmapInfoHeader{
		Size:      uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		Width:     int32(w),
		Height:    -int32(h), // 负值 = 自顶向下
		Planes:    1,
		BitCount:  32,
		SizeImage: uint32(len(bgra)),
	}

	// 目标区域：默认按可打印区域等比缩放居中
	dstX, dstY, dstW, dstH := offX, offY, printW, printH
	if opts.FitPage && printW > 0 && printH > 0 {
		scale := float64(printW) / float64(w)
		if s := float64(printH) / float64(h); s < scale {
			scale = s
		}
		dstW = int32(float64(w) * scale)
		dstH = int32(float64(h) * scale)
		dstX = offX + (printW-dstW)/2
		dstY = offY + (printH-dstH)/2
	}
	const srccopy = 0x00CC0020
	r, _, e := procStretchDIBits.Call(hdc,
		uintptr(dstX), uintptr(dstY), uintptr(dstW), uintptr(dstH),
		0, 0, uintptr(w), uintptr(h),
		uintptr(unsafe.Pointer(&bgra[0])), uintptr(unsafe.Pointer(&bmi)),
		0 /* DIB_RGB_COLORS */, srccopy)
	if r == 0 {
		return fmt.Errorf("StretchDIBits 失败: %w", e)
	}
	runtime.KeepAlive(bgra)
	return nil
}

// DeviceCapabilities 查询打印机能力（DC_* 索引）。
// 返回字符串数组类能力（如纸张名）。
func DeviceCapabilities(printerName, port string, capability uint16) ([]string, error) {
	name, _ := windows.UTF16PtrFromString(printerName)
	var portPtr *uint16
	if port != "" {
		portPtr, _ = windows.UTF16PtrFromString(port)
	}
	n, _, e := procDeviceCapabilitiesW.Call(uintptr(unsafe.Pointer(name)),
		uintptr(unsafe.Pointer(portPtr)), uintptr(capability), 0, 0)
	if int32(n) < 0 {
		return nil, fmt.Errorf("winspool: DeviceCapabilities 失败: %w", e)
	}
	if n == 0 {
		return nil, nil
	}
	// DC_PAPERNAMES 等返回定长 64 字符条目
	const entrySize = 64
	buf := make([]uint16, n*entrySize)
	r, _, e := procDeviceCapabilitiesW.Call(uintptr(unsafe.Pointer(name)),
		uintptr(unsafe.Pointer(portPtr)), uintptr(capability),
		uintptr(unsafe.Pointer(&buf[0])), 0)
	if int32(r) < 0 {
		return nil, fmt.Errorf("winspool: DeviceCapabilities 读取失败: %w", e)
	}
	out := make([]string, 0, n)
	for i := uintptr(0); i < n; i++ {
		s := windows.UTF16ToString(buf[i*entrySize : (i+1)*entrySize])
		if s != "" {
			out = append(out, s)
		}
	}
	return out, nil
}

// Status 查询打印机状态位与队列任务数（GetPrinter Level 2）。
func Status(printerName string) (status uint32, jobs uint32, err error) {
	h, err := openPrinter(printerName)
	if err != nil {
		return 0, 0, err
	}
	defer procClosePrinter.Call(uintptr(h))
	var needed uint32
	procGetPrinterW.Call(uintptr(h), 2, 0, 0, uintptr(unsafe.Pointer(&needed)))
	if needed == 0 {
		return 0, 0, fmt.Errorf("winspool: GetPrinter 无数据")
	}
	buf := make([]byte, needed)
	r, _, e := procGetPrinterW.Call(uintptr(h), 2, uintptr(unsafe.Pointer(&buf[0])),
		uintptr(needed), uintptr(unsafe.Pointer(&needed)))
	if r == 0 {
		return 0, 0, fmt.Errorf("winspool: GetPrinter 失败: %w", e)
	}
	pi := (*printerInfo2)(unsafe.Pointer(&buf[0]))
	return pi.Status, pi.CJobs, nil
}