// Package webui 导出内嵌的统一跨端控制台 SPA 静态文件系统，供桌面端 (Wails) 等独立模块直接复用。
package webui

import (
	"io/fs"

	"sxd-pie-ng/internal/web"
)

// StaticFS 返回去除了 static/ 前缀的嵌入式 SPA 文件系统。
func StaticFS() (fs.FS, error) {
	return web.StaticFS()
}
