// Package client 提供神仙道客户端网络会话、跨服登录与业务协议调用能力。
//
// 本文件集中管理单条 TCP 连接上的 PrevAct (tmpBuff) 尾链状态机与收包诊断缓冲，
// 严格对齐官方 Main.swf (com:DataBase.netCall + com.haloer.data:ClientSocket.sendData)。
package client

import (
	"encoding/binary"
	"sync"
	"sync/atomic"

	"sxd-pie-ng/internal/protocol"
)

// PrevActChain 管理单条 TCP 连接内的发送尾链 (tmpBuff / PrevAct) 状态与诊断环形缓冲。
//
// 官方 Main.swf 基准不变量（2026-12-06 反汇编 com:DataBase.netCall + 线上实测验证）：
//   - 每条新建 TCP 连接初始 hasSent=false（等价于 AS3 tmpBuff.length == 0），
//     首包（如主服 0/0、跨服 94/0、圣域 293/0、聊天室 336/12、宗门 575/2）不附加任何尾链；
//   - 首包发出后 hasSent=true、lastSent=首包 ActionID（即便是 0/0=0x00000000 也是有效 4 字节尾链）；
//   - 之后本连接上发出的每一条 C2S 封包（无例外，含 96/0、0/22、0/6、293/1 及原 PrevActNone 封包）
//     都必须在载荷末尾携带恰好 4 字节的上一条已发送 ActionID (lastSent)，并在写入成功后立即把
//     lastSent 推进为本次封包的 ActionID；
//   - 服务端在收到任意带尾链校验失败或缺失尾链的封包后，会对整条 TCP 连接永久置位污染锁存，
//     导致后续所有带参/敏感请求被静默丢弃（不可在同连接上通过重同步恢复）；
//   - 即使某条请求因功能未开放或无回包而超时，服务端同样已经把期望尾链推进到该请求的 ActionID；
//     因此超时绝不能回退到 lastAck，也不得用 lastRx（可能为服务端推送）改写尾链！
//   - 仅保留 PrevActExplicit 给显式测试与诊断探针（业务生产代码不得使用过期显式锚点）。
type PrevActChain struct {
	heartbeatActionID uint32

	hasSent      atomic.Bool
	lastSent     atomic.Uint32
	lastBusiness atomic.Uint32
	lastAck      atomic.Uint32
	lastRx       atomic.Uint32
	chainDirty   atomic.Bool

	recentMu sync.Mutex
	recentRx [32]uint32
	recentN  int
}

// NewPrevActChain 构造新的 PrevAct 尾链状态机。
func NewPrevActChain(heartbeatActionID uint32) *PrevActChain {
	if heartbeatActionID == 0 {
		heartbeatActionID = protocol.ActionIDPlayerServerTime
	}
	return &PrevActChain{
		heartbeatActionID: heartbeatActionID,
	}
}

// Reset 在建立新 TCP 连接时清空旧连接的尾链状态（等价于 Main.swf 重置 tmpBuff.clear()）。
func (c *PrevActChain) Reset() {
	c.hasSent.Store(false)
	c.lastSent.Store(0)
	c.lastBusiness.Store(0)
	c.lastRx.Store(0)
	c.lastAck.Store(0)
	c.chainDirty.Store(false)
}

// RecordSent 记录已成功写入线路的封包动作号，严格单调推进 tmpBuff=lastSent。
// 与官方 Main.swf ClientSocket.sendData 一致：本连接发出的每一个封包都会推进服务端期望尾链。
func (c *PrevActChain) RecordSent(actionID uint32) {
	c.hasSent.Store(true)
	c.lastSent.Store(actionID)
	c.lastBusiness.Store(actionID)
}

// RecordSentUnstamped 记录未通过常规尾链写入的原始/压缩帧动作号。
// 只推进 lastSent 供空闲判断使用，不推进 lastBusiness。
func (c *PrevActChain) RecordSentUnstamped(actionID uint32) {
	c.lastSent.Store(actionID)
}

// RecordRx 记录从网关读取到的任意封包动作号（含推送、回包），仅供诊断观测。
// 绝不参与发送尾链计算（官方 parseSocketData 从不修改 tmpBuff）。
func (c *PrevActChain) RecordRx(actionID uint32) {
	c.lastRx.Store(actionID)
	c.recentMu.Lock()
	c.recentRx[c.recentN%len(c.recentRx)] = actionID
	c.recentN++
	c.recentMu.Unlock()
}

// RecordAck 记录已匹配到等待者 (pendingCalls) 的回包动作号（仅供诊断观测）并清除超时标记。
func (c *PrevActChain) RecordAck(actionID uint32) {
	c.lastAck.Store(actionID)
	c.chainDirty.Store(false)
}

// MarkDirty 记录最近一次业务请求发生超时（仅作诊断观测标记）。
// 注意：服务端对未回包请求同样已推进期望尾链，因此本标记绝不再触发 BusinessAnchor 回退到 lastAck！
func (c *PrevActChain) MarkDirty() {
	c.chainDirty.Store(true)
}

// IsDirty 返回最近是否发生过尚未被新回包覆盖的请求超时（诊断状态）。
func (c *PrevActChain) IsDirty() bool {
	return c.chainDirty.Load()
}

// SetManualLastSent 手动设置最后发送动作号（兼容探针/测试；0 表示清空尾链状态）。
func (c *PrevActChain) SetManualLastSent(actionID uint32) {
	if actionID == 0 {
		c.hasSent.Store(false)
		c.lastSent.Store(0)
		c.lastBusiness.Store(0)
		return
	}
	c.hasSent.Store(true)
	c.lastSent.Store(actionID)
	c.lastBusiness.Store(actionID)
}

// HasAnchor 返回当前连接是否已发送过首包（即后续封包必须携带 4 字节 tmpBuff）。
func (c *PrevActChain) HasAnchor() bool {
	return c.hasSent.Load()
}

// LastSent 返回最后发送的动作号。
func (c *PrevActChain) LastSent() uint32 {
	return c.lastSent.Load()
}

// LastBusiness 返回当前连接的尾链锚点（与最后发送动作号保持一致）。
func (c *PrevActChain) LastBusiness() uint32 {
	return c.lastBusiness.Load()
}

// LastAck 返回服务端最后确认回包的动作号（仅诊断参考）。
func (c *PrevActChain) LastAck() uint32 {
	return c.lastAck.Load()
}

// LastRx 返回最后收到的网关包动作号（含推送，仅诊断参考）。
func (c *PrevActChain) LastRx() uint32 {
	return c.lastRx.Load()
}

// RecentRx 返回最近收到的最多 32 个包动作号（按时间先后，最新在末尾）。
func (c *PrevActChain) RecentRx() []uint32 {
	c.recentMu.Lock()
	defer c.recentMu.Unlock()
	n := c.recentN
	if n > len(c.recentRx) {
		n = len(c.recentRx)
	}
	out := make([]uint32, 0, n)
	start := c.recentN - n
	for i := start; i < c.recentN; i++ {
		out = append(out, c.recentRx[i%len(c.recentRx)])
	}
	return out
}

// BusinessAnchor 返回本连接下一条封包应写入的 4 字节 tmpBuff 尾链锚点。
// 严格单调取最后已发送动作号（即使发生过超时也绝不回退到旧 lastAck）。
func (c *PrevActChain) BusinessAnchor() uint32 {
	if !c.hasSent.Load() {
		return 0
	}
	return c.lastBusiness.Load()
}

// SnapshotResyncFallback 返回快照时的发送锚点（兼容旧诊断接口）。
func (c *PrevActChain) SnapshotResyncFallback() uint32 {
	if c.hasSent.Load() {
		return c.lastBusiness.Load()
	}
	return 0
}

// ResyncAnchor 返回重同步重试时的有效尾链锚点：始终与服务端期望的 lastSent 保持一致，
// 绝不再返回可能为服务端推送的 lastRx，避免污染整条 TCP 连接。
func (c *PrevActChain) ResyncAnchor(fallback uint32) uint32 {
	if c.hasSent.Load() {
		return c.lastBusiness.Load()
	}
	return fallback
}

// UsesBusinessChain 判断封包在发送时是否受自动 tmpBuff 尾链管理。
func (c *PrevActChain) UsesBusinessChain(p *protocol.Packet) bool {
	if p == nil {
		return false
	}
	return p.EffectivePrevActMode() != protocol.PrevActExplicit
}

// StampPayload 在 writeLocked 发送前严格按官方 Main.swf tmpBuff 规则生成待写入封包副本（不修改调用方原包）：
//   - PrevActExplicit：保留调用方显式字节（仅供测试与探针）；
//   - !hasSent（新连接首包，如 0/0、94/0、293/0、336/12、575/2）：原样发送，不追加尾链；
//   - hasSent && PrevActAutoBusiness：覆盖末尾 4 字节尾链占位（载荷为空则新建 4 字节，不足 4 字节则安全追加）；
//   - hasSent && PrevActNone：在载荷末尾自动追加 4 字节 lastSent（彻底消除 444 个裸构造器遗漏 tmpBuff 导致的连接污染）。
func (c *PrevActChain) StampPayload(p *protocol.Packet) *protocol.Packet {
	if p == nil {
		return nil
	}
	mode := p.EffectivePrevActMode()
	if mode == protocol.PrevActExplicit {
		return p
	}
	if !c.hasSent.Load() {
		return p
	}

	anchor := c.lastBusiness.Load()

	if mode == protocol.PrevActAutoBusiness {
		if len(p.Payload) == 0 {
			buf := make([]byte, 4)
			binary.BigEndian.PutUint32(buf, anchor)
			return &protocol.Packet{
				ActionID:    p.ActionID,
				Payload:     buf,
				PrevActMode: protocol.PrevActAutoBusiness,
				HasPrevAct:  true,
			}
		}
		if len(p.Payload) >= 4 {
			cloned := make([]byte, len(p.Payload))
			copy(cloned, p.Payload)
			binary.BigEndian.PutUint32(cloned[len(cloned)-4:], anchor)
			return &protocol.Packet{
				ActionID:            p.ActionID,
				Payload:             cloned,
				PrevActMode:         protocol.PrevActAutoBusiness,
				HasPrevAct:          p.HasPrevAct,
				PrevActFromLastSent: p.PrevActFromLastSent,
			}
		}
		// 防御性兜底：载荷 1~3 字节时安全追加 4 字节尾链，不破坏前序业务参数。
		cloned := make([]byte, len(p.Payload)+4)
		copy(cloned, p.Payload)
		binary.BigEndian.PutUint32(cloned[len(p.Payload):], anchor)
		return &protocol.Packet{
			ActionID:    p.ActionID,
			Payload:     cloned,
			PrevActMode: protocol.PrevActAutoBusiness,
			HasPrevAct:  true,
		}
	}

	// PrevActNone：自动在载荷末尾追加 4 字节 tmpBuff (lastSent)，严格对齐 Main.swf DataBase.netCall。
	cloned := make([]byte, len(p.Payload)+4)
	copy(cloned, p.Payload)
	binary.BigEndian.PutUint32(cloned[len(p.Payload):], anchor)
	return &protocol.Packet{
		ActionID:    p.ActionID,
		Payload:     cloned,
		PrevActMode: protocol.PrevActAutoBusiness,
		HasPrevAct:  true,
	}
}
