package app

import "testing"

func TestFormatGodEquipLevel(t *testing.T) {
	cases := []struct {
		in   uint8
		want string
	}{
		{0, "未激活"},
		{1, "1阶1级"},
		{9, "1阶9级"},
		{10, "1阶10级"},
		{11, "2阶1级"},
		{59, "6阶9级"},
		{60, "6阶10级"},
		{61, "7阶1级"},
	}
	for _, tc := range cases {
		if got := formatGodEquipLevel(tc.in); got != tc.want {
			t.Errorf("formatGodEquipLevel(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatCuiMoStage(t *testing.T) {
	cases := []struct {
		in   uint8
		want string
	}{
		{0, "未淬魔"},
		{1, "一阶"},
		{8, "八阶"},
		{9, "九阶"},
		{10, "十阶"},
		{11, "11阶"},
	}
	for _, tc := range cases {
		if got := formatCuiMoStage(tc.in); got != tc.want {
			t.Errorf("formatCuiMoStage(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
