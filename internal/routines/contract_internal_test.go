package routines

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestRoutinesDoNotBypassControlPlane 是「共享会话能力边界」的静态契约：
// 业务例程不得直接申请跨服凭据 (96/0)、不得绕过控制面打开跨服会话、
// 不得直接操作原始连接或主动拆链。
//
// 允许的控制面：
//   - internal/client 内部的 EnsureCrossSessionAlive / FetchCrossServerCredentials；
//   - 唯一例外：internal/routines/system/cross_keepalive.go 调 EnsureCrossSessionAlive。
func TestRoutinesDoNotBypassControlPlane(t *testing.T) {
	forbidden := map[string]string{
		"FetchCrossServerCredentials":       "业务例程不得直接申请 96/0；请用 OpenCrossServerSession(WithTimeout)",
		"ActionIDStcLoginGetInfo":           "业务例程不得直接构造 96/0 控制面请求",
		"OpenCrossServerSessionWithInfo":    "业务例程不得绕过控制面打开跨服会话；请用 OpenCrossServerSession(WithTimeout)",
		"SendRaw":                           "业务例程不得直接写原始字节",
		"SendVerbatim":                      "业务例程不得绕过 tmpBuff 尾链原样写包（ADR-0016）",
		"ReconnectNow":                      "业务例程不得直接拆链；请通过上下文治理器",
		"SetLastActionID":                   "业务例程严禁手动篡改/回退 tmpBuff 尾链（ADR-0016）",
		"MarkDirty":                         "业务例程严禁手动标记尾链脏位（ADR-0016）",
		"BuildPlayerHeartbeatPacket":        "业务例程严禁手动发送 0/75 心跳，保活由会话层 0/22 维护（ADR-0016）",
		"ActionIDPlayerHeartbeat":           "业务例程严禁构造或发送 0/75（ADR-0016）",
		"ActionHeartbeat":                   "业务例程严禁构造或发送 0/75（ADR-0016）",
		"EnterTownWithAnchor":               "业务例程严禁注入过期显式锚点进城，统一使用 EnterTown/ReturnToTown（ADR-0016）",
		"PrevActExplicit":                   "生产例程严禁构造过期显式尾链锚点；显式尾链仅限单测与探针（ADR-0016）",
		"NewPacketWithExplicitPrevAct":      "生产例程严禁构造过期显式尾链锚点（ADR-0016）",
		"NewPacketWithExplicitPrevActTail":  "生产例程严禁构造过期显式尾链锚点（ADR-0016）",
	}
	allowByFile := map[string]map[string]bool{
		"system/cross_keepalive.go": {"EnsureCrossSessionAlive": true},
	}

	var violations []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") || d.Name() == "data" {
				return filepath.SkipDir
			}
			return nil
		}
		rel := filepath.ToSlash(path)
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		allowed := allowByFile[rel]
		ast.Inspect(f, func(n ast.Node) bool {
			name := ""
			switch x := n.(type) {
			case *ast.SelectorExpr:
				name = x.Sel.Name
			case *ast.Ident:
				name = x.Name
			}
			if name == "" {
				return true
			}
			if reason, bad := forbidden[name]; bad {
				if allowed != nil && allowed[name] {
					return true
				}
				pos := fset.Position(n.Pos())
				violations = append(violations, formatViolation(rel, pos.Line, name, reason))
				return true
			}
			if name == "EnsureCrossSessionAlive" && (allowed == nil || !allowed[name]) {
				pos := fset.Position(n.Pos())
				violations = append(violations, formatViolation(rel, pos.Line, name,
					"仅允许 system/cross_keepalive.go 调用常驻跨服保活"))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("扫描例程失败: %v", err)
	}
	if len(violations) > 0 {
		t.Fatalf("发现绕过控制面的业务例程（共享会话可能被单个玩法污染）：\n  %s",
			strings.Join(violations, "\n  "))
	}
}

func formatViolation(file string, line int, name, reason string) string {
	return file + ":" + strconv.Itoa(line) + " " + name + " — " + reason
}

// TestRoutinesNoProactiveShortWindowRebuild 是 ADR-0016「禁止重型玩法按 30s 短窗口主动拆链」的静态门禁：
// 业务例程调用 EnsureFreshConnection(ctx, maxAge) 时，第二参数仅允许为 0（受 90s 合并窗口保护的
// 异常强制兜底）或 client.HealthySessionAge（超窗老会话的 Layer-3 兜底），严禁传入 10s/30s/60s 等
// 短窗口时长常量。
func TestRoutinesNoProactiveShortWindowRebuild(t *testing.T) {
	var violations []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") || d.Name() == "data" {
				return filepath.SkipDir
			}
			return nil
		}
		rel := filepath.ToSlash(path)
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 2 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "EnsureFreshConnection" {
				return true
			}
			if !isAllowedRebuildMaxAgeArg(call.Args[1]) {
				pos := fset.Position(call.Pos())
				violations = append(violations, formatViolation(rel, pos.Line, "EnsureFreshConnection",
					"第二参数仅允许为 0 或 client.HealthySessionAge，严禁传入短窗口主动拆链时长（ADR-0016）"))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("扫描例程失败: %v", err)
	}
	if len(violations) > 0 {
		t.Fatalf("发现违规的短窗口主动重建调用：\n  %s", strings.Join(violations, "\n  "))
	}
}

func isAllowedRebuildMaxAgeArg(expr ast.Expr) bool {
	if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.INT && lit.Value == "0" {
		return true
	}
	if sel, ok := expr.(*ast.SelectorExpr); ok && sel.Sel.Name == "HealthySessionAge" {
		return true
	}
	return false
}
