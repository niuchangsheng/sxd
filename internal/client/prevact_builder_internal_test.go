package client

import (
	"encoding/binary"
	"testing"

	"sxd-pie-ng/internal/protocol"
)

// 迁移后的「发送时填充」Builder：构造时写入的 prevAct 只是占位/兜底，
// 会话层必须在发送瞬间用最新业务锚点覆盖载荷末 4 字节。
func TestAutoPrevActBuildersStampAtSendTime(t *testing.T) {
	const (
		sentinel uint32 = 0xAAAAAAAA
		anchor   uint32 = 0x03570001
	)
	newChain := func() *PrevActChain {
		c := NewPrevActChain(protocol.ActionHeartbeat)
		c.RecordSent(anchor) // 最后一条业务动作 = anchor
		return c
	}

	cases := []struct {
		name  string
		build func(uint32) *protocol.Packet
	}{
		{"CaravanGetList", func(p uint32) *protocol.Packet { return protocol.BuildCaravanGetListPacket(p) }},
		{"CaravanGetDetail", func(p uint32) *protocol.Packet { return protocol.BuildCaravanGetDetailPacket(p) }},
		{"EmailGetInfo", func(p uint32) *protocol.Packet { return protocol.BuildEmailGetInfoPacket(p) }},
		{"EmailGetAttachment", func(p uint32) *protocol.Packet {
			return protocol.BuildEmailGetAttachmentPacket(12345, p)
		}},
		{"FindImmortalOpen", func(p uint32) *protocol.Packet { return protocol.BuildFindImmortalOpenPacket(p) }},
		{"FindImmortalExchange", func(p uint32) *protocol.Packet {
			return protocol.BuildFindImmortalExchangeXianLingPacket(3, p)
		}},
		{"RollCakeRoll", func(p uint32) *protocol.Packet { return protocol.BuildRollCakeRollPacket(p) }},
		{"RollCakeSetAuto", func(p uint32) *protocol.Packet { return protocol.BuildRollCakeSetAutoPacket(1, p) }},
		{"FactionRollCake", func(p uint32) *protocol.Packet { return protocol.BuildFactionRollCakePacket(p) }},
		{"FactionGodInfo", func(p uint32) *protocol.Packet { return protocol.BuildFactionGodInfoPacket(p) }},
		{"LuckyWheelOpen", func(p uint32) *protocol.Packet { return protocol.BuildLuckyWheelOpenPacket(p) }},
		{"FateLotteryDraw", func(p uint32) *protocol.Packet {
			pkt, err := protocol.BuildFateLotteryDrawPacket(p)
			if err != nil {
				t.Fatalf("FateLotteryDraw: %v", err)
			}
			return pkt
		}},
		{"RefinePoolPanel", func(p uint32) *protocol.Packet { return protocol.BuildRefinePoolPanelPacket(p) }},
		{"MasterPracticePanel", func(p uint32) *protocol.Packet { return protocol.BuildMasterPracticePanelPacket(p) }},
		{"QiMenArrayInfo", func(p uint32) *protocol.Packet { return protocol.BuildQiMenArrayInfoPacket(p) }},
		{"EraTravelRollDice", func(p uint32) *protocol.Packet { return protocol.BuildEraTravelRollDicePacket(6, p) }},
		{"HuanshouInvadeNode", func(p uint32) *protocol.Packet { return protocol.BuildHuanshouInvadeNodePacket(3, p) }},
		{"WuFaFieldInfo", func(p uint32) *protocol.Packet { return protocol.BuildWuFaFieldInfoPacket(p) }},
		{"TreasureHouseInfo", func(p uint32) *protocol.Packet { return protocol.BuildTreasureHouseInfoPacket(p) }},
		{"SaUnionWorshipPanel", func(p uint32) *protocol.Packet {
			return protocol.BuildSaUnionWorshipPanelPacketWithPrev(p)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pkt := tc.build(sentinel)
			if got := pkt.EffectivePrevActMode(); got != protocol.PrevActAutoBusiness {
				t.Fatalf("EffectivePrevActMode = %v, want AutoBusiness", got)
			}
			if len(pkt.Payload) < 4 {
				t.Fatalf("payload len = %d, 不足 4 字节尾链", len(pkt.Payload))
			}
			prefix := append([]byte(nil), pkt.Payload[:len(pkt.Payload)-4]...)

			stamped := newChain().StampPayload(pkt)
			if stamped == nil || len(stamped.Payload) != len(pkt.Payload) {
				t.Fatalf("StampPayload 结果异常: %+v", stamped)
			}
			if got := binary.BigEndian.Uint32(stamped.Payload[len(stamped.Payload)-4:]); got != anchor {
				t.Fatalf("尾链 = 0x%08X, want anchor 0x%08X", got, anchor)
			}
			if !equalBytes(stamped.Payload[:len(stamped.Payload)-4], prefix) {
				t.Fatal("StampPayload 修改了尾链之前的前缀字段")
			}
			// 不得修改调用方原包（发送层生成副本）。
			if got := binary.BigEndian.Uint32(pkt.Payload[len(pkt.Payload)-4:]); got != sentinel {
				t.Fatalf("原包被就地修改: 尾链 = 0x%08X, want 0x%08X", got, sentinel)
			}
		})
	}
}

// 显式锚点 Builder：会话层绝不能覆盖调用方给出的锚点。
func TestExplicitPrevActBuildersAreNotStamped(t *testing.T) {
	const (
		sentinel uint32 = 0xAAAAAAAA
		anchor   uint32 = 0x03570001
	)
	newChain := func() *PrevActChain {
		c := NewPrevActChain(protocol.ActionHeartbeat)
		c.RecordSent(anchor)
		return c
	}

	cases := []struct {
		name  string
		build func() *protocol.Packet
	}{
		{"FairylandMainPanel", func() *protocol.Packet {
			return protocol.BuildFairylandMainPanelWithPrevActPacket(sentinel)
		}},
		{"EraInfiniteChapter", func() *protocol.Packet {
			return protocol.BuildEraInfiniteChapterPacketWithPrev(2, sentinel)
		}},
		{"EraRebirthLandPoolPanel", func() *protocol.Packet {
			return protocol.BuildEraRebirthLandPoolPanelPrevActPacket(sentinel)
		}},
		{"EraRebirthLandTodayAward", func() *protocol.Packet {
			return protocol.BuildEraRebirthLandTodayAwardPrevActPacket(sentinel)
		}},
		{"PracticeGetStatus", func() *protocol.Packet {
			pkt, err := protocol.BuildPracticeGetStatusPacket(123, sentinel)
			if err != nil {
				t.Fatalf("PracticeGetStatus: %v", err)
			}
			return pkt
		}},
		{"MasterPracticeChallenge", func() *protocol.Packet {
			return protocol.BuildMasterPracticeChallengePacket(1, 2, sentinel)
		}},
		{"MasterPracticeStepUp", func() *protocol.Packet {
			return protocol.BuildMasterPracticeStepUpPacket(1, sentinel)
		}},
		{"SealSoulGetTowerKey", func() *protocol.Packet {
			return protocol.BuildSealSoulGetTowerKeyPacket(sentinel)
		}},
		{"SealSoulSell", func() *protocol.Packet {
			return protocol.BuildSealSoulSellPacket(9, sentinel)
		}},
		{"EnterTown", func() *protocol.Packet {
			return protocol.BuildEnterTownWithPrevActPacket(4879, sentinel)
		}},
		{"FatePickupIDs", func() *protocol.Packet {
			return protocol.BuildFatePickupIDsPacket([]int64{7}, sentinel)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pkt := tc.build()
			if got := pkt.EffectivePrevActMode(); got != protocol.PrevActExplicit {
				t.Fatalf("EffectivePrevActMode = %v, want Explicit", got)
			}
			stamped := newChain().StampPayload(pkt)
			if got := binary.BigEndian.Uint32(stamped.Payload[len(stamped.Payload)-4:]); got != sentinel {
				t.Fatalf("显式锚点被覆盖: 0x%08X, want 0x%08X", got, sentinel)
			}
		})
	}
}

// 部分模块的 PrevAct 参数可选：prevAct=0 时载荷不含尾链占位，会话层在严格 tmpBuff
// 模式下只做末尾追加（保留前序业务参数 100% 完整，绝不覆盖业务字段末 4 字节）。
func TestExplicitPrevActBuildersWithoutTailAreNotCorrupted(t *testing.T) {
	c := NewPrevActChain(protocol.ActionIDPlayerServerTime)
	c.RecordSent(0x03570001)

	challenge := protocol.BuildMasterPracticeChallengePacket(1, 2, 0)
	if len(challenge.Payload) != 8 {
		t.Fatalf("prevAct=0 时原载荷应为 8 字节, got %d", len(challenge.Payload))
	}
	before := append([]byte(nil), challenge.Payload...)
	stamped := c.StampPayload(challenge)
	if len(stamped.Payload) != 12 || !equalBytes(stamped.Payload[:8], before) {
		t.Fatalf("无尾链封包前缀被改写或未追加 4B tmpBuff: %x -> %x", before, stamped.Payload)
	}
	if got := binary.BigEndian.Uint32(stamped.Payload[8:]); got != 0x03570001 {
		t.Fatalf("追加 tmpBuff = 0x%08X, want 0x03570001", got)
	}

	sell := protocol.BuildSealSoulSellPacket(9, 0)
	if len(sell.Payload) != 4 {
		t.Fatalf("prevAct=0 时原载荷应为 4 字节, got %d", len(sell.Payload))
	}
	before = append([]byte(nil), sell.Payload...)
	stamped = c.StampPayload(sell)
	if len(stamped.Payload) != 8 || !equalBytes(stamped.Payload[:4], before) {
		t.Fatalf("无尾链封包前缀被改写或未追加 4B tmpBuff: %x -> %x", before, stamped.Payload)
	}
	if got := binary.BigEndian.Uint32(stamped.Payload[4:]); got != 0x03570001 {
		t.Fatalf("追加 tmpBuff = 0x%08X, want 0x03570001", got)
	}
}

// 新连接尚无业务锚点时，保留 Builder 写入的兜底 PrevAct（例如 town_enter），
// 不能把尾链覆盖成 0。
func TestAutoPrevActBuilderKeepsFallbackWhenChainEmpty(t *testing.T) {
	c := NewPrevActChain(protocol.ActionHeartbeat)
	pkt := protocol.BuildCaravanGetListPacket(0) // 兜底写入 ActionIDTownEnter
	got := binary.BigEndian.Uint32(pkt.Payload[len(pkt.Payload)-4:])
	if got != protocol.ActionIDTownEnter {
		t.Fatalf("兜底尾链 = 0x%08X, want town_enter", got)
	}
	stamped := c.StampPayload(pkt)
	if got := binary.BigEndian.Uint32(stamped.Payload[len(stamped.Payload)-4:]); got != protocol.ActionIDTownEnter {
		t.Fatalf("空链时兜底尾链被覆盖为 0x%08X", got)
	}
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
