package protocol_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
	"testing"
)

// TestAllPrevActBuildersDeclareMode 静态校验：所有接收 prevAct 参数的 Builder
// 必须显式声明尾链语义（发送时填充 auto / 调用方显式 explicit），不得继续
// 停留在隐式 PrevActNone。
//
// 校验会沿同包调用链解析委托（如 BuildCaravanSearchPacket → BuildCaravanGetListPacket、
// email/rollcake 系列 → newPrevActPacket），因此叶子 Builder/helper 声明模式即可。
func TestAllPrevActBuildersDeclareMode(t *testing.T) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}

	allFuncs := make(map[string]*ast.FuncDecl)
	funcs := make(map[string]*ast.FuncDecl)
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			allFuncs[fn.Name.Name] = fn
			if hasPrevActParam(fn) {
				funcs[fn.Name.Name] = fn
			}
		}
	}
	if len(funcs) == 0 {
		t.Fatal("未扫描到任何 prevAct Builder")
	}

	mode := make(map[string]string)
	var resolve func(name string, depth int) string
	resolve = func(name string, depth int) string {
		if m, ok := mode[name]; ok {
			return m
		}
		fn := allFuncs[name]
		if fn == nil || depth > 8 {
			return ""
		}
		m := explicitMode(fn.Body)
		if m == "" {
			// 沿同包调用链解析委托 Builder/helper。
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				id, ok := call.Fun.(*ast.Ident)
				if !ok {
					return true
				}
				if m == "" {
					m = resolve(id.Name, depth+1)
				}
				return true
			})
		}
		mode[name] = m
		return m
	}

	var unresolved []string
	for name := range funcs {
		if resolve(name, 0) == "" {
			unresolved = append(unresolved, name)
		}
	}
	sort.Strings(unresolved)
	if len(unresolved) > 0 {
		t.Fatalf("以下接收 prevAct 的 Builder 未显式声明尾链模式（应使用 NewPacketWithAutoPrevActTail 或 NewPacketWithExplicitPrevActTail）：\n  %s",
			strings.Join(unresolved, "\n  "))
	}
}

func hasPrevActParam(fn *ast.FuncDecl) bool {
	if fn.Type.Params == nil {
		return false
	}
	for _, field := range fn.Type.Params.List {
		for _, name := range field.Names {
			switch name.Name {
			case "prevAct", "prevAction", "prevActionID":
				return true
			}
		}
	}
	return false
}

// TestNoManualPrevActTailWithPrevActNone 是 ADR-0016「协议构造器防 8B 双尾」的静态门禁：
// 扫描 internal/protocol 下全部非测试 Build* 函数，若函数体手工向 Writer 写入了
// PrevAct / prevAct / prevActionID（4 字节尾链占位），却直接返回 NewPacket(...)（即
// 隐式 PrevActNone），发送层在严格 tmpBuff 模式下会再追加 4 字节造成 8B 双尾毒丸。
// 所有含 4B 尾链占位的构造器必须显式使用 NewPacketWithAutoPrevActTail（或置位
// HasPrevAct / PrevActFromLastSent / PrevActExplicit）。
func TestNoManualPrevActTailWithPrevActNone(t *testing.T) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}

	var violations []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Build") {
				continue
			}
			if !writesPrevActField(fn.Body) {
				continue
			}
			if explicitMode(fn.Body) != "" {
				continue
			}
			// 若只委托给了其他函数而未直接调用 NewPacket，放行由被调函数自身受检。
			if !callsIdent(fn.Body, "NewPacket") {
				continue
			}
			pos := fset.Position(fn.Pos())
			violations = append(violations, name+":"+pos.String()+" "+fn.Name.Name)
		}
	}
	sort.Strings(violations)
	if len(violations) > 0 {
		t.Fatalf("以下协议构造器手工写入了 4B PrevAct 占位却返回隐式 PrevActNone（将触发 8B 双尾污染，见 ADR-0016）：\n  %s",
			strings.Join(violations, "\n  "))
	}
}

func writesPrevActField(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || (sel.Sel.Name != "WriteUint32" && sel.Sel.Name != "WriteInt32") {
			return true
		}
		ast.Inspect(call.Args[0], func(an ast.Node) bool {
			if id, ok := an.(*ast.Ident); ok {
				lower := strings.ToLower(id.Name)
				if lower == "prevact" || lower == "prevaction" || lower == "prevactionid" {
					found = true
					return false
				}
			}
			return true
		})
		return true
	})
	return found
}

func callsIdent(body *ast.BlockStmt, target string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == target {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// explicitMode 返回函数体内声明的尾链模式（"auto"/"explicit"），未声明返回空串。
func explicitMode(body *ast.BlockStmt) string {
	mode := ""
	isAutoName := func(s string) bool {
		return s == "NewPacketWithAutoPrevAct" || s == "NewPacketWithAutoPrevActTail"
	}
	isExplicitName := func(s string) bool {
		return s == "NewPacketWithExplicitPrevAct" || s == "NewPacketWithExplicitPrevActTail"
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok {
				if isAutoName(id.Name) {
					mode = "auto"
				}
				if isExplicitName(id.Name) {
					mode = "explicit"
				}
			}
		case *ast.Ident:
			if x.Name == "PrevActAutoBusiness" || x.Name == "PrevActFromLastSent" {
				mode = "auto"
			}
			if x.Name == "PrevActExplicit" {
				mode = "explicit"
			}
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				if sel, ok := lhs.(*ast.SelectorExpr); ok {
					if sel.Sel.Name == "HasPrevAct" || sel.Sel.Name == "PrevActFromLastSent" {
						mode = "auto"
					}
					if sel.Sel.Name == "PrevActMode" {
						mode = "declared"
					}
				}
			}
		case *ast.KeyValueExpr:
			if key, ok := x.Key.(*ast.Ident); ok {
				if key.Name == "HasPrevAct" || key.Name == "PrevActFromLastSent" {
					mode = "auto"
				}
				if key.Name == "PrevActMode" {
					mode = "declared"
				}
			}
		}
		return true
	})
	if mode == "declared" {
		// PrevActMode 字段的具体值由上面的 Ident 分支区分 auto/explicit；
		// 若只有字段名而没有可识别常量，视为未声明，避免误放行。
		return ""
	}
	return mode
}
