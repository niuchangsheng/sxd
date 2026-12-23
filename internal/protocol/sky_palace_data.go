// Package protocol 提供通天道场 (Mod_SkyPalace_Base, Module 646) 官方 57 阶境界静态配置表。
//
// 数据来源：官方客户端 Main.swf -> com.assist.server.SkyPalaceType.SkyPalaceStageAry。
package protocol

import "fmt"

// SkyPalaceMaxStage 通天道场当前官方最高境界阶数 (混元境后期)。
const SkyPalaceMaxStage int16 = 57

// SkyPalaceStageInfo 描述通天道场单个境界阶的官方突破静态参数。
type SkyPalaceStageInfo struct {
	Stage               int16  // 境界阶数 (1..57)
	Name                string // 境界全称 (如 聚元境初期)
	BigStageName        string // 大境界名 (如 聚元境)
	BaseBreakProb       int32  // 初始突破成功率 (%)
	BreakConsume        int32  // 每次突破消耗鸿蒙紫气数量
	BreakRecoverTime    int32  // 突破失败基准元神恢复冷却秒数 (仅作服务端 recover_time 缺省兜底)
	BreakRecoverAddProb int32  // 每次突破失败后下次突破成功率加成 (%)
}

// SkyPalaceStages 官方 57 阶境界表（按 Stage 1..57 升序排列）。
var SkyPalaceStages = []SkyPalaceStageInfo{
	{Stage: 1, Name: "聚元境初期", BigStageName: "聚元境", BaseBreakProb: 100, BreakConsume: 10, BreakRecoverTime: 600, BreakRecoverAddProb: 5},
	{Stage: 2, Name: "聚元境中期", BigStageName: "聚元境", BaseBreakProb: 95, BreakConsume: 10, BreakRecoverTime: 600, BreakRecoverAddProb: 5},
	{Stage: 3, Name: "聚元境后期", BigStageName: "聚元境", BaseBreakProb: 90, BreakConsume: 10, BreakRecoverTime: 1800, BreakRecoverAddProb: 5},
	{Stage: 4, Name: "脱凡境初期", BigStageName: "脱凡境", BaseBreakProb: 90, BreakConsume: 12, BreakRecoverTime: 3600, BreakRecoverAddProb: 5},
	{Stage: 5, Name: "脱凡境中期", BigStageName: "脱凡境", BaseBreakProb: 85, BreakConsume: 12, BreakRecoverTime: 5400, BreakRecoverAddProb: 10},
	{Stage: 6, Name: "脱凡境后期", BigStageName: "脱凡境", BaseBreakProb: 80, BreakConsume: 12, BreakRecoverTime: 7200, BreakRecoverAddProb: 10},
	{Stage: 7, Name: "元心境初期", BigStageName: "元心境", BaseBreakProb: 80, BreakConsume: 14, BreakRecoverTime: 7200, BreakRecoverAddProb: 10},
	{Stage: 8, Name: "元心境中期", BigStageName: "元心境", BaseBreakProb: 75, BreakConsume: 14, BreakRecoverTime: 7200, BreakRecoverAddProb: 10},
	{Stage: 9, Name: "元心境后期", BigStageName: "元心境", BaseBreakProb: 70, BreakConsume: 14, BreakRecoverTime: 7200, BreakRecoverAddProb: 15},
	{Stage: 10, Name: "意散境初期", BigStageName: "意散境", BaseBreakProb: 70, BreakConsume: 16, BreakRecoverTime: 7200, BreakRecoverAddProb: 15},
	{Stage: 11, Name: "意散境中期", BigStageName: "意散境", BaseBreakProb: 65, BreakConsume: 16, BreakRecoverTime: 7200, BreakRecoverAddProb: 15},
	{Stage: 12, Name: "意散境后期", BigStageName: "意散境", BaseBreakProb: 60, BreakConsume: 16, BreakRecoverTime: 7200, BreakRecoverAddProb: 15},
	{Stage: 13, Name: "明心境初期", BigStageName: "明心境", BaseBreakProb: 60, BreakConsume: 18, BreakRecoverTime: 7200, BreakRecoverAddProb: 20},
	{Stage: 14, Name: "明心境中期", BigStageName: "明心境", BaseBreakProb: 55, BreakConsume: 18, BreakRecoverTime: 7200, BreakRecoverAddProb: 20},
	{Stage: 15, Name: "明心境后期", BigStageName: "明心境", BaseBreakProb: 50, BreakConsume: 18, BreakRecoverTime: 7200, BreakRecoverAddProb: 20},
	{Stage: 16, Name: "舍利境初期", BigStageName: "舍利境", BaseBreakProb: 50, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 20},
	{Stage: 17, Name: "舍利境中期", BigStageName: "舍利境", BaseBreakProb: 45, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 25},
	{Stage: 18, Name: "舍利境后期", BigStageName: "舍利境", BaseBreakProb: 40, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 25},
	{Stage: 19, Name: "魂动境初期", BigStageName: "魂动境", BaseBreakProb: 40, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 25},
	{Stage: 20, Name: "魂动境中期", BigStageName: "魂动境", BaseBreakProb: 35, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 25},
	{Stage: 21, Name: "魂动境后期", BigStageName: "魂动境", BaseBreakProb: 30, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 22, Name: "清灵境初期", BigStageName: "清灵境", BaseBreakProb: 30, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 23, Name: "清灵境中期", BigStageName: "清灵境", BaseBreakProb: 25, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 24, Name: "清灵境后期", BigStageName: "清灵境", BaseBreakProb: 20, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 25, Name: "通虚境初期", BigStageName: "通虚境", BaseBreakProb: 15, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 26, Name: "通虚境中期", BigStageName: "通虚境", BaseBreakProb: 10, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 27, Name: "通虚境后期", BigStageName: "通虚境", BaseBreakProb: 5, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 28, Name: "仙骨境初期", BigStageName: "仙骨境", BaseBreakProb: 5, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 29, Name: "仙骨境中期", BigStageName: "仙骨境", BaseBreakProb: 5, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 30, Name: "仙骨境后期", BigStageName: "仙骨境", BaseBreakProb: 5, BreakConsume: 20, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 31, Name: "悟道境初期", BigStageName: "悟道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 32, Name: "悟道境中期", BigStageName: "悟道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 33, Name: "悟道境后期", BigStageName: "悟道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 34, Name: "证道境初期", BigStageName: "证道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 35, Name: "证道境中期", BigStageName: "证道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 36, Name: "证道境后期", BigStageName: "证道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 37, Name: "掌道境初期", BigStageName: "掌道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 38, Name: "掌道境中期", BigStageName: "掌道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 39, Name: "掌道境后期", BigStageName: "掌道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 40, Name: "化道境初期", BigStageName: "化道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 41, Name: "化道境中期", BigStageName: "化道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 42, Name: "化道境后期", BigStageName: "化道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 43, Name: "合道境初期", BigStageName: "合道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 44, Name: "合道境中期", BigStageName: "合道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 45, Name: "合道境后期", BigStageName: "合道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 46, Name: "天道境初期", BigStageName: "天道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 47, Name: "天道境中期", BigStageName: "天道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 48, Name: "天道境后期", BigStageName: "天道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 49, Name: "宇道境初期", BigStageName: "宇道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 50, Name: "宇道境中期", BigStageName: "宇道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 51, Name: "宇道境后期", BigStageName: "宇道境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 52, Name: "无极境初期", BigStageName: "无极境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 53, Name: "无极境中期", BigStageName: "无极境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 54, Name: "无极境后期", BigStageName: "无极境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 55, Name: "混元境初期", BigStageName: "混元境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 56, Name: "混元境中期", BigStageName: "混元境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
	{Stage: 57, Name: "混元境后期", BigStageName: "混元境", BaseBreakProb: 5, BreakConsume: 25, BreakRecoverTime: 7200, BreakRecoverAddProb: 30},
}

var skyPalaceStageByID = func() map[int16]SkyPalaceStageInfo {
	m := make(map[int16]SkyPalaceStageInfo, len(SkyPalaceStages))
	for _, st := range SkyPalaceStages {
		m[st.Stage] = st
	}
	return m
}()

// SkyPalaceStageByID 按境界阶数查询官方静态配置。
func SkyPalaceStageByID(stage int16) (SkyPalaceStageInfo, bool) {
	st, ok := skyPalaceStageByID[stage]
	return st, ok
}

// SkyPalaceStageName 返回境界可读名称；若超出静态表范围则返回格式化阶号。
func SkyPalaceStageName(stage int16) string {
	if st, ok := skyPalaceStageByID[stage]; ok && st.Name != "" {
		return st.Name
	}
	return fmt.Sprintf("第%d阶", stage)
}
