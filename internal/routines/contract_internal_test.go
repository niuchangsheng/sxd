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
		"FetchCrossServerCredentials":    "业务例程不得直接申请 96/0；请用 OpenCrossServerSession(WithTimeout)",
		"ActionIDStcLoginGetInfo":        "业务例程不得直接构造 96/0 控制面请求",
		"OpenCrossServerSessionWithInfo": "业务例程不得绕过控制面打开跨服会话；请用 OpenCrossServerSession(WithTimeout)",
		"SendRaw":                        "业务例程不得直接写原始字节",
		"ReconnectNow":                   "业务例程不得直接拆链；请通过上下文治理器",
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
