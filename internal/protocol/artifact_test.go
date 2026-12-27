package protocol

import "testing"

func TestParseArtifactGetInfoResponse(t *testing.T) {
	w := NewWriter()
	w.WriteInt32(100) // total_point
	w.WriteInt32(20)  // left_point
	w.WriteInt32(500) // ziqi
	w.WriteInt32(300) // state

	w.WriteUint16(1)
	w.WriteInt32(227943)
	w.WriteInt32(204)
	w.WriteInt32(300)
	w.WriteInt32(0)
	w.WriteInt8(1)
	w.WriteInt32(5) // skill_level
	w.WriteUint16(1)
	w.WriteInt32(1)
	w.WriteInt32(532)
	w.WriteInt32(0)
	w.WriteInt8(1)
	w.WriteInt8(1)
	w.WriteUint16(0) // supernaturals

	w.WriteUint16(1)
	w.WriteInt32(10001)
	w.WriteInt32(1) // 勾栏玉
	w.WriteInt32(5) // 五品
	w.WriteInt32(227943)
	w.WriteInt32(1)
	w.WriteInt32(5796)

	for i := 0; i < 9; i++ {
		w.WriteInt32(0)
	}
	w.WriteInt32(1) // complete_xingxiu

	got, err := ParseArtifactGetInfoResponse(w.Bytes())
	if err != nil {
		t.Fatalf("ParseArtifactGetInfoResponse failed: %v", err)
	}
	if len(got.Roles) != 1 || len(got.Artifacts) != 1 || got.Roles[0].SkillLevel != 5 {
		t.Fatalf("unexpected artifact response: %+v", got)
	}
	attrs := FormatArtifactActiveAttrs(1, 5)
	if len(attrs) != 5 {
		t.Fatalf("FormatArtifactActiveAttrs(1,5)=%v, want 5 attrs", attrs)
	}
	if attrs[0] != "破击等级 +750" || attrs[2] != "破防等级 +300" || attrs[3] != "破击等级 +10%" {
		t.Fatalf("unexpected formatted attrs: %v", attrs)
	}
}
