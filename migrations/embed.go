// Package migrations 内嵌数据库迁移脚本，供 storage 层按序应用。
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
