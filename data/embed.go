// Package gamedata 内嵌只读静态游戏字典与题库资产 (约 2.7 MB)，
// 供桌面端 (macOS / Windows) 与移动端 (Android) 首次启动自动释放至应用私有目录。
package gamedata

import "embed"

// FS 包含编译期内嵌的全部静态只读资产。
//
//go:embed gamedata.db answers.txt monkeyanswer.ini scra.ini
var FS embed.FS

// AssetNames 列出全部内嵌静态资产文件名。
var AssetNames = []string{
	"gamedata.db",
	"answers.txt",
	"monkeyanswer.ini",
	"scra.ini",
}
