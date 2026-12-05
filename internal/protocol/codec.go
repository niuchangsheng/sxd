// Package protocol 提供神仙道客户端与服务器之间的二进制协议序列化、反序列化、大端序编解码与透明 zlib 流解压缩引擎。
//
// @author Ateng
// @since 2026-10-08
package protocol

import (
	"bytes"
	"compress/zlib"
	"io"
)

// maxDecompressedSize 单包解压后的最大字节数。
//
// 与 MaxPayloadSize 保持一致：压缩帧本身受 16MB 上限约束，但 zlib 的压缩比
// 可以达到数百倍，若不限制输出，一个 16MB 的压缩炸弹即可耗尽进程内存。
const maxDecompressedSize = int64(MaxPayloadSize)

// readAllLimited 读取 r 直到 EOF，但最多接受 limit 字节。
// 超过上限时返回 ok=false，调用方按「解压失败」降级处理。
func readAllLimited(r io.Reader, limit int64) ([]byte, bool) {
	if limit < 0 {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, false
	}
	if int64(len(data)) > limit {
		return nil, false
	}
	return data, true
}

// ZlibMagicByte zlib 标准头部压缩方法与标志字节 (CMF，通常为 0x78)
const ZlibMagicByte byte = 0x78

// Compress 将载荷数据通过 zlib 算法压缩。
func Compress(src []byte) ([]byte, error) {
	if len(src) == 0 {
		return []byte{}, nil
	}

	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write(src); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// DecompressIfNeeded 动态嗅探载荷首字节是否为 0x78 魔数。
// 若命中魔数，则执行流式 zlib 解压缩；若解压缩因损坏或误判失败，则具备自愈能力（Fallback 返回原切片）。
func DecompressIfNeeded(src []byte) ([]byte, error) {
	if len(src) == 0 {
		return []byte{}, nil
	}

	// 嗅探首字节是否为 0x78
	if src[0] != ZlibMagicByte {
		// 未压缩，直接原样透传
		dst := make([]byte, len(src))
		copy(dst, src)
		return dst, nil
	}

	// 尝试 zlib 解压
	r, err := zlib.NewReader(bytes.NewReader(src))
	if err != nil {
		// 首字节为 0x78 但非合法 zlib 头，自愈降级为未压缩原始数据
		dst := make([]byte, len(src))
		copy(dst, src)
		return dst, nil
	}
	defer r.Close()

	decompressed, ok := readAllLimited(r, maxDecompressedSize)
	if !ok {
		// 流式解压中途校验失败、中断或输出超过上限（压缩炸弹），
		// 自愈降级为未压缩原始数据。
		dst := make([]byte, len(src))
		copy(dst, src)
		return dst, nil
	}

	return decompressed, nil
}

// DecompressWholePacketIfNeeded 检查 body 数据是否首字节为 0x78 (整包压缩)。
// 若是并且成功解压，返回解压后的完整字节切片与 true；否则返回 nil 与 false。
func DecompressWholePacketIfNeeded(body []byte) ([]byte, bool) {
	if len(body) < 2 || body[0] != ZlibMagicByte {
		return nil, false
	}
	r, err := zlib.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, false
	}
	defer r.Close()

	decompressed, ok := readAllLimited(r, maxDecompressedSize)
	if !ok || len(decompressed) < 2 {
		return nil, false
	}
	return decompressed, true
}
