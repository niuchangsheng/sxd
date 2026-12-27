// Code generated from official Main.swf EudemonsType / PhantomGemTypeData / EudemonsStoneTypeData; DO NOT EDIT manually.
package protocol

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// EudemonsStonePassiveUnlockStep 灵玉总阶数达到该值时解锁第 4 个幻兽被动槽位 (CommonEnumType.EudemonsStonePassiveskillUnlock)。
const EudemonsStonePassiveUnlockStep int32 = 120

// EudemonsMeridianMeta 对应 EudemonsType.EudemonsMeridians。
type EudemonsMeridianMeta struct {
	ID          int32
	Sign        string
	Name        string
	Grid        int32
	UnlockLevel int32
}

var EudemonsMeridiansMeta = []EudemonsMeridianMeta{
	{ID: 1, Sign: "han_shui", Name: "寒水经脉", Grid: 8, UnlockLevel: 0},
	{ID: 2, Sign: "chi_yan", Name: "赤炎经脉", Grid: 8, UnlockLevel: 55},
	{ID: 3, Sign: "cang_cui", Name: "苍翠经脉", Grid: 8, UnlockLevel: 105},
}

// EudemonsSkillMeta 对应 EudemonsType.BeastSkill / PassiveSkill。
type EudemonsSkillMeta struct {
	ID     int32
	ItemID int32
	Step   int32
	Name   string
	Desc   string
}

var EudemonsBeastSkillMeta = map[[2]int32]EudemonsSkillMeta{
	{0, 1}: {ID: 1, ItemID: 0, Step: 1, Name: "幻兽普攻1阶", Desc: "对敌方血量最低者直接造成目标生命上限*20%的绝对伤害(不受加成与减免，不超过幻兽三攻的50%)"},
	{0, 2}: {ID: 2, ItemID: 0, Step: 2, Name: "幻兽普攻2阶", Desc: "对敌方血量最低者直接造成目标生命上限*25%的绝对伤害(不受加成与减免，不超过幻兽三攻的60%)，并降低25点气势"},
	{0, 3}: {ID: 3, ItemID: 0, Step: 3, Name: "幻兽普攻3阶", Desc: "对敌方血量最低者直接造成目标生命上限*30%的绝对伤害(不受加成与减免，不超过幻兽三攻的70%)，晕眩1回合并降低30点气势"},
	{0, 4}: {ID: 4, ItemID: 0, Step: 4, Name: "幻兽普攻4阶", Desc: "对敌方血量最低的两人直接造成目标生命上限*35%的绝对伤害(不受加成与减免，不超过幻兽三攻的80%)，晕眩1回合并降低35点气势"},
	{8892, 1}: {ID: 5, ItemID: 8892, Step: 1, Name: "冰魂雪魄1阶", Desc: "对敌方全体直接造成3次绝对伤害，每次伤害值为目标当前生命*12%，幻兽三攻每超出目标三防3%，则额外附加目标当前生命*1%的绝对伤害(每次伤害最多额外附加30%)"},
	{8892, 2}: {ID: 6, ItemID: 8892, Step: 2, Name: "冰魂雪魄2阶", Desc: "对敌方全体直接造成3次绝对伤害，每次伤害值为目标当前生命*12%，幻兽三攻每超出目标三防3%，则额外附加目标当前生命*1%的绝对伤害(每次伤害最多额外附加30%)，敌方血量最低的两人(含幻象)受到此技能伤害提升50%"},
	{8892, 3}: {ID: 7, ItemID: 8892, Step: 3, Name: "冰魂雪魄3阶", Desc: "为己方全体(非幻象)永久提升30%三攻，并根据提升攻击总和永久降低敌方生命上限(所有目标平分，每个目标最多降低30%)。对敌方全体直接造成3次绝对伤害，每次伤害值为目标当前生命*12%，幻兽三攻每超出目标三防3%，则额外附加目标当前生命*1%的绝对伤害(每次伤害最多额外附加30%)，敌方血量最低的两人(含幻象)受到此技能伤害提升50%"},
	{8892, 4}: {ID: 8, ItemID: 8892, Step: 4, Name: "冰魂雪魄4阶", Desc: "为己方全体(非幻象)永久提升30%三攻，并根据提升攻击总和永久降低敌方生命上限(所有目标平分，每个目标最多降低30%)。对敌方全体直接造成3次绝对伤害，每次伤害值为目标当前生命*15%，幻兽三攻每超出目标三防3%，则额外附加目标当前生命*1%的绝对伤害(每次伤害最多额外附加40%)，敌方血量最低的3人(含幻象)受到此技能伤害提升50%，若造成伤害后目标剩余血量不足10%可直接斩杀(每回合限1次)"},
	{8893, 1}: {ID: 9, ItemID: 8893, Step: 1, Name: "红莲炎爪1阶", Desc: "永久降低敌方全体8%生命上限与防御类属性，并根据幻兽生命的50%直接扣除敌方每个目标等值护盾，若目标护盾值不足，则降低生命与防御类属性效果翻倍"},
	{8893, 2}: {ID: 10, ItemID: 8893, Step: 2, Name: "红莲炎爪2阶", Desc: "永久降低敌方全体8%生命上限与防御类属性，并根据幻兽生命的50%直接扣除敌方每个目标等值护盾，若目标护盾值不足，则降低生命与防御类属性效果翻倍。额外降低敌方全体10%反伤减免与额外生命回复"},
	{8893, 3}: {ID: 11, ItemID: 8893, Step: 3, Name: "红莲炎爪3阶", Desc: "随机选取3个目标(含幻象)，清除隐身并赋予炎爪状态(无法闪避及抵御，出手后解除)。永久降低敌方全体8%生命上限与防御类属性，并根据幻兽生命的50%直接扣除敌方每个目标等值护盾，若目标护盾值不足，则降低生命与防御类属性效果翻倍。额外降低全体10%反伤减免与额外生命回复"},
	{8893, 4}: {ID: 12, ItemID: 8893, Step: 4, Name: "红莲炎爪4阶", Desc: "随机选取3个目标(含幻象)，清除隐身并赋予炎爪状态(无法闪避及抵御，出手后解除)。永久降低敌方全体12%生命上限与防御类属性，并根据幻兽生命的50%直接扣除敌方每个目标等值护盾，若目标护盾值不足，则降低生命与防御类属性效果翻倍。额外降低全体10%反伤减免与额外生命回复。本次攻击后己方下一个阵亡角色(非幻象)可满血复活(复活次数不可叠加)"},
	{9137, 1}: {ID: 13, ItemID: 9137, Step: 1, Name: "风暴叶刃1阶", Desc: "攻击敌方全体，扣除敌方全体40%的护盾值，造成幻兽三攻80%的绝对伤害，将扣除护盾值平均赋予己方全体（不超过自身生命上限）"},
	{9137, 2}: {ID: 14, ItemID: 9137, Step: 2, Name: "风暴叶刃2阶", Desc: "攻击敌方全体，扣除敌方全体40%的护盾值，造成幻兽三攻80%的绝对伤害，将扣除护盾值平均赋予己方全体（不超过自身生命上限），并使敌方防御最低的3个目标获得叶刃效果一回合，叶刃效果：获得的全部生命护盾值减少40%，且触发的反弹伤害降低90%"},
	{9137, 3}: {ID: 15, ItemID: 9137, Step: 3, Name: "风暴叶刃3阶", Desc: "攻击敌方全体，扣除敌方全体40%的护盾值，造成幻兽三攻100%的绝对伤害，将扣除护盾值平均赋予己方全体（不超过自身生命上限），并使敌方防御最低的3个目标获得叶刃效果一回合，叶刃效果：获得的全部生命护盾值减少40%，且触发的反弹伤害降低90%；释放风暴叶刃后将己方全体生命、气势恢复至上限"},
	{9137, 4}: {ID: 16, ItemID: 9137, Step: 4, Name: "风暴叶刃4阶", Desc: "攻击敌方全体，扣除敌方全体50%的护盾值，造成幻兽三攻100%的绝对伤害，将扣除护盾值平均赋予己方全体（不超过自身生命上限），并使敌方防御最低的3个目标获得叶刃效果一回合，叶刃效果：获得的全部生命护盾值减少50%，且触发的反弹伤害降低90%；释放风暴叶刃后将己方全体生命、气势恢复至上限清除晕眩、混乱、封印绝技的状态"},
	{9362, 1}: {ID: 17, ItemID: 9362, Step: 1, Name: "雷霆霹雳1阶", Desc: "攻击敌方当前气势最低的1个目标（优先非幻象），造成目标生命上限10%（不超过自身生命上限40%）与幻兽三攻100%的绝对伤害，使其进入强电状态一回合，强电状态的目标在每次进行攻击后，有5%的概率触发雷暴受到当前生命15%的绝对伤害并（不超过自身生命上限40%）结束后续连击，若未触发则概率提升3%可叠加，概率提升在目标触发雷暴后重置"},
	{9362, 2}: {ID: 18, ItemID: 9362, Step: 2, Name: "雷霆霹雳2阶", Desc: "攻击敌方当前气势最低的1个目标（优先非幻象），造成目标生命上限10%（不超过自身生命上限40%）与幻兽三攻100%的绝对伤害，使其进入强电状态一回合，强电状态的目标在每次进行攻击后，有5%的概率触发雷暴受到当前生命15%的绝对伤害（不超过自身生命上限40%）并结束后续连击，若未触发则概率提升3%可叠加，概率提升在目标触发雷暴后重置，该状态下的目标受到攻击后，其十字范围内的目标也会受到该次伤害30%的溅射伤害"},
	{9362, 3}: {ID: 19, ItemID: 9362, Step: 3, Name: "雷霆霹雳3阶", Desc: "攻击敌方当前气势最低的1个目标（优先非幻象），造成目标生命上限10%（不超过自身生命上限40%）与幻兽三攻120%的绝对伤害，使其进入强电状态一回合，强电状态的目标在每次进行攻击后，有5%的概率触发雷暴受到当前生命15%的绝对伤害（不超过自身生命上限40%）并结束后续连击，若未触发则概率提升4%可叠加，概率提升在目标触发雷暴后重置，该状态下的目标受到攻击后，将会减少20点气势，其十字范围内的目标也会受到该次伤害30%的溅射伤害并降低10点气势"},
	{9362, 4}: {ID: 20, ItemID: 9362, Step: 4, Name: "雷霆霹雳4阶", Desc: "攻击敌方当前气势最低的1个目标与当前气势最高的1个目标（优先非幻象），造成目标生命上限12%（不超过自身生命上限60%）与幻兽三攻130%的绝对伤害，使其进入强电状态一回合，强电状态的目标在每次进行攻击后，有5%的概率触发雷暴受到当前生命20%的绝对伤害并（不超过自身生命上限60%）结束后续连击，若未触发则概率提升5%可叠加，概率提升在目标触发雷暴后重置，该状态下的目标受到攻击后，将会减少24点气势，其十字范围内的目标也会受到该次伤害30%的溅射伤害并降低12点气势"},
	{9474, 1}: {ID: 21, ItemID: 9474, Step: 1, Name: "极暗月蚀1阶", Desc: "攻击敌方全体，造成目标剩余生命25%（不超过自身生命上限60%）与幻兽三攻80%的绝对伤害，降低所有目标命中与闪避15%，提升20点气势需求，为每个纵排第一个目标附带失明状态2回合，失明状态下，有30%概率本次攻击无法选取任何目标"},
	{9474, 2}: {ID: 22, ItemID: 9474, Step: 2, Name: "极暗月蚀2阶", Desc: "攻击敌方全体，造成目标剩余生命30%（不超过自身生命上限60%）与幻兽三攻80%的绝对伤害，降低所有目标命中与闪避15%，提升25点气势需求，为每个纵排第一个目标附带失明状态2回合，失明状态下，有40%概率本次攻击无法选取任何目标"},
	{9474, 3}: {ID: 23, ItemID: 9474, Step: 3, Name: "极暗月蚀3阶", Desc: "攻击敌方全体，造成目标剩余生命30%（不超过自身生命上限60%）与幻兽三攻80%的绝对伤害，降低所有目标命中与闪避15%，提升25点气势需求，分别随机封印1个目标绝技，神通，特技，法宝1回合，为每个纵排第一个目标附带失明状态2回合，失明状态下，有45%概率本次攻击无法选取任何目标"},
	{9474, 4}: {ID: 24, ItemID: 9474, Step: 4, Name: "极暗月蚀4阶", Desc: "攻击敌方全体，造成目标剩余生命30%（不超过自身生命上限60%）与幻兽三攻80%的绝对伤害，降低所有目标命中与闪避15%，提升35点气势需求，分别随机封印1个目标绝技，神通，特技，法宝1回合，为每个纵排第一个目标附带失明状态2回合（小回合），失明状态下，有50%概率本次攻击无法选取任何目标，释放技能后，可偷取对方15点幻兽灵力"},
	{9935, 1}: {ID: 25, ItemID: 9935, Step: 1, Name: "龙息烈焰1阶", Desc: "释放烈焰灼烧敌方全体，造成幻兽三攻150%的绝对伤害，降低所有目标五行等级1级持续到下回合结束并赋予20%易伤，对血量最高的单位额外降低1级五行等级（重复触发独立计算回合，降低五行等级可叠加）对防御最高的单位额外赋予20%易伤"},
	{9935, 2}: {ID: 26, ItemID: 9935, Step: 2, Name: "龙息烈焰2阶", Desc: "释放烈焰灼烧敌方全体，造成幻兽三攻150%的绝对伤害，降低所有目标五行等级1级持续到下回合结束并赋予20%易伤，对血量最高的单位额外降低1级五行等级（重复触发独立计算回合，降低五行等级可叠加）对防御最高的单位额外赋予20%易伤，释放幻兽技能造成的伤害每超过单个目标10%血量上限，即可降低目标15%的防御类属性（最大90%）"},
	{9935, 3}: {ID: 27, ItemID: 9935, Step: 3, Name: "龙息烈焰3阶", Desc: "释放烈焰灼烧敌方全体，无视目标生命护盾造成幻兽三攻150%的绝对伤害，降低所有目标五行等级1级持续到下回合结束并赋予20%易伤，对血量最高的单位额外降低1级五行等级（重复触发独立计算回合，降低五行等级可叠加）对防御最高的单位额外赋予20%易伤，释放幻兽技能造成的伤害每超过单个目标10%血量上限，即可降低目标15%的防御类属性（最大90%），释放技能后，提升己方全体15%攻击力"},
	{9935, 4}: {ID: 28, ItemID: 9935, Step: 4, Name: "龙息烈焰4阶", Desc: "释放烈焰灼烧敌方全体，无视目标生命护盾造成幻兽三攻180%的绝对伤害，对幻象造成伤害提升300%且超出剩余血量可直接斩杀目标，降低所有目标五行等级1级持续到下回合结束并赋予20%易伤，对血量最高的单位额外降低1级五行等级（重复触发独立计算回合，降低五行等级可叠加）对防御最高的单位额外赋予20%易伤，释放幻兽技能造成的伤害每超过单个目标10%血量上限，即可降低目标15%的防御类属性（最大90%），释放技能后，提升己方全体15%攻击力"},
	{10424, 1}: {ID: 29, ItemID: 10424, Step: 1, Name: "万蛇噬心1阶", Desc: "攻击敌方未受噬心毒状态生命上限最低的敌方角色（优先非幻象），造成幻兽三攻90%的绝对伤害，赋予其噬心毒两回合，该状态下受到己方攻击时额外触发一段剧毒，受到幻兽三攻10%的绝对伤害，每受到1次剧毒，下次受到剧毒伤害翻倍，剧毒伤害超过血量上限时，斩杀目标，目标受到该伤害死亡后清除目标噬心毒效果，并将其传染至十字范围内防御最高的未受噬心毒状态的目标上，持续一回合"},
	{10424, 2}: {ID: 30, ItemID: 10424, Step: 2, Name: "万蛇噬心2阶", Desc: "攻击敌方未受噬心毒状态生命上限最低的敌方角色（优先非幻象），造成幻兽三攻90%的绝对伤害，赋予其噬心毒两回合，该状态下受到己方攻击时额外触发一段剧毒，受到幻兽三攻10%的绝对伤害，每受到1次剧毒，下次受到剧毒伤害翻倍，剧毒伤害超过血量上限时，斩杀目标，目标受到该伤害死亡后清除目标噬心毒效果，并将其传染至十字范围内防御最高的未受噬心毒状态的目标上，持续一回合，每通过此方法传染过1次噬心毒，后续全部噬心毒状态下的目标额外攻防概率属性降低5%（最大30%），攻击防御降低15%（最大90%）"},
	{10424, 3}: {ID: 31, ItemID: 10424, Step: 3, Name: "万蛇噬心3阶", Desc: "攻击敌方未受噬心毒状态防御最低及生命上限最低的敌方角色（优先非幻象），造成幻兽三攻90%的绝对伤害，赋予其噬心毒两回合，该状态下受到己方攻击时额外触发一段剧毒，受到幻兽三攻10%的绝对伤害，每受到1次剧毒，下次受到剧毒伤害翻倍，剧毒伤害超过血量上限时，斩杀目标，目标受到该伤害死亡后清除目标噬心毒效果，并将其传染至十字范围内防御最高的未受噬心毒状态的目标上，持续一回合，每通过此方法传染过1次噬心毒，后续全部噬心毒状态下的目标额外攻防概率属性降低5%（最大30%），攻击防御降低15%（最大90%）"},
	{10424, 4}: {ID: 32, ItemID: 10424, Step: 4, Name: "万蛇噬心4阶", Desc: "攻击敌方未受噬心毒状态防御最低及生命上限最低的敌方角色（优先非幻象），造成幻兽三攻90%的绝对伤害，赋予其噬心毒两回合，该状态下受到己方攻击时额外触发一段剧毒，受到幻兽三攻10%的绝对伤害，每受到1次剧毒，下次受到剧毒伤害翻倍，剧毒伤害超过血量上限时，斩杀目标，目标受到该伤害死亡后清除目标噬心毒效果，并将其传染至十字范围内防御最高的未受噬心毒状态的目标上，持续一回合，每通过此方法传染过1次噬心毒，后续全部噬心毒状态下的目标额外攻防概率属性降低5%（最大30%），攻击防御降低15%（最大90%），达到上限后噬心毒续依次永久获得1个封印绝技、封印神通、封印特技、封印法宝，无法获得生命护盾效果"},
	{11056, 1}: {ID: 33, ItemID: 11056, Step: 1, Name: "破邪神目1阶", Desc: "使用神目为每个敌方角色添加识破1回合（阵亡清除）。之后攻击全部敌人造成幻兽三攻120%的绝对伤害附加1回合绝技封印。识破状态下每次出手永久降低2%攻击类属性；若触发额外暴击/额外破击/额外命中，降低2%攻击类额外属性（识破状态丢失后重置，至多以此降低20%）。识破角色回合内首次触发额外暴击/额外破击/额外命中会为释放方提供5点幻兽灵力"},
	{11056, 2}: {ID: 34, ItemID: 11056, Step: 2, Name: "破邪神目2阶", Desc: "使用神目为每个敌方角色添加识破1回合（阵亡清除），重复添加将延长1回合。之后攻击全部敌人造成幻兽三攻120%的绝对伤害附加1回合绝技封印。识破状态下每次出手永久降低3%攻击类属性；若触发额外暴击/额外破击/额外命中，降低3%攻击类额外属性（识破状态丢失后重置，至多以此降低30%）。识破角色回合内首次触发额外暴击/额外破击/额外命中会为释放方提供5点幻兽灵力"},
	{11056, 3}: {ID: 35, ItemID: 11056, Step: 3, Name: "破邪神目3阶", Desc: "使用神目为每个敌方角色添加识破1回合（阵亡清除），重复添加将延长持续回合。之后攻击全部敌人造成幻兽三攻120%的绝对伤害附加1回合绝技封印。识破状态下每次出手永久降低3%攻击类属性；若触发额外暴击/额外破击/额外命中，降低3%攻击类额外属性（识破状态丢失后重置，至多以此降低30%），每次出手降低5%封印加成（识破状态丢失后重置，至多因此技能降低30%）。识破角色回合内首次触发额外暴击/额外破击/额外命中会为释放方提供5点幻兽灵力"},
	{11056, 4}: {ID: 36, ItemID: 11056, Step: 4, Name: "破邪神目4阶", Desc: "使用神目为每个敌方角色添加识破1回合（阵亡清除），重复添加将延长持续回合。之后攻击全部敌人造成幻兽三攻120%的绝对伤害附加1回合绝技封印。敌方此回合内若释放过幻兽技能，则封印敌方幻兽技能至回合结束；若本回合还未释放幻兽技能，则在其释放后封印幻兽技能至回合结束（单场战斗至多封印2次）。识破状态下每次出手永久降低3%攻击类属性；若触发额外暴击/额外破击/额外命中，降低3%攻击类额外属性（识破状态丢失后重置，至多以此降低30%），每次出手降低5%封印加成（识破状态丢失后重置，至多因此技能降低30%）。识破角色回合内首次触发额外暴击/额外破击/额外命中会为释放方提供5点幻兽灵力"},
}

var EudemonsPassiveSkillMeta = map[[2]int32]EudemonsSkillMeta{
	{8896, 1}: {ID: 1, ItemID: 8896, Step: 1, Name: "山海·嗜杀1阶", Desc: "若己方击杀目标（含复活），可获得5点灵力"},
	{8896, 2}: {ID: 2, ItemID: 8896, Step: 2, Name: "山海·嗜杀2阶", Desc: "若己方击杀目标（含复活），可获得7点灵力"},
	{8896, 3}: {ID: 3, ItemID: 8896, Step: 3, Name: "山海·嗜杀3阶", Desc: "若己方击杀目标（含复活），可获得9点灵力"},
	{8896, 4}: {ID: 4, ItemID: 8896, Step: 4, Name: "山海·嗜杀4阶", Desc: "若己方击杀目标（含复活），可获得10点灵力，若目标离场还可额外获得10点灵力"},
	{8897, 1}: {ID: 5, ItemID: 8897, Step: 1, Name: "山海·转生1阶", Desc: "己方角色每次被击杀复活时，可获得10点灵力"},
	{8897, 2}: {ID: 6, ItemID: 8897, Step: 2, Name: "山海·转生2阶", Desc: "己方角色每次被击杀复活时，可获得12点灵力"},
	{8897, 3}: {ID: 7, ItemID: 8897, Step: 3, Name: "山海·转生3阶", Desc: "己方角色每次被击杀复活时，可获得15点灵力"},
	{8897, 4}: {ID: 8, ItemID: 8897, Step: 4, Name: "山海·转生4阶", Desc: "己方角色每次被击杀复活时，可获得20点灵力"},
	{8898, 1}: {ID: 9, ItemID: 8898, Step: 1, Name: "山海·封印1阶", Desc: "幻兽释放技能时，有50%概率额外封印随机一个目标神通一回合"},
	{8898, 2}: {ID: 10, ItemID: 8898, Step: 2, Name: "山海·封印2阶", Desc: "幻兽释放技能时，有70%概率额外封印随机一个目标神通一回合"},
	{8898, 3}: {ID: 11, ItemID: 8898, Step: 3, Name: "山海·封印3阶", Desc: "幻兽释放技能时，额外封印随机一个目标神通一回合"},
	{8898, 4}: {ID: 12, ItemID: 8898, Step: 4, Name: "山海·封印4阶", Desc: "幻兽释放技能时，额外封印随机一个目标神通一回合，并有50%概率额外封印一个目标特技一回合"},
	{8899, 1}: {ID: 13, ItemID: 8899, Step: 1, Name: "山海·强击1阶", Desc: "幻兽释放技能时，幻兽的攻击类属性额外提升10%"},
	{8899, 2}: {ID: 14, ItemID: 8899, Step: 2, Name: "山海·强击2阶", Desc: "幻兽释放技能时，幻兽的全属性额外提升10%"},
	{8899, 3}: {ID: 15, ItemID: 8899, Step: 3, Name: "山海·强击3阶", Desc: "幻兽释放技能时，幻兽的全属性额外提升20%"},
	{8899, 4}: {ID: 16, ItemID: 8899, Step: 4, Name: "山海·强击4阶", Desc: "幻兽释放技能时，幻兽的全属性额外提升20%，且幻兽造成的全部伤害提升40%"},
	{8900, 1}: {ID: 17, ItemID: 8900, Step: 1, Name: "山海·巧击1阶", Desc: "己方角色每次普通攻击时可获得1点灵力"},
	{8900, 2}: {ID: 18, ItemID: 8900, Step: 2, Name: "山海·巧击2阶", Desc: "己方角色每次普通攻击时，可获得2点灵力"},
	{8900, 3}: {ID: 19, ItemID: 8900, Step: 3, Name: "山海·巧击3阶", Desc: "己方角色每次普通攻击时，可获得2点灵力，并有50%概率再额外获得1点灵力"},
	{8900, 4}: {ID: 20, ItemID: 8900, Step: 4, Name: "山海·巧击4阶", Desc: "己方角色每次普通攻击时，可获得3点灵力"},
	{9363, 1}: {ID: 21, ItemID: 9363, Step: 1, Name: "幻兽·瞬影1阶", Desc: "己方角色每次触发闪避时（含额外闪避），降低对方幻兽1点灵力"},
	{9363, 2}: {ID: 22, ItemID: 9363, Step: 2, Name: "幻兽·瞬影2阶", Desc: "己方角色每次触发闪避时（含额外闪避），偷取对方幻兽1点灵力"},
	{9363, 3}: {ID: 23, ItemID: 9363, Step: 3, Name: "幻兽·瞬影3阶", Desc: "己方角色每次触发闪避时（含额外闪避），偷取对方幻兽1点灵力，幻兽发动技能后己方全体获得10%额外闪避持续到回合结束"},
	{9363, 4}: {ID: 24, ItemID: 9363, Step: 4, Name: "幻兽·瞬影4阶", Desc: "己方角色每次触发闪避时（含额外闪避），偷取对方幻兽2点灵力，幻兽发动技能后己方全体获得10%额外闪避持续到回合结束"},
	{9473, 1}: {ID: 25, ItemID: 9473, Step: 1, Name: "幻兽·极光1阶", Desc: "幻兽可额外获得装备的宝石总阶级1/3的百分比伤害提升，释放任意幻兽绝技后，将剩余20点灵力"},
	{9473, 2}: {ID: 26, ItemID: 9473, Step: 2, Name: "幻兽·极光2阶", Desc: "幻兽可额外获得装备的宝石总阶级1/3的百分比伤害提升，并可降低所有命中目标装备的宝石总阶级1/30的防御类属性及生命上限，释放任意幻兽绝技后，将剩余25点灵力"},
	{9473, 3}: {ID: 27, ItemID: 9473, Step: 3, Name: "幻兽·极光3阶", Desc: "幻兽可额外获得装备的宝石总阶级1/3的百分比伤害提升，并可降低所有命中目标装备的宝石总阶级1/25的防御类属性及生命上限，释放任意幻兽绝技后，将剩余30点灵力"},
	{9473, 4}: {ID: 28, ItemID: 9473, Step: 4, Name: "幻兽·极光4阶", Desc: "幻兽可额外获得装备的宝石总阶级1/3的百分比伤害提升，并可降低所有命中目标装备的宝石总阶级1/20的防御类属性及生命上限，释放任意幻兽绝技后，将剩余35点灵力"},
	{9936, 1}: {ID: 29, ItemID: 9936, Step: 1, Name: "幻兽·激怒1阶", Desc: "每击杀敌方一个目标（含幻象与复活），可降低对方幻兽10点灵力"},
	{9936, 2}: {ID: 30, ItemID: 9936, Step: 2, Name: "幻兽·激怒2阶", Desc: "每击杀敌方一个目标（含幻象与复活），可降低对方幻兽10点灵力，击杀目标后可提升己方根据装备的宝石总阶级1/30百分比的攻击类属性"},
	{9936, 3}: {ID: 31, ItemID: 9936, Step: 3, Name: "幻兽·激怒3阶", Desc: "每击杀敌方一个目标（含幻象与复活），可降低对方幻兽15点灵力，击杀目标后可提升己方根据装备的宝石总阶级1/25百分比的攻击类属性"},
	{9936, 4}: {ID: 32, ItemID: 9936, Step: 4, Name: "幻兽·激怒4阶", Desc: "每击杀敌方一个目标（含幻象与复活），可降低对方幻兽15点灵力，击杀目标后可提升己方根据装备的宝石总阶级1/20百分比的攻击类属性，幻兽发动技能后己方全体获得10%额外命中持续到回合结束"},
	{10425, 1}: {ID: 33, ItemID: 10425, Step: 1, Name: "幻兽·灵动1阶", Desc: "释放幻兽技能后，15%概率可再次释放一次相同的幻兽技能"},
	{10425, 2}: {ID: 34, ItemID: 10425, Step: 2, Name: "幻兽·灵动2阶", Desc: "释放幻兽技能后，30%概率可再次释放一次相同的幻兽技能"},
	{10425, 3}: {ID: 35, ItemID: 10425, Step: 3, Name: "幻兽·灵动3阶", Desc: "释放幻兽技能后，45%概率可再次释放一次相同的幻兽技能"},
	{10425, 4}: {ID: 36, ItemID: 10425, Step: 4, Name: "幻兽·灵动4阶", Desc: "释放幻兽技能后，60%概率可再次释放一次相同的幻兽技能"},
	{11057, 1}: {ID: 37, ItemID: 11057, Step: 1, Name: "幻兽·砥砺1阶", Desc: "己方非幻象角色每回合内首次受到敌方幻兽技能攻击（幻兽普攻除外）获得2点幻兽灵力"},
	{11057, 2}: {ID: 38, ItemID: 11057, Step: 2, Name: "幻兽·砥砺2阶", Desc: "己方非幻象回合内首次受到敌方幻兽技能攻击（幻兽普攻除外）获得3点幻兽灵力，并在回合内临时提升己方装备幻兽灵玉总阶数1/20百分比的防御类额外属性"},
	{11057, 3}: {ID: 39, ItemID: 11057, Step: 3, Name: "幻兽·砥砺3阶", Desc: "己方非幻象角色回合内首次受到敌方幻兽技能攻击（幻兽普攻除外）获得5点幻兽灵力，并在回合内临时提升己方装备幻兽灵玉总阶数1/15百分比的防御类额外属性"},
	{11057, 4}: {ID: 40, ItemID: 11057, Step: 4, Name: "幻兽·砥砺4阶", Desc: "己方非幻象角色回合内前2次受到敌方幻兽技能攻击（幻兽普攻除外）获得5点幻兽灵力，并在回合内临时提升己方装备幻兽灵玉总阶数1/15百分比的防御类额外属性（可叠加2次）"},
}

var EudemonsSkinNames = map[int32]string{
	1: "九尾",
	2: "祸斗",
	3: "青鸾1号",
	4: "青鸾2号",
	5: "青鸾3号",
	6: "青鸾4号",
	7: "青鸾5号",
	8: "青鸾6号",
	9: "青鸾7号",
	10: "青鸾8号",
	11: "青鸾9号",
	12: "青鸾10号",
	13: "青鸾11号",
	14: "青鸾12号",
	15: "青鸾13号",
	16: "青鸾14号",
	17: "青鸾15号",
	18: "青鸾16号",
	19: "青鸾17号",
	20: "青鸾18号",
	21: "青鸾19号",
	22: "青鸾20号",
	23: "青鸾21号",
	24: "青鸾22号",
	25: "青鸾23号",
	26: "青鸾24号",
	27: "青鸾25号",
	28: "青鸾26号",
	29: "青鸾27号",
	30: "青鸾28号",
	31: "青鸾29号",
	32: "青鸾30号",
	33: "辰龙1号",
	34: "辰龙2号",
	35: "辰龙3号",
	36: "辰龙4号",
	37: "辰龙5号",
	38: "辰龙6号",
	39: "辰龙7号",
	40: "辰龙8号",
	41: "辰龙9号",
	42: "辰龙10号",
	43: "辰龙11号",
	44: "辰龙12号",
	45: "辰龙13号",
	46: "辰龙14号",
	47: "辰龙15号",
	48: "辰龙16号",
	49: "辰龙17号",
	50: "辰龙18号",
	51: "辰龙19号",
	52: "辰龙20号",
	53: "辰龙21号",
	54: "辰龙22号",
	55: "辰龙23号",
	56: "辰龙24号",
	57: "辰龙25号",
	58: "辰龙26号",
	59: "辰龙27号",
	60: "辰龙28号",
	61: "辰龙29号",
	62: "辰龙30号",
	63: "巳蛇1号",
	64: "巳蛇2号",
	65: "巳蛇3号",
	66: "巳蛇4号",
	67: "巳蛇5号",
	68: "巳蛇6号",
	69: "巳蛇7号",
	70: "巳蛇8号",
	71: "巳蛇9号",
	72: "巳蛇10号",
	73: "巳蛇11号",
	74: "巳蛇12号",
	75: "巳蛇13号",
	76: "巳蛇14号",
	77: "巳蛇15号",
	78: "巳蛇16号",
	79: "巳蛇17号",
	80: "巳蛇18号",
	81: "巳蛇19号",
	82: "巳蛇20号",
	83: "巳蛇21号",
	84: "巳蛇22号",
	85: "巳蛇23号",
	86: "巳蛇24号",
	87: "巳蛇25号",
	88: "巳蛇26号",
	89: "巳蛇27号",
	90: "巳蛇28号",
	91: "巳蛇29号",
	92: "巳蛇30号",
	93: "白泽1号",
	94: "白泽2号",
	95: "白泽3号",
	96: "白泽4号",
	97: "白泽5号",
	98: "白泽6号",
	99: "白泽7号",
	100: "白泽8号",
	101: "白泽9号",
	102: "白泽10号",
	103: "白泽11号",
	104: "白泽12号",
	105: "白泽13号",
	106: "白泽14号",
	107: "白泽15号",
	108: "白泽16号",
	109: "白泽17号",
	110: "白泽18号",
	111: "白泽19号",
	112: "白泽20号",
	113: "白泽21号",
	114: "白泽22号",
	115: "白泽23号",
	116: "白泽24号",
	117: "白泽25号",
	118: "白泽26号",
	119: "白泽27号",
	120: "白泽28号",
	121: "白泽29号",
	122: "白泽30号",
}

type EudemonsSkillStepThreshold struct {
	Step       int32
	StoneLevel int32
}

var EudemonsBeastSkillSteps = []EudemonsSkillStepThreshold{
	{Step: 1, StoneLevel: 0},
	{Step: 2, StoneLevel: 120},
	{Step: 3, StoneLevel: 160},
	{Step: 4, StoneLevel: 180},
}

var EudemonsPassiveSkillSteps = []EudemonsSkillStepThreshold{
	{Step: 1, StoneLevel: 0},
	{Step: 2, StoneLevel: 100},
	{Step: 3, StoneLevel: 140},
	{Step: 4, StoneLevel: 170},
}

// PhantomGemAttr 单条幻兽宝石属性 (PhantomGemTypeData.ArrPhantomGemStepData)。
type PhantomGemAttr struct {
	AttrID   int32
	AttrType int32 // 1=固定值, 2=十分比(val/10 + %)
	AttrVal  int32
}

var PhantomGemStepAttrs = map[[2]int32][]PhantomGemAttr{
	{1, 1}: {{AttrID: 1, AttrType: 1, AttrVal: 16849}},
	{1, 2}: {{AttrID: 1, AttrType: 1, AttrVal: 33699}},
	{1, 3}: {{AttrID: 1, AttrType: 1, AttrVal: 67398}},
	{1, 4}: {{AttrID: 1, AttrType: 1, AttrVal: 134796}},
	{1, 5}: {{AttrID: 1, AttrType: 1, AttrVal: 242633}},
	{1, 6}: {{AttrID: 1, AttrType: 1, AttrVal: 431349}},
	{1, 7}: {{AttrID: 1, AttrType: 1, AttrVal: 485268}, {AttrID: 58, AttrType: 2, AttrVal: 6}},
	{1, 8}: {{AttrID: 1, AttrType: 1, AttrVal: 582323}, {AttrID: 58, AttrType: 2, AttrVal: 9}},
	{1, 9}: {{AttrID: 1, AttrType: 1, AttrVal: 698788}, {AttrID: 58, AttrType: 2, AttrVal: 14}},
	{1, 10}: {{AttrID: 1, AttrType: 1, AttrVal: 838546}, {AttrID: 58, AttrType: 2, AttrVal: 21}},
	{1, 11}: {{AttrID: 1, AttrType: 1, AttrVal: 1006256}, {AttrID: 58, AttrType: 2, AttrVal: 32}},
	{1, 12}: {{AttrID: 1, AttrType: 1, AttrVal: 1207507}, {AttrID: 58, AttrType: 2, AttrVal: 48}},
	{1, 13}: {{AttrID: 1, AttrType: 1, AttrVal: 1449009}, {AttrID: 58, AttrType: 2, AttrVal: 72}},
	{1, 14}: {{AttrID: 1, AttrType: 1, AttrVal: 1738812}, {AttrID: 58, AttrType: 2, AttrVal: 108}},
	{1, 15}: {{AttrID: 1, AttrType: 1, AttrVal: 2086575}, {AttrID: 58, AttrType: 2, AttrVal: 162}},
	{2, 1}: {{AttrID: 67, AttrType: 1, AttrVal: 3931}},
	{2, 2}: {{AttrID: 67, AttrType: 1, AttrVal: 7863}},
	{2, 3}: {{AttrID: 67, AttrType: 1, AttrVal: 15726}},
	{2, 4}: {{AttrID: 67, AttrType: 1, AttrVal: 31452}},
	{2, 5}: {{AttrID: 67, AttrType: 1, AttrVal: 56613}},
	{2, 6}: {{AttrID: 67, AttrType: 1, AttrVal: 100647}},
	{2, 7}: {{AttrID: 67, AttrType: 1, AttrVal: 120776}, {AttrID: 68, AttrType: 2, AttrVal: 7}},
	{2, 8}: {{AttrID: 67, AttrType: 1, AttrVal: 144932}, {AttrID: 68, AttrType: 2, AttrVal: 11}},
	{2, 9}: {{AttrID: 67, AttrType: 1, AttrVal: 173920}, {AttrID: 68, AttrType: 2, AttrVal: 16}},
	{2, 10}: {{AttrID: 67, AttrType: 1, AttrVal: 208704}, {AttrID: 68, AttrType: 2, AttrVal: 24}},
	{2, 11}: {{AttrID: 67, AttrType: 1, AttrVal: 250444}, {AttrID: 68, AttrType: 2, AttrVal: 37}},
	{2, 12}: {{AttrID: 67, AttrType: 1, AttrVal: 300534}, {AttrID: 68, AttrType: 2, AttrVal: 55}},
	{2, 13}: {{AttrID: 67, AttrType: 1, AttrVal: 360641}, {AttrID: 68, AttrType: 2, AttrVal: 82}},
	{2, 14}: {{AttrID: 67, AttrType: 1, AttrVal: 432770}, {AttrID: 68, AttrType: 2, AttrVal: 124}},
	{2, 15}: {{AttrID: 67, AttrType: 1, AttrVal: 519324}, {AttrID: 68, AttrType: 2, AttrVal: 185}},
	{3, 1}: {{AttrID: 69, AttrType: 1, AttrVal: 3931}},
	{3, 2}: {{AttrID: 69, AttrType: 1, AttrVal: 7863}},
	{3, 3}: {{AttrID: 69, AttrType: 1, AttrVal: 15726}},
	{3, 4}: {{AttrID: 69, AttrType: 1, AttrVal: 31452}},
	{3, 5}: {{AttrID: 69, AttrType: 1, AttrVal: 56613}},
	{3, 6}: {{AttrID: 69, AttrType: 1, AttrVal: 100647}},
	{3, 7}: {{AttrID: 69, AttrType: 1, AttrVal: 120776}, {AttrID: 70, AttrType: 2, AttrVal: 7}},
	{3, 8}: {{AttrID: 69, AttrType: 1, AttrVal: 144932}, {AttrID: 70, AttrType: 2, AttrVal: 11}},
	{3, 9}: {{AttrID: 69, AttrType: 1, AttrVal: 173920}, {AttrID: 70, AttrType: 2, AttrVal: 16}},
	{3, 10}: {{AttrID: 69, AttrType: 1, AttrVal: 208704}, {AttrID: 70, AttrType: 2, AttrVal: 24}},
	{3, 11}: {{AttrID: 69, AttrType: 1, AttrVal: 250444}, {AttrID: 70, AttrType: 2, AttrVal: 37}},
	{3, 12}: {{AttrID: 69, AttrType: 1, AttrVal: 300534}, {AttrID: 70, AttrType: 2, AttrVal: 55}},
	{3, 13}: {{AttrID: 69, AttrType: 1, AttrVal: 360641}, {AttrID: 70, AttrType: 2, AttrVal: 82}},
	{3, 14}: {{AttrID: 69, AttrType: 1, AttrVal: 432770}, {AttrID: 70, AttrType: 2, AttrVal: 124}},
	{3, 15}: {{AttrID: 69, AttrType: 1, AttrVal: 519324}, {AttrID: 70, AttrType: 2, AttrVal: 185}},
	{4, 1}: {{AttrID: 10, AttrType: 1, AttrVal: 330}},
	{4, 2}: {{AttrID: 10, AttrType: 1, AttrVal: 496}},
	{4, 3}: {{AttrID: 10, AttrType: 1, AttrVal: 744}},
	{4, 4}: {{AttrID: 10, AttrType: 1, AttrVal: 1005}},
	{4, 5}: {{AttrID: 10, AttrType: 1, AttrVal: 1340}},
	{4, 6}: {{AttrID: 10, AttrType: 1, AttrVal: 1759}},
	{4, 7}: {{AttrID: 10, AttrType: 1, AttrVal: 1810}, {AttrID: 73, AttrType: 2, AttrVal: 10}},
	{4, 8}: {{AttrID: 10, AttrType: 1, AttrVal: 2172}, {AttrID: 73, AttrType: 2, AttrVal: 15}},
	{4, 9}: {{AttrID: 10, AttrType: 1, AttrVal: 2607}, {AttrID: 73, AttrType: 2, AttrVal: 23}},
	{4, 10}: {{AttrID: 10, AttrType: 1, AttrVal: 3129}, {AttrID: 73, AttrType: 2, AttrVal: 34}},
	{4, 11}: {{AttrID: 10, AttrType: 1, AttrVal: 3756}, {AttrID: 73, AttrType: 2, AttrVal: 51}},
	{4, 12}: {{AttrID: 10, AttrType: 1, AttrVal: 4507}, {AttrID: 73, AttrType: 2, AttrVal: 77}},
	{4, 13}: {{AttrID: 10, AttrType: 1, AttrVal: 5409}, {AttrID: 73, AttrType: 2, AttrVal: 115}},
	{4, 14}: {{AttrID: 10, AttrType: 1, AttrVal: 6491}, {AttrID: 73, AttrType: 2, AttrVal: 173}},
	{4, 15}: {{AttrID: 10, AttrType: 1, AttrVal: 7789}, {AttrID: 73, AttrType: 2, AttrVal: 260}},
	{5, 1}: {{AttrID: 14, AttrType: 1, AttrVal: 330}},
	{5, 2}: {{AttrID: 14, AttrType: 1, AttrVal: 496}},
	{5, 3}: {{AttrID: 14, AttrType: 1, AttrVal: 744}},
	{5, 4}: {{AttrID: 14, AttrType: 1, AttrVal: 1005}},
	{5, 5}: {{AttrID: 14, AttrType: 1, AttrVal: 1340}},
	{5, 6}: {{AttrID: 14, AttrType: 1, AttrVal: 1759}},
	{5, 7}: {{AttrID: 14, AttrType: 1, AttrVal: 1810}, {AttrID: 75, AttrType: 2, AttrVal: 10}},
	{5, 8}: {{AttrID: 14, AttrType: 1, AttrVal: 2172}, {AttrID: 75, AttrType: 2, AttrVal: 15}},
	{5, 9}: {{AttrID: 14, AttrType: 1, AttrVal: 2607}, {AttrID: 75, AttrType: 2, AttrVal: 23}},
	{5, 10}: {{AttrID: 14, AttrType: 1, AttrVal: 3129}, {AttrID: 75, AttrType: 2, AttrVal: 34}},
	{5, 11}: {{AttrID: 14, AttrType: 1, AttrVal: 3756}, {AttrID: 75, AttrType: 2, AttrVal: 51}},
	{5, 12}: {{AttrID: 14, AttrType: 1, AttrVal: 4507}, {AttrID: 75, AttrType: 2, AttrVal: 77}},
	{5, 13}: {{AttrID: 14, AttrType: 1, AttrVal: 5409}, {AttrID: 75, AttrType: 2, AttrVal: 115}},
	{5, 14}: {{AttrID: 14, AttrType: 1, AttrVal: 6491}, {AttrID: 75, AttrType: 2, AttrVal: 173}},
	{5, 15}: {{AttrID: 14, AttrType: 1, AttrVal: 7789}, {AttrID: 75, AttrType: 2, AttrVal: 260}},
	{6, 1}: {{AttrID: 24, AttrType: 1, AttrVal: 1179}},
	{6, 2}: {{AttrID: 24, AttrType: 1, AttrVal: 2358}},
	{6, 3}: {{AttrID: 24, AttrType: 1, AttrVal: 4717}},
	{6, 4}: {{AttrID: 24, AttrType: 1, AttrVal: 9435}},
	{6, 5}: {{AttrID: 24, AttrType: 1, AttrVal: 18870}},
	{6, 6}: {{AttrID: 24, AttrType: 1, AttrVal: 33967}},
	{6, 7}: {{AttrID: 24, AttrType: 1, AttrVal: 36232}, {AttrID: 46, AttrType: 2, AttrVal: 6}},
	{6, 8}: {{AttrID: 24, AttrType: 1, AttrVal: 43479}, {AttrID: 46, AttrType: 2, AttrVal: 9}},
	{6, 9}: {{AttrID: 24, AttrType: 1, AttrVal: 52175}, {AttrID: 46, AttrType: 2, AttrVal: 14}},
	{6, 10}: {{AttrID: 24, AttrType: 1, AttrVal: 62610}, {AttrID: 46, AttrType: 2, AttrVal: 21}},
	{6, 11}: {{AttrID: 24, AttrType: 1, AttrVal: 75132}, {AttrID: 46, AttrType: 2, AttrVal: 31}},
	{6, 12}: {{AttrID: 24, AttrType: 1, AttrVal: 90160}, {AttrID: 46, AttrType: 2, AttrVal: 46}},
	{6, 13}: {{AttrID: 24, AttrType: 1, AttrVal: 108192}, {AttrID: 46, AttrType: 2, AttrVal: 69}},
	{6, 14}: {{AttrID: 24, AttrType: 1, AttrVal: 129831}, {AttrID: 46, AttrType: 2, AttrVal: 104}},
	{6, 15}: {{AttrID: 24, AttrType: 1, AttrVal: 155797}, {AttrID: 46, AttrType: 2, AttrVal: 156}},
	{7, 1}: {{AttrID: 9, AttrType: 1, AttrVal: 330}},
	{7, 2}: {{AttrID: 9, AttrType: 1, AttrVal: 496}},
	{7, 3}: {{AttrID: 9, AttrType: 1, AttrVal: 744}},
	{7, 4}: {{AttrID: 9, AttrType: 1, AttrVal: 1005}},
	{7, 5}: {{AttrID: 9, AttrType: 1, AttrVal: 1340}},
	{7, 6}: {{AttrID: 9, AttrType: 1, AttrVal: 1759}},
	{7, 7}: {{AttrID: 9, AttrType: 1, AttrVal: 1810}, {AttrID: 77, AttrType: 2, AttrVal: 10}},
	{7, 8}: {{AttrID: 9, AttrType: 1, AttrVal: 2172}, {AttrID: 77, AttrType: 2, AttrVal: 15}},
	{7, 9}: {{AttrID: 9, AttrType: 1, AttrVal: 2607}, {AttrID: 77, AttrType: 2, AttrVal: 23}},
	{7, 10}: {{AttrID: 9, AttrType: 1, AttrVal: 3129}, {AttrID: 77, AttrType: 2, AttrVal: 34}},
	{7, 11}: {{AttrID: 9, AttrType: 1, AttrVal: 3756}, {AttrID: 77, AttrType: 2, AttrVal: 51}},
	{7, 12}: {{AttrID: 9, AttrType: 1, AttrVal: 4507}, {AttrID: 77, AttrType: 2, AttrVal: 77}},
	{7, 13}: {{AttrID: 9, AttrType: 1, AttrVal: 5409}, {AttrID: 77, AttrType: 2, AttrVal: 115}},
	{7, 14}: {{AttrID: 9, AttrType: 1, AttrVal: 6491}, {AttrID: 77, AttrType: 2, AttrVal: 173}},
	{7, 15}: {{AttrID: 9, AttrType: 1, AttrVal: 7789}, {AttrID: 77, AttrType: 2, AttrVal: 260}},
	{8, 1}: {{AttrID: 71, AttrType: 2, AttrVal: 13}},
	{8, 2}: {{AttrID: 71, AttrType: 2, AttrVal: 20}},
	{8, 3}: {{AttrID: 71, AttrType: 2, AttrVal: 30}},
	{8, 4}: {{AttrID: 71, AttrType: 2, AttrVal: 40}},
	{8, 5}: {{AttrID: 71, AttrType: 2, AttrVal: 54}},
	{8, 6}: {{AttrID: 71, AttrType: 2, AttrVal: 70}},
	{8, 7}: {{AttrID: 71, AttrType: 2, AttrVal: 91}, {AttrID: 72, AttrType: 2, AttrVal: 10}},
	{8, 8}: {{AttrID: 71, AttrType: 2, AttrVal: 109}, {AttrID: 72, AttrType: 2, AttrVal: 15}},
	{8, 9}: {{AttrID: 71, AttrType: 2, AttrVal: 130}, {AttrID: 72, AttrType: 2, AttrVal: 23}},
	{8, 10}: {{AttrID: 71, AttrType: 2, AttrVal: 143}, {AttrID: 72, AttrType: 2, AttrVal: 38}},
	{8, 11}: {{AttrID: 71, AttrType: 2, AttrVal: 157}, {AttrID: 72, AttrType: 2, AttrVal: 64}},
	{8, 12}: {{AttrID: 71, AttrType: 2, AttrVal: 188}, {AttrID: 72, AttrType: 2, AttrVal: 96}},
	{8, 13}: {{AttrID: 71, AttrType: 2, AttrVal: 225}, {AttrID: 72, AttrType: 2, AttrVal: 144}},
	{8, 14}: {{AttrID: 71, AttrType: 2, AttrVal: 270}, {AttrID: 72, AttrType: 2, AttrVal: 216}},
	{8, 15}: {{AttrID: 71, AttrType: 2, AttrVal: 325}, {AttrID: 72, AttrType: 2, AttrVal: 325}},
	{9, 1}: {{AttrID: 79, AttrType: 2, AttrVal: 13}},
	{9, 2}: {{AttrID: 79, AttrType: 2, AttrVal: 20}},
	{9, 3}: {{AttrID: 79, AttrType: 2, AttrVal: 30}},
	{9, 4}: {{AttrID: 79, AttrType: 2, AttrVal: 40}},
	{9, 5}: {{AttrID: 79, AttrType: 2, AttrVal: 54}},
	{9, 6}: {{AttrID: 79, AttrType: 2, AttrVal: 70}},
	{9, 7}: {{AttrID: 79, AttrType: 2, AttrVal: 91}, {AttrID: 44, AttrType: 2, AttrVal: 10}},
	{9, 8}: {{AttrID: 79, AttrType: 2, AttrVal: 109}, {AttrID: 44, AttrType: 2, AttrVal: 15}},
	{9, 9}: {{AttrID: 79, AttrType: 2, AttrVal: 130}, {AttrID: 44, AttrType: 2, AttrVal: 23}},
	{9, 10}: {{AttrID: 79, AttrType: 2, AttrVal: 143}, {AttrID: 44, AttrType: 2, AttrVal: 38}},
	{9, 11}: {{AttrID: 79, AttrType: 2, AttrVal: 157}, {AttrID: 44, AttrType: 2, AttrVal: 64}},
	{9, 12}: {{AttrID: 79, AttrType: 2, AttrVal: 188}, {AttrID: 44, AttrType: 2, AttrVal: 96}},
	{9, 13}: {{AttrID: 79, AttrType: 2, AttrVal: 225}, {AttrID: 44, AttrType: 2, AttrVal: 144}},
	{9, 14}: {{AttrID: 79, AttrType: 2, AttrVal: 270}, {AttrID: 44, AttrType: 2, AttrVal: 216}},
	{9, 15}: {{AttrID: 79, AttrType: 2, AttrVal: 325}, {AttrID: 44, AttrType: 2, AttrVal: 325}},
	{10, 1}: {{AttrID: 8, AttrType: 1, AttrVal: 330}},
	{10, 2}: {{AttrID: 8, AttrType: 1, AttrVal: 496}},
	{10, 3}: {{AttrID: 8, AttrType: 1, AttrVal: 744}},
	{10, 4}: {{AttrID: 8, AttrType: 1, AttrVal: 1005}},
	{10, 5}: {{AttrID: 8, AttrType: 1, AttrVal: 1340}},
	{10, 6}: {{AttrID: 8, AttrType: 1, AttrVal: 1759}},
	{10, 7}: {{AttrID: 8, AttrType: 1, AttrVal: 1810}, {AttrID: 74, AttrType: 2, AttrVal: 10}},
	{10, 8}: {{AttrID: 8, AttrType: 1, AttrVal: 2172}, {AttrID: 74, AttrType: 2, AttrVal: 15}},
	{10, 9}: {{AttrID: 8, AttrType: 1, AttrVal: 2607}, {AttrID: 74, AttrType: 2, AttrVal: 23}},
	{10, 10}: {{AttrID: 8, AttrType: 1, AttrVal: 3129}, {AttrID: 74, AttrType: 2, AttrVal: 34}},
	{10, 11}: {{AttrID: 8, AttrType: 1, AttrVal: 3756}, {AttrID: 74, AttrType: 2, AttrVal: 51}},
	{10, 12}: {{AttrID: 8, AttrType: 1, AttrVal: 4507}, {AttrID: 74, AttrType: 2, AttrVal: 77}},
	{10, 13}: {{AttrID: 8, AttrType: 1, AttrVal: 5409}, {AttrID: 74, AttrType: 2, AttrVal: 115}},
	{10, 14}: {{AttrID: 8, AttrType: 1, AttrVal: 6491}, {AttrID: 74, AttrType: 2, AttrVal: 173}},
	{10, 15}: {{AttrID: 8, AttrType: 1, AttrVal: 7789}, {AttrID: 74, AttrType: 2, AttrVal: 260}},
	{11, 1}: {{AttrID: 11, AttrType: 1, AttrVal: 330}},
	{11, 2}: {{AttrID: 11, AttrType: 1, AttrVal: 496}},
	{11, 3}: {{AttrID: 11, AttrType: 1, AttrVal: 744}},
	{11, 4}: {{AttrID: 11, AttrType: 1, AttrVal: 1005}},
	{11, 5}: {{AttrID: 11, AttrType: 1, AttrVal: 1340}},
	{11, 6}: {{AttrID: 11, AttrType: 1, AttrVal: 1759}},
	{11, 7}: {{AttrID: 11, AttrType: 1, AttrVal: 1810}, {AttrID: 76, AttrType: 2, AttrVal: 10}},
	{11, 8}: {{AttrID: 11, AttrType: 1, AttrVal: 2172}, {AttrID: 76, AttrType: 2, AttrVal: 15}},
	{11, 9}: {{AttrID: 11, AttrType: 1, AttrVal: 2607}, {AttrID: 76, AttrType: 2, AttrVal: 23}},
	{11, 10}: {{AttrID: 11, AttrType: 1, AttrVal: 3129}, {AttrID: 76, AttrType: 2, AttrVal: 34}},
	{11, 11}: {{AttrID: 11, AttrType: 1, AttrVal: 3756}, {AttrID: 76, AttrType: 2, AttrVal: 51}},
	{11, 12}: {{AttrID: 11, AttrType: 1, AttrVal: 4507}, {AttrID: 76, AttrType: 2, AttrVal: 77}},
	{11, 13}: {{AttrID: 11, AttrType: 1, AttrVal: 5409}, {AttrID: 76, AttrType: 2, AttrVal: 115}},
	{11, 14}: {{AttrID: 11, AttrType: 1, AttrVal: 6491}, {AttrID: 76, AttrType: 2, AttrVal: 173}},
	{11, 15}: {{AttrID: 11, AttrType: 1, AttrVal: 7789}, {AttrID: 76, AttrType: 2, AttrVal: 260}},
	{12, 1}: {{AttrID: 13, AttrType: 1, AttrVal: 330}},
	{12, 2}: {{AttrID: 13, AttrType: 1, AttrVal: 496}},
	{12, 3}: {{AttrID: 13, AttrType: 1, AttrVal: 744}},
	{12, 4}: {{AttrID: 13, AttrType: 1, AttrVal: 1005}},
	{12, 5}: {{AttrID: 13, AttrType: 1, AttrVal: 1340}},
	{12, 6}: {{AttrID: 13, AttrType: 1, AttrVal: 1759}},
	{12, 7}: {{AttrID: 13, AttrType: 1, AttrVal: 1810}, {AttrID: 78, AttrType: 2, AttrVal: 10}},
	{12, 8}: {{AttrID: 13, AttrType: 1, AttrVal: 2172}, {AttrID: 78, AttrType: 2, AttrVal: 15}},
	{12, 9}: {{AttrID: 13, AttrType: 1, AttrVal: 2607}, {AttrID: 78, AttrType: 2, AttrVal: 23}},
	{12, 10}: {{AttrID: 13, AttrType: 1, AttrVal: 3129}, {AttrID: 78, AttrType: 2, AttrVal: 34}},
	{12, 11}: {{AttrID: 13, AttrType: 1, AttrVal: 3756}, {AttrID: 78, AttrType: 2, AttrVal: 51}},
	{12, 12}: {{AttrID: 13, AttrType: 1, AttrVal: 4507}, {AttrID: 78, AttrType: 2, AttrVal: 77}},
	{12, 13}: {{AttrID: 13, AttrType: 1, AttrVal: 5409}, {AttrID: 78, AttrType: 2, AttrVal: 115}},
	{12, 14}: {{AttrID: 13, AttrType: 1, AttrVal: 6491}, {AttrID: 78, AttrType: 2, AttrVal: 173}},
	{12, 15}: {{AttrID: 13, AttrType: 1, AttrVal: 7789}, {AttrID: 78, AttrType: 2, AttrVal: 260}},
}

// EudemonsStoneMeridianMeta 对应 EudemonsStoneTypeData.objMeridians (灵枢宝位 5 经脉)。
type EudemonsStoneMeridianMeta struct {
	ID   int32
	Sign string
	Name string
}

var EudemonsStoneMeridiansMeta = []EudemonsStoneMeridianMeta{
	{ID: 1, Sign: "jin", Name: "魄金灵枢"},
	{ID: 2, Sign: "mu", Name: "魂木灵枢"},
	{ID: 3, Sign: "shui", Name: "志水灵枢"},
	{ID: 4, Sign: "huo", Name: "神火灵枢"},
	{ID: 5, Sign: "tu", Name: "意土灵枢"},
}

// EudemonsStoneTypeMeta 对应 EudemonsStoneTypeData.objType (6 种灵玉)。
type EudemonsStoneTypeMeta struct {
	ID       int32
	Sign     string
	Name     string
	AttrID   int32
	EffectID int32
	SkillID  int32
}

var EudemonsStoneTypesMeta = map[int32]EudemonsStoneTypeMeta{
	1: {ID: 1, Sign: "cangbi", Name: "苍璧", AttrID: 16, EffectID: 1, SkillID: 1},
	2: {ID: 2, Sign: "huangcong", Name: "黄琮", AttrID: 15, EffectID: 2, SkillID: 2},
	3: {ID: 3, Sign: "qinggui", Name: "青圭", AttrID: 34, EffectID: 3, SkillID: 3},
	4: {ID: 4, Sign: "chizhang", Name: "赤璋", AttrID: 30, EffectID: 4, SkillID: 4},
	5: {ID: 5, Sign: "baihu", Name: "白琥", AttrID: 37, EffectID: 5, SkillID: 6},
	6: {ID: 6, Sign: "xuanhuang", Name: "玄璜", AttrID: 28, EffectID: 6, SkillID: 5},
}

// EudemonsStoneSkillMeta 对应 EudemonsStoneTypeData.objSkill。
type EudemonsStoneSkillMeta struct {
	ID   int32
	Name string
	Desc string
}

var EudemonsStoneSkillsMeta = map[int32]EudemonsStoneSkillMeta{
	1: {ID: 1, Name: "后土", Desc: "释放幻兽技能后己方全体获得[-1]%防御类属性至回合结束（同名技能数值叠加）（可叠加2次）"},
	2: {ID: 2, Name: "明照", Desc: "释放幻兽技能后己方全体获得[-1]%攻击类属性至回合结束（同名技能数值叠加）（可叠加2次）"},
	3: {ID: 3, Name: "春生", Desc: "降低幻兽灵力需求[-1]（同名技能数值叠加）"},
	4: {ID: 4, Name: "天阳", Desc: "幻兽技能造成伤害提升[-1]%（同名技能数值叠加）"},
	5: {ID: 5, Name: "封固", Desc: "释放幻兽技能永久提升我方全体绝对伤害加成[-1]%（同名技能数值叠加）"},
	6: {ID: 6, Name: "清利", Desc: "释放幻兽技能永久提升我方全体绝对伤害减免[-1]%（同名技能数值叠加）"},
}

// EudemonsStoneSkillValMeta 对应 EudemonsStoneTypeData.arrSkillValue。
type EudemonsStoneSkillValMeta struct {
	Value int32
	Rate  int32
}

var EudemonsStoneSkillValues = map[[2]int32]EudemonsStoneSkillValMeta{
	{1, 1}: {Value: 10, Rate: 1},
	{1, 2}: {Value: 20, Rate: 1},
	{1, 3}: {Value: 30, Rate: 1},
	{1, 4}: {Value: 40, Rate: 1},
	{1, 5}: {Value: 50, Rate: 1},
	{1, 6}: {Value: 60, Rate: 1},
	{2, 1}: {Value: 10, Rate: 1},
	{2, 2}: {Value: 20, Rate: 1},
	{2, 3}: {Value: 30, Rate: 1},
	{2, 4}: {Value: 40, Rate: 1},
	{2, 5}: {Value: 50, Rate: 1},
	{2, 6}: {Value: 60, Rate: 1},
	{3, 1}: {Value: 1000, Rate: 1000},
	{3, 2}: {Value: 2000, Rate: 1000},
	{3, 3}: {Value: 3000, Rate: 1000},
	{3, 4}: {Value: 4000, Rate: 1000},
	{3, 5}: {Value: 5000, Rate: 1000},
	{3, 6}: {Value: 6000, Rate: 1000},
	{4, 1}: {Value: 5, Rate: 1},
	{4, 2}: {Value: 10, Rate: 1},
	{4, 3}: {Value: 15, Rate: 1},
	{4, 4}: {Value: 20, Rate: 1},
	{4, 5}: {Value: 25, Rate: 1},
	{4, 6}: {Value: 30, Rate: 1},
	{5, 1}: {Value: 2, Rate: 1},
	{5, 2}: {Value: 4, Rate: 1},
	{5, 3}: {Value: 6, Rate: 1},
	{5, 4}: {Value: 8, Rate: 1},
	{5, 5}: {Value: 10, Rate: 1},
	{5, 6}: {Value: 12, Rate: 1},
	{6, 1}: {Value: 2, Rate: 1},
	{6, 2}: {Value: 4, Rate: 1},
	{6, 3}: {Value: 6, Rate: 1},
	{6, 4}: {Value: 8, Rate: 1},
	{6, 5}: {Value: 10, Rate: 1},
	{6, 6}: {Value: 12, Rate: 1},
}

// EudemonsStoneEffectMeta 对应 EudemonsStoneTypeData.arrEffect。
type EudemonsStoneEffectMeta struct {
	ID        int32
	TypeID    int32
	Name      string
	Desc      string
	StoneStep int32
}

var EudemonsStoneEffectTypes = map[int32]string{
	1: "镇灵",
	2: "藏锋",
	3: "破劫",
	4: "蕴神",
	5: "宝华",
	6: "通幽",
}

var EudemonsStoneEffectsMeta = []EudemonsStoneEffectMeta{
	{ID: 1, TypeID: 1, Name: "镇灵1阶", Desc: "每次释放幻兽技能时，提升我方2%封印抵抗，上限6%；达到上限后，每次释放幻兽技能时，每名敌人分别有2%概率获得1回合绝技封印、神通封印、特技封印、法宝封印（各封印独立判定），之后每次释放概率增加2%，至多10%", StoneStep: 30},
	{ID: 2, TypeID: 1, Name: "镇灵2阶", Desc: "每次释放幻兽技能时，提升我方4%封印抵抗，上限12%；达到上限后，每次释放幻兽技能时，每名敌人分别有4%概率获得1回合绝技封印、神通封印、特技封印、法宝封印（各封印独立判定），之后每次释放概率增加4%，至多20%", StoneStep: 36},
	{ID: 3, TypeID: 1, Name: "镇灵3阶", Desc: "每次释放幻兽技能时，提升我方6%封印抵抗，上限18%；达到上限后，每次释放幻兽技能时，每名敌人分别有6%概率获得1回合绝技封印、神通封印、特技封印、法宝封印（各封印独立判定），之后每次释放概率增加6%，至多30%", StoneStep: 42},
	{ID: 4, TypeID: 1, Name: "镇灵4阶", Desc: "每次释放幻兽技能时，提升我方8%封印抵抗，上限24%；达到上限后，每次释放幻兽技能时，每名敌人分别有8%概率获得1回合绝技封印、神通封印、特技封印、法宝封印（各封印独立判定），之后每次释放概率增加8%，至多40%", StoneStep: 48},
	{ID: 5, TypeID: 1, Name: "镇灵5阶", Desc: "每次释放幻兽技能时，提升我方10%封印抵抗，上限30%；达到上限后，每次释放幻兽技能时，每名敌人分别有10%概率获得1回合绝技封印、神通封印、特技封印、法宝封印（各封印独立判定），之后每次释放概率增加10%，至多50%", StoneStep: 54},
	{ID: 6, TypeID: 2, Name: "藏锋1阶", Desc: "释放幻兽技能后，对随机2名角色施加“锋刃”（优先未标记的角色），每层锋刃施加4%全部伤害增加（上限5层）。达到5层锋刃后，幻兽技能对其造成伤害额外提升100%。携带锋刃目标死亡时（含复活），每层锋刃提供1幻兽灵力，之后清空锋刃层数", StoneStep: 30},
	{ID: 7, TypeID: 2, Name: "藏锋2阶", Desc: "释放幻兽技能后，对随机2名角色施加“锋刃”（优先未标记的角色），每层锋刃施加8%全部伤害增加（上限5层）。达到5层锋刃后，幻兽技能对其造成伤害额外提升100%。携带锋刃目标死亡时（含复活），每层锋刃提供2幻兽灵力，之后清空锋刃层数", StoneStep: 36},
	{ID: 8, TypeID: 2, Name: "藏锋3阶", Desc: "释放幻兽技能后，对随机2名角色施加“锋刃”（优先未标记的角色），每层锋刃施加12%全部伤害增加（上限5层）。达到5层锋刃后，幻兽技能对其造成伤害额外提升100%。携带锋刃目标死亡时（含复活），每层锋刃提供3幻兽灵力，之后清空锋刃层数", StoneStep: 42},
	{ID: 9, TypeID: 2, Name: "藏锋4阶", Desc: "释放幻兽技能后，对随机2名角色施加“锋刃”（优先未标记的角色），每层锋刃施加16%全部伤害增加（上限5层）。达到5层锋刃后，幻兽技能对其造成伤害额外提升100%。携带锋刃目标死亡时（含复活），每层锋刃提供4幻兽灵力，之后清空锋刃层数", StoneStep: 48},
	{ID: 10, TypeID: 2, Name: "藏锋5阶", Desc: "释放幻兽技能后，对随机2名角色施加“锋刃”（优先未标记的角色），每层锋刃施加20%全部伤害增加（上限5层）。达到5层锋刃后，幻兽技能对其造成伤害额外提升100%。携带锋刃目标死亡时（含复活），每层锋刃提供5幻兽灵力，之后清空锋刃层数", StoneStep: 54},
	{ID: 11, TypeID: 3, Name: "破劫1阶", Desc: "每次释放幻兽技能时为1名攻击最高的非幻象敌方目标附加“破劫”（优先未标记的角色）持续2回合。破劫状态下，攻击类属性提升效果降低5%。当有单位拥有“破劫”且攻击为自己场上最高时，攻击10%概率无法选取任何目标", StoneStep: 30},
	{ID: 12, TypeID: 3, Name: "破劫2阶", Desc: "每次释放幻兽技能时为1名攻击最高的非幻象敌方目标附加“破劫”（优先未标记的角色）持续2回合。破劫状态下，攻击类属性提升效果降低10%。当有单位拥有“破劫”且攻击为自己场上最高时，攻击20%概率无法选取任何目标", StoneStep: 36},
	{ID: 13, TypeID: 3, Name: "破劫3阶", Desc: "每次释放幻兽技能时为1名攻击最高的非幻象敌方目标附加“破劫”（优先未标记的角色）持续2回合。破劫状态下，攻击类属性提升效果降低15%。当有单位拥有“破劫”且攻击为自己场上最高时，攻击30%概率无法选取任何目标", StoneStep: 42},
	{ID: 14, TypeID: 3, Name: "破劫4阶", Desc: "每次释放幻兽技能时为1名攻击最高的非幻象敌方目标附加“破劫”（优先未标记的角色）持续2回合。破劫状态下，攻击类属性提升效果降低20%。当有单位拥有“破劫”且攻击为自己场上最高时，攻击40%概率无法选取任何目标", StoneStep: 48},
	{ID: 15, TypeID: 3, Name: "破劫5阶", Desc: "每次释放幻兽技能时为1名攻击最高的非幻象敌方目标附加“破劫”（优先未标记的角色）持续2回合。破劫状态下，攻击类属性提升效果降低25%。当有单位拥有“破劫”且攻击为自己场上最高时，攻击50%概率无法选取任何目标", StoneStep: 54},
	{ID: 16, TypeID: 4, Name: "蕴神1阶", Desc: "每次释放幻兽技能时为1名防御最高的非幻象友方附加“蕴神”（优先未标记的角色）持续2回合。蕴神状态下，防御类属性提升效果提升5%。己方所有角色获得相当于“蕴神”标记中防御最高角色5%三防的所有伤害降低", StoneStep: 30},
	{ID: 17, TypeID: 4, Name: "蕴神2阶", Desc: "每次释放幻兽技能时为1名防御最高的非幻象友方附加“蕴神”（优先未标记的角色）持续2回合。蕴神状态下，防御类属性提升效果提升10%。己方所有角色获得相当于“蕴神”标记中防御最高角色10%三防的所有伤害降低", StoneStep: 36},
	{ID: 18, TypeID: 4, Name: "蕴神3阶", Desc: "每次释放幻兽技能时为1名防御最高的非幻象友方附加“蕴神”（优先未标记的角色）持续2回合。蕴神状态下，防御类属性提升效果提升15%。己方所有角色获得相当于“蕴神”标记中防御最高角色15%三防的所有伤害降低", StoneStep: 42},
	{ID: 19, TypeID: 4, Name: "蕴神4阶", Desc: "每次释放幻兽技能时为1名防御最高的非幻象友方附加“蕴神”（优先未标记的角色）持续2回合。蕴神状态下，防御类属性提升效果提升20%。己方所有角色获得相当于“蕴神”标记中防御最高角色20%三防的所有伤害降低", StoneStep: 48},
	{ID: 20, TypeID: 4, Name: "蕴神5阶", Desc: "每次释放幻兽技能时为1名防御最高的非幻象友方附加“蕴神”（优先未标记的角色）持续2回合。蕴神状态下，防御类属性提升效果提升25%。己方所有角色获得相当于“蕴神”标记中防御最高角色25%三防的所有伤害降低", StoneStep: 54},
	{ID: 21, TypeID: 5, Name: "宝华1阶", Desc: "释放幻兽技能后，提升对方幻兽灵力需求10点（不叠加，释放后恢复），并分别为所有敌人10%概率施加“宝华”，对方幻兽造成伤害降低其场上宝华数量*10%（至多90%）。携带宝华角色回合首次出手移除宝华，本次出手不为幻兽提供灵力", StoneStep: 30},
	{ID: 22, TypeID: 5, Name: "宝华2阶", Desc: "释放幻兽技能后，提升对方幻兽灵力需求20点（不叠加，释放后恢复），并分别为所有敌人20%概率施加“宝华”，对方幻兽造成伤害降低其场上宝华数量*10%（至多90%）。携带宝华角色回合首次出手移除宝华，本次出手不为幻兽提供灵力", StoneStep: 36},
	{ID: 23, TypeID: 5, Name: "宝华3阶", Desc: "释放幻兽技能后，提升对方幻兽灵力需求30点（不叠加，释放后恢复），并分别为所有敌人30%概率施加“宝华”，对方幻兽造成伤害降低其场上宝华数量*10%（至多90%）。携带宝华角色回合首次出手移除宝华，本次出手不为幻兽提供灵力", StoneStep: 42},
	{ID: 24, TypeID: 5, Name: "宝华4阶", Desc: "释放幻兽技能后，提升对方幻兽灵力需求40点（不叠加，释放后恢复），并分别为所有敌人40%概率施加“宝华”，对方幻兽造成伤害降低其场上宝华数量*10%（至多90%）。携带宝华角色回合首次出手移除宝华，本次出手不为幻兽提供灵力", StoneStep: 48},
	{ID: 25, TypeID: 5, Name: "宝华5阶", Desc: "释放幻兽技能后，提升对方幻兽灵力需求50点（不叠加，释放后恢复），并分别为所有敌人50%概率施加“宝华”，对方幻兽造成伤害降低其场上宝华数量*10%（至多90%）。携带宝华角色回合首次出手移除宝华，本次出手不为幻兽提供灵力", StoneStep: 54},
	{ID: 26, TypeID: 6, Name: "通幽1阶", Desc: "幻兽技能会额外附加我方攻击最高者三攻20%的绝对伤害。被幻兽技能击杀（含复活）的非幻象目标会以我方非幻像角色平均属性30%召唤其幻象至最后顺位，继承被击杀目标的绝技、特技、法宝效果，受到10次攻击后消失（每场战斗限2次）", StoneStep: 30},
	{ID: 27, TypeID: 6, Name: "通幽2阶", Desc: "幻兽技能会额外附加我方攻击最高者三攻40%的绝对伤害。被幻兽技能击杀（含复活）的非幻象目标会以我方非幻像角色平均属性60%召唤其幻象至最后顺位，继承被击杀目标的绝技、特技、法宝效果，受到12次攻击后消失（每场战斗限2次）", StoneStep: 36},
	{ID: 28, TypeID: 6, Name: "通幽3阶", Desc: "幻兽技能会额外附加我方攻击最高者三攻60%的绝对伤害。被幻兽技能击杀（含复活）的非幻象目标会以我方非幻像角色平均属性90%召唤其幻象至最后顺位，继承被击杀目标的绝技、特技、法宝效果，受到16次攻击后消失（每场战斗限2次）", StoneStep: 42},
	{ID: 29, TypeID: 6, Name: "通幽4阶", Desc: "幻兽技能会额外附加我方攻击最高者三攻80%的绝对伤害。被幻兽技能击杀（含复活）的非幻象目标会以我方非幻像角色平均属性120%召唤其幻象至最后顺位，继承被击杀目标的绝技、特技、法宝效果，受到20次攻击后消失（每场战斗限2次）", StoneStep: 48},
	{ID: 30, TypeID: 6, Name: "通幽5阶", Desc: "幻兽技能会额外附加我方攻击最高者三攻100%的绝对伤害。被幻兽技能击杀（含复活）的非幻象目标会以我方非幻像角色平均属性150%召唤其幻象至最后顺位，继承被击杀目标的绝技、特技、法宝效果，受到25次攻击后消失（每场战斗限2次）", StoneStep: 54},
}

// ResolveEudemonsSkillStep 根据宝石总阶数计算幻兽绝技/被动当前阶数与下一阶门槛。
func ResolveEudemonsSkillStep(stoneMaxLevel int32, table []EudemonsSkillStepThreshold) (step int32, nextReq int32) {
	step = 1
	nextReq = -1
	for i, row := range table {
		if stoneMaxLevel >= row.StoneLevel {
			step = row.Step
			if i+1 < len(table) {
				nextReq = table[i+1].StoneLevel
			} else {
				nextReq = -1
			}
		}
	}
	return step, nextReq
}

// FormatPhantomGemAttr 按官方 PhantomGemType.getGemAttrStr 规则格式化单条幻兽宝石属性。
func FormatPhantomGemAttr(a PhantomGemAttr) string {
	name := WarAttributeName(a.AttrID)
	if a.AttrType == 2 {
		val := float64(a.AttrVal) / 10.0
		return fmt.Sprintf("%s +%s%%", name, strconv.FormatFloat(val, 'f', -1, 64))
	}
	return fmt.Sprintf("%s +%d", name, a.AttrVal)
}

// ApplySkinGemBonus 对齐 EudemonsData.get_skins: 解锁对应 gem_id 的皮肤每次 *1.05 向上取整。
func ApplySkinGemBonus(val int32, count int) int32 {
	v := val
	for i := 0; i < count; i++ {
		v = int32(math.Ceil(float64(v) * 1.05))
	}
	return v
}

// FormatEudemonsStoneSkillDesc 按官方 EudemonsStoneType.getStoneInfo 格式化灵玉技能数值描述。
func FormatEudemonsStoneSkillDesc(skillID, level int32) (name, desc string) {
	sm, ok := EudemonsStoneSkillsMeta[skillID]
	if !ok {
		return fmt.Sprintf("技能#%d", skillID), ""
	}
	if level <= 0 {
		return sm.Name, ""
	}
	var num float64
	if sv, ok := EudemonsStoneSkillValues[[2]int32{skillID, level}]; ok && sv.Rate > 0 {
		num = float64(sv.Value) / float64(sv.Rate)
	} else if base, ok := EudemonsStoneSkillValues[[2]int32{skillID, 1}]; ok && base.Rate > 0 {
		num = (float64(base.Value) / float64(base.Rate)) * float64(level)
	}
	if strings.Contains(sm.Desc, "%") {
		num = num / 1000.0 * 100.0
	}
	valStr := strconv.FormatFloat(math.Round(num*100)/100, 'f', -1, 64)
	return sm.Name, strings.ReplaceAll(sm.Desc, "[-1]", valStr)
}

// LookupEudemonsStoneEffect 查找指定灵玉效果（优先精确 effect_id，否则按 type_id 匹配最低阶提示）。
func LookupEudemonsStoneEffect(effectTypeID, effectID int32) (cur *EudemonsStoneEffectMeta, next *EudemonsStoneEffectMeta) {
	var byType []EudemonsStoneEffectMeta
	for _, ef := range EudemonsStoneEffectsMeta {
		if ef.TypeID == effectTypeID {
			byType = append(byType, ef)
		}
	}
	sort.Slice(byType, func(i, j int) bool { return byType[i].StoneStep < byType[j].StoneStep })
	if len(byType) == 0 {
		return nil, nil
	}
	for i := range byType {
		if byType[i].ID == effectID {
			c := byType[i]
			cur = &c
			if i+1 < len(byType) {
				n := byType[i+1]
				next = &n
			}
			return cur, next
		}
	}
	c := byType[0]
	return &c, nil
}
