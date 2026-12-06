package client_test

import (
	"encoding/binary"
	"sync"
	"testing"

	"sxd-pie-ng/internal/client"
	"sxd-pie-ng/internal/protocol"
)

func TestPrevActChain_StrictMonotonicTmpBuff(t *testing.T) {
	const (
		hb   uint32 = protocol.ActionIDPlayerServerTime
		actA uint32 = 0x00040000
		actB uint32 = 0x03530005
		actC uint32 = 0x03530006
	)
	chain := client.NewPrevActChain(hb)

	// 1. 新连接首包前 HasAnchor=false，首包 (含 0/0 login) 不附加尾链
	if chain.HasAnchor() {
		t.Fatal("fresh chain should not have anchor before first packet")
	}
	loginPkt := protocol.NewPacket(protocol.ActionIDPlayerLogin, []byte{1, 2, 3})
	if got := chain.StampPayload(loginPkt); len(got.Payload) != 3 {
		t.Fatalf("first packet should not get tmpBuff, got len=%d", len(got.Payload))
	}
	chain.RecordSent(protocol.ActionIDPlayerLogin) // 0x00000000 也是合法 tmpBuff
	if !chain.HasAnchor() || chain.BusinessAnchor() != 0 {
		t.Fatalf("after 0/0 login: hasAnchor=%v anchor=0x%08X", chain.HasAnchor(), chain.BusinessAnchor())
	}
	// 第二包为 PrevActNone 空载荷时必须自动追加 4B 0x00000000
	second := chain.StampPayload(protocol.NewPacket(protocol.ActionIDStcLoginGetInfo, nil))
	if len(second.Payload) != 4 || binary.BigEndian.Uint32(second.Payload) != 0 {
		t.Fatalf("second packet after 0/0 login = %X, want 00000000", second.Payload)
	}

	// 2. 任何发包（包括 0/22 server_time 保活）都单调推进 tmpBuff
	chain.RecordSent(actA)
	chain.RecordAck(actA)
	chain.RecordSent(hb)
	chain.RecordAck(hb)
	if got := chain.BusinessAnchor(); got != hb {
		t.Fatalf("BusinessAnchor after server_time = 0x%08X, want 0x%08X", got, hb)
	}

	// 3. actB 发送但无回包 -> MarkDirty 仅作诊断标记，绝不回退 BusinessAnchor 到旧 lastAck
	chain.RecordSent(actB)
	chain.MarkDirty()
	if !chain.IsDirty() {
		t.Fatal("expected diagnostic dirty flag set")
	}
	if got := chain.BusinessAnchor(); got != actB {
		t.Fatalf("BusinessAnchor after timeout = 0x%08X, want monotonic lastSent 0x%08X", got, actB)
	}

	// 4. actC 收到回包确认后清除诊断标记并推进锚点到 actC
	chain.RecordSent(actC)
	chain.RecordAck(actC)
	if chain.IsDirty() {
		t.Fatal("expected dirty cleared after ack")
	}
	if got := chain.BusinessAnchor(); got != actC {
		t.Fatalf("BusinessAnchor = 0x%08X, want 0x%08X", got, actC)
	}

	// 5. Reset 清空全部连接态（含 hasSent）
	chain.Reset()
	if chain.HasAnchor() || chain.LastSent() != 0 || chain.LastBusiness() != 0 || chain.LastAck() != 0 || chain.LastRx() != 0 || chain.IsDirty() {
		t.Fatalf("Reset did not clear all fields")
	}
}

func TestPrevActChain_StampPayloadModes(t *testing.T) {
	chain := client.NewPrevActChain(protocol.ActionIDPlayerHeartbeat)
	chain.RecordSent(0x00020029)

	// PrevActExplicit 绝不被覆盖，即使是 Mod 4 历史模块
	explicit := protocol.NewPacketWithExplicitPrevAct(0x00040001, []byte{0, 0, 0, 7}, 0xDEADBEEF)
	stampedExplicit := chain.StampPayload(explicit)
	if got := binary.BigEndian.Uint32(stampedExplicit.Payload[4:]); got != 0xDEADBEEF {
		t.Fatalf("explicit prevAct overwritten: got 0x%08X, want 0xDEADBEEF", got)
	}

	// PrevActAutoBusiness 自动写入业务锚点且不修改原包
	auto := protocol.NewPacketWithAutoPrevAct(0x03530005, []byte{0, 0, 0, 1})
	stampedAuto := chain.StampPayload(auto)
	if got := binary.BigEndian.Uint32(stampedAuto.Payload[4:]); got != 0x00020029 {
		t.Fatalf("auto prevAct = 0x%08X, want 0x00020029", got)
	}
	if got := binary.BigEndian.Uint32(auto.Payload[4:]); got != 0 {
		t.Fatalf("original packet payload was mutated: got 0x%08X", got)
	}

	// 空载荷背包查询兼容自动追加 4 字节锚点
	packPkt := protocol.BuildGetPackItemListPacket()
	stampedPack := chain.StampPayload(packPkt)
	if len(stampedPack.Payload) != 4 || binary.BigEndian.Uint32(stampedPack.Payload) != 0x00020029 {
		t.Fatalf("pack list payload = %X, want 00020029", stampedPack.Payload)
	}
}

func TestPrevActChain_RecentRxRingAndConcurrency(t *testing.T) {
	chain := client.NewPrevActChain(protocol.ActionIDPlayerHeartbeat)
	for i := uint32(1); i <= 40; i++ {
		chain.RecordRx(i)
	}
	recent := chain.RecentRx()
	if len(recent) != 32 {
		t.Fatalf("len(RecentRx) = %d, want 32", len(recent))
	}
	if recent[0] != 9 || recent[31] != 40 {
		t.Fatalf("RecentRx bounds = [%d..%d], want [9..40]", recent[0], recent[31])
	}

	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(id uint32) {
			defer wg.Done()
			for i := uint32(0); i < 100; i++ {
				chain.RecordSent(0x01000000 | (id << 8) | i)
				chain.RecordRx(0x02000000 | (id << 8) | i)
				chain.RecordAck(0x01000000 | (id << 8) | i)
				_ = chain.BusinessAnchor()
				_ = chain.RecentRx()
			}
		}(uint32(g))
	}
	wg.Wait()
}
