package printer

import (
	"fmt"
	"time"

	pdfdoc "github.com/print-agent/print-agent/internal/document/pdf"
)

// TestPagePDF 生成打印测试页（PDF）。
// 内容：标题、打印机信息、时间戳、灰阶与对齐标尺，用于验证排版与边距。
// 使用 ASCII 内容保证任何驱动可渲染；打印机名仅取 ID（避免非 Latin 字符问题）。
func TestPagePDF(p *Printer) ([]byte, error) {
	text := fmt.Sprintf(`Print Agent - Test Page
========================================
Printer ID : %s
Driver     : %s
Time       : %s
========================================

If you can read this, the print pipeline works.

Alignment ruler (each mark = 10 chars):
|----+----|----+----|----+----|----+----|
0         1         2         3         4

Grayscale check:
########## 100%%
#######    70%%
#####      50%%
###        30%%
#          10%%

Margin check: this line should start at the left
printable margin. The page border must not be cut.

-- End of test page --
`, p.ID, p.Driver, time.Now().Format(time.RFC3339))
	return pdfdoc.TextToPDF(text)
}
