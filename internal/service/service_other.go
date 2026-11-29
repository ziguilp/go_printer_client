//go:build !windows && !darwin && !linux

package service

import "context"

// 其他平台占位：核心程序仍可前台运行。
func Install() error                                         { return ErrUnsupported }
func Uninstall() error                                       { return ErrUnsupported }
func Start() error                                           { return ErrUnsupported }
func Stop() error                                            { return ErrUnsupported }
func Status() (string, error)                                { return "unsupported", nil }
func SetAutoStart(bool) error                                { return ErrUnsupported }
func RunIfService(func(context.Context) error) (bool, error) { return false, nil }
