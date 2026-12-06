// Command gen-icon 生成 Print Agent 品牌图标（现代扁平风格，程序化矢量渲染）。
//
// 设计：蓝色圆角方块 + 白色打印机（进纸/机身/出纸）+ 右上角 Wi-Fi 信号弧，
// 体现「局域网无线打印代理」定位。同一几何定义输出全部尺寸，保证一致性：
//   - web/public/          favicon 16/32、apple-touch-icon 180、favicon.ico
//   - cmd/print-agent-manager/icons/  托盘彩色 32/64 + macOS 单色模板 32/64
//   - docs/brand/          主视觉 1024/512
//
// 运行：go run ./scripts/gen-icon
package main

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

const (
	canvas = 1024.0 // 设计坐标系
	ss     = 4      // 超采样倍率（抗锯齿）
)

var (
	bgRGB    = [3]float64{0x29, 0xAB, 0xE2} // 天蓝
	whiteRGB = [3]float64{255, 255, 255}
	blackRGB = [3]float64{0, 0, 0}
)

// rrect 圆角矩形（中心+半宽半高+圆角半径）。
type rrect struct{ cx, cy, hw, hh, r float64 }

func (r rrect) inside(x, y float64) bool {
	qx := math.Abs(x-r.cx) - (r.hw - r.r)
	qy := math.Abs(y-r.cy) - (r.hh - r.r)
	d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r.r
	return d <= 0
}

type circle struct{ cx, cy, r float64 }

func (c circle) inside(x, y float64) bool {
	return math.Hypot(x-c.cx, y-c.cy) <= c.r
}

// 几何定义（与 web/public/favicon.svg 保持一致）
var (
	bg      = rrect{512, 512, 512, 512, 230}
	topTray = rrect{512, 335, 200, 85, 24}  // 顶部进纸
	body    = rrect{512, 534, 300, 146, 56} // 机身
	paper   = rrect{512, 689, 196, 111, 20} // 出纸
	slot    = rrect{512, 578, 228, 12, 12}  // 出纸口（镂空）
	line1   = rrect{512, 646, 156, 12, 12}  // 纸张文字线 1
	line2   = rrect{472, 706, 116, 12, 12}  // 纸张文字线 2
	led     = circle{742, 452, 24}          // 指示灯（镂空）
	wifiDot = circle{790, 330, 27}          // Wi-Fi 信号源点
)

// Wi-Fi 弧：中心 (790,330)，半径 76/136/196，线宽 40，角度 -80°..-15°（右上扇区）。
const (
	wifiCX, wifiCY = 790.0, 330.0
	wifiStroke     = 40.0
	wifiA0, wifiA1 = -80.0 * math.Pi / 180, -15.0 * math.Pi / 180
)

var wifiRadii = []float64{76, 136, 196}

func wifiInside(x, y float64) bool {
	vx, vy := x-wifiCX, y-wifiCY
	r := math.Hypot(vx, vy)
	a := math.Atan2(vy, vx)
	half := wifiStroke / 2
	for _, R := range wifiRadii {
		if a >= wifiA0 && a <= wifiA1 && math.Abs(r-R) <= half {
			return true
		}
		// 圆头端帽
		for _, ae := range []float64{wifiA0, wifiA1} {
			ex, ey := wifiCX+R*math.Cos(ae), wifiCY+R*math.Sin(ae)
			if math.Hypot(x-ex, y-ey) <= half {
				return true
			}
		}
	}
	return false
}

// classify 返回像素类别：0=背景外（透明）1=蓝底 2=白色图形 3=镂空。
func classify(x, y float64) int {
	if !bg.inside(x, y) {
		return 0
	}
	if slot.inside(x, y) || line1.inside(x, y) || line2.inside(x, y) || led.inside(x, y) {
		return 3
	}
	if topTray.inside(x, y) || body.inside(x, y) || paper.inside(x, y) || wifiDot.inside(x, y) || wifiInside(x, y) {
		return 2
	}
	return 1
}

// render 渲染 size×size 图标。template=true 输出 macOS 模板图标（黑色+透明）。
func render(size int, template bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	scale := canvas / float64(size*ss)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var sr, sg, sb, sa float64 // 预乘累加
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px*ss+sx) + 0.5) * scale
					y := (float64(py*ss+sy) + 0.5) * scale
					c := classify(x, y)
					var rgb [3]float64
					var a float64
					switch {
					case template && c == 2:
						rgb, a = blackRGB, 255
					case template:
						rgb, a = blackRGB, 0
					case c == 0:
						rgb, a = blackRGB, 0
					case c == 2:
						rgb, a = whiteRGB, 255
					default: // 1 蓝底 / 3 镂空（露出蓝底）
						rgb, a = bgRGB, 255
					}
					sr += rgb[0] * a / 255
					sg += rgb[1] * a / 255
					sb += rgb[2] * a / 255
					sa += a
				}
			}
			n := float64(ss * ss)
			a := sa / n
			i := img.PixOffset(px, py)
			if a > 0 {
				img.Pix[i+0] = uint8(math.Round(sr / n / (a / 255)))
				img.Pix[i+1] = uint8(math.Round(sg / n / (a / 255)))
				img.Pix[i+2] = uint8(math.Round(sb / n / (a / 255)))
			}
			img.Pix[i+3] = uint8(math.Round(a))
		}
	}
	return img
}

func savePNG(path string, img image.Image) {
	must(os.MkdirAll(filepath.Dir(path), 0o755))
	var buf bytes.Buffer
	must(png.Encode(&buf, img))
	must(os.WriteFile(path, buf.Bytes(), 0o644))
}

func pngBytes(img image.Image) []byte {
	var buf bytes.Buffer
	must(png.Encode(&buf, img))
	return buf.Bytes()
}

// writeICO 生成含 16/32 两尺寸的 favicon.ico（PNG 压缩条目，Vista+/现代浏览器支持）。
func writeICO(path string, entries [][]byte, sizes []int) {
	var buf bytes.Buffer
	buf.Write([]byte{0, 0, 1, 0, byte(len(entries)), 0})
	offset := 6 + 16*len(entries)
	for i, data := range entries {
		s := sizes[i]
		buf.Write([]byte{byte(s), byte(s), 0, 0, 1, 0, 32, 0})
		buf.Write([]byte{byte(len(data)), byte(len(data) >> 8), byte(len(data) >> 16), byte(len(data) >> 24)})
		buf.Write([]byte{byte(offset), byte(offset >> 8), byte(offset >> 16), byte(offset >> 24)})
		offset += len(data)
	}
	for _, data := range entries {
		buf.Write(data)
	}
	must(os.MkdirAll(filepath.Dir(path), 0o755))
	must(os.WriteFile(path, buf.Bytes(), 0o644))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	// favicon 系列
	f16 := render(16, false)
	f32 := render(32, false)
	savePNG("web/public/favicon-16.png", f16)
	savePNG("web/public/favicon-32.png", f32)
	savePNG("web/public/apple-touch-icon.png", render(180, false))
	writeICO("web/public/favicon.ico", [][]byte{pngBytes(f16), pngBytes(f32)}, []int{16, 32})

	// 托盘图标：彩色（Windows/Linux）+ 单色模板（macOS 自动适配明暗）
	savePNG("cmd/print-agent-manager/icons/tray-color-32.png", f32)
	savePNG("cmd/print-agent-manager/icons/tray-color-64.png", render(64, false))
	savePNG("cmd/print-agent-manager/icons/tray-template-32.png", render(32, true))
	savePNG("cmd/print-agent-manager/icons/tray-template-64.png", render(64, true))

	// 品牌主视觉
	savePNG("docs/brand/icon-1024.png", render(1024, false))
	savePNG("docs/brand/icon-512.png", render(512, false))

	// macOS icns 素材（iconutil -c icns 生成 App 图标）
	iconset := "docs/brand/icon.iconset"
	for _, s := range []struct {
		size int
		name string
	}{
		{16, "icon_16x16.png"}, {32, "icon_16x16@2x.png"},
		{32, "icon_32x32.png"}, {64, "icon_32x32@2x.png"},
		{128, "icon_128x128.png"}, {256, "icon_128x128@2x.png"},
		{256, "icon_256x256.png"}, {512, "icon_256x256@2x.png"},
		{512, "icon_512x512.png"}, {1024, "icon_512x512@2x.png"},
	} {
		savePNG(filepath.Join(iconset, s.name), render(s.size, false))
	}
}
