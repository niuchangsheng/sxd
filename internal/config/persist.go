package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// UpdateAccountCookieInFile 按 YAML AST 精准更新指定账号的 cookie 字段，
// 保留原文件注释、键顺序与 server_overrides 等所有其余内容，并以 0600 原子落盘。
func UpdateAccountCookieInFile(path string, accountIndex int, cookie string) error {
	if accountIndex < 0 {
		return fmt.Errorf("config: invalid account index %d", accountIndex)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("config: read %s: %w", path, err)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("config: parse yaml %s: %w", path, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("config: unexpected yaml root in %s", path)
	}

	root := doc.Content[0]
	accountsNode := findMappingValue(root, "accounts")
	if accountsNode == nil || accountsNode.Kind != yaml.SequenceNode {
		return fmt.Errorf("config: accounts sequence not found in %s", path)
	}
	if accountIndex >= len(accountsNode.Content) {
		return fmt.Errorf("config: account index %d out of range (total %d)", accountIndex, len(accountsNode.Content))
	}

	accNode := accountsNode.Content[accountIndex]
	if accNode.Kind != yaml.MappingNode {
		return fmt.Errorf("config: account[%d] is not a mapping", accountIndex)
	}

	setMappingScalar(accNode, "cookie", cookie)

	out, err := encodeYAMLNode(&doc)
	if err != nil {
		return fmt.Errorf("config: encode yaml: %w", err)
	}
	// 落盘前做一次全量配置校验，防止写出不可解析文件。
	if _, err := LoadBytes(out); err != nil {
		return fmt.Errorf("config: updated yaml failed validation: %w", err)
	}
	return writeFileAtomic(path, out, 0o600)
}

// UpdateRoutineToggleInFile 持久化更新指定区服（或全局，serverID 为空时）某玩法的开关。
func UpdateRoutineToggleInFile(path, serverID, routineID string, enabled bool) error {
	if strings.TrimSpace(routineID) == "" {
		return fmt.Errorf("config: routineID is empty")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("config: read %s: %w", path, err)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("config: parse yaml %s: %w", path, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("config: unexpected yaml root in %s", path)
	}

	root := doc.Content[0]
	schedNode := ensureMappingValue(root, "scheduler")
	targetSched := schedNode
	if strings.TrimSpace(serverID) != "" {
		overridesNode := ensureMappingValue(schedNode, "server_overrides")
		targetSched = ensureMappingValue(overridesNode, serverID)
	}
	routinesNode := ensureMappingValue(targetSched, "routines")
	valStr := "false"
	if enabled {
		valStr = "true"
	}
	setMappingBool(routinesNode, routineID, valStr)

	out, err := encodeYAMLNode(&doc)
	if err != nil {
		return fmt.Errorf("config: encode yaml: %w", err)
	}
	if _, err := LoadBytes(out); err != nil {
		return fmt.Errorf("config: updated yaml failed validation: %w", err)
	}
	return writeFileAtomic(path, out, 0o600)
}

// SaveRawYAMLAtomic 校验原始 YAML 合法性后原子写入目标配置文件（权限 0600）。
func SaveRawYAMLAtomic(path string, raw []byte) error {
	if _, err := LoadBytes(raw); err != nil {
		return err
	}
	return writeFileAtomic(path, raw, 0o600)
}

func ensureMappingValue(m *yaml.Node, key string) *yaml.Node {
	if existing := findMappingValue(m, key); existing != nil && existing.Kind == yaml.MappingNode {
		return existing
	}
	kNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	vNode := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	m.Content = append(m.Content, kNode, vNode)
	return vNode
}

func setMappingScalar(m *yaml.Node, key, val string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1].Kind = yaml.ScalarNode
			m.Content[i+1].Tag = "!!str"
			m.Content[i+1].Value = val
			m.Content[i+1].Style = yaml.DoubleQuotedStyle
			return
		}
	}
	kNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	vNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: val, Style: yaml.DoubleQuotedStyle}
	m.Content = append(m.Content, kNode, vNode)
}

func setMappingBool(m *yaml.Node, key, valStr string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1].Kind = yaml.ScalarNode
			m.Content[i+1].Tag = "!!bool"
			m.Content[i+1].Value = valStr
			m.Content[i+1].Style = 0
			return
		}
	}
	kNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	vNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: valStr}
	m.Content = append(m.Content, kNode, vNode)
}

func encodeYAMLNode(doc *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		_ = enc.Close()
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeFileAtomic(dst string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(dst)
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".sxd-cfg-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
