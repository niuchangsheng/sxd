package protocol

import (
	"bytes"
	"compress/zlib"
	"testing"
)

// TestReadAllLimitedRejectsOversizedOutput 验证解压输出超过上限时安全拒绝，
// 防止 zlib 压缩炸弹把进程内存打满。
func TestReadAllLimitedRejectsOversizedOutput(t *testing.T) {
	src := bytes.Repeat([]byte("a"), 4096)
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write(src); err != nil {
		t.Fatalf("compress: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close compressor: %v", err)
	}

	r, err := zlib.NewReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("zlib reader: %v", err)
	}
	defer r.Close()

	if _, ok := readAllLimited(r, 1024); ok {
		t.Fatal("解压输出 4096 字节超过 1024 上限时应返回 ok=false")
	}
}

// TestReadAllLimitedAcceptsWithinLimit 验证上限内的数据正常返回且完整。
func TestReadAllLimitedAcceptsWithinLimit(t *testing.T) {
	src := bytes.Repeat([]byte("b"), 2048)
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write(src); err != nil {
		t.Fatalf("compress: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close compressor: %v", err)
	}

	r, err := zlib.NewReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("zlib reader: %v", err)
	}
	defer r.Close()

	got, ok := readAllLimited(r, 4096)
	if !ok {
		t.Fatal("上限内的解压输出不应被拒绝")
	}
	if !bytes.Equal(got, src) {
		t.Fatalf("解压结果长度 %d, want %d", len(got), len(src))
	}
}

// TestDecompressIfNeededFallsBackOnInvalidStream 验证 0x78 误判/损坏流仍降级为原始字节。
func TestDecompressIfNeededFallsBackOnInvalidStream(t *testing.T) {
	raw := []byte{ZlibMagicByte, 0x01, 0x02, 0x03}
	got, err := DecompressIfNeeded(raw)
	if err != nil {
		t.Fatalf("DecompressIfNeeded: %v", err)
	}
	if !bytes.Equal(got, raw) {
		t.Fatalf("损坏 zlib 流应降级为原始字节, got %x", got)
	}
}
