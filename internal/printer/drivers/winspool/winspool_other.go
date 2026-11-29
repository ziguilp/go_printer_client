//go:build !windows

// 非 Windows 平台占位：winspool 驱动仅在 Windows 构建中注册。
// 保留包路径以便跨平台代码引用与文档生成。
package winspool
