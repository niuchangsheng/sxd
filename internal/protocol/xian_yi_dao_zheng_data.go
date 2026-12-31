// Code generated from Main.swf XianYiDaoZhengTypeData; DO NOT EDIT BY HAND.
package protocol

type XianYiChampionMeta struct {
	ID       int32
	Name     string
	Cost     int32 // 1..5 费
	Star     int8  // 1..3 星
	YiZiType int32 // 同角色共享类型（43=玲珑幻象）
	PosType  int8  // 1=主战, 2=辅战
	LocType  int8  // 1=普伤, 2=绝伤, 3=护卫
	Bonds    [3]int32
	IsShop   bool
}

var XianYiChampions = map[int32]XianYiChampionMeta{
	11141: {ID: 11141, Name: "1星句芒", Cost: 1, Star: 1, YiZiType: 1, PosType: 1, LocType: 2, Bonds: [3]int32{1, 8, 0}, IsShop: true},
	11142: {ID: 11142, Name: "2星句芒", Cost: 1, Star: 2, YiZiType: 1, PosType: 1, LocType: 2, Bonds: [3]int32{1, 8, 0}, IsShop: true},
	11143: {ID: 11143, Name: "3星句芒", Cost: 1, Star: 3, YiZiType: 1, PosType: 1, LocType: 2, Bonds: [3]int32{1, 8, 0}, IsShop: true},
	11144: {ID: 11144, Name: "4星句芒", Cost: 1, Star: 4, YiZiType: 1, PosType: 1, LocType: 2, Bonds: [3]int32{1, 8, 0}, IsShop: true},
	11145: {ID: 11145, Name: "1星妖娆", Cost: 1, Star: 1, YiZiType: 2, PosType: 2, LocType: 0, Bonds: [3]int32{1, 12, 0}, IsShop: true},
	11146: {ID: 11146, Name: "2星妖娆", Cost: 1, Star: 2, YiZiType: 2, PosType: 2, LocType: 0, Bonds: [3]int32{1, 12, 0}, IsShop: true},
	11147: {ID: 11147, Name: "3星妖娆", Cost: 1, Star: 3, YiZiType: 2, PosType: 2, LocType: 0, Bonds: [3]int32{1, 12, 0}, IsShop: true},
	11148: {ID: 11148, Name: "4星妖娆", Cost: 1, Star: 4, YiZiType: 2, PosType: 2, LocType: 0, Bonds: [3]int32{1, 12, 0}, IsShop: true},
	11149: {ID: 11149, Name: "1星张麻子", Cost: 1, Star: 1, YiZiType: 3, PosType: 1, LocType: 2, Bonds: [3]int32{2, 9, 0}, IsShop: true},
	11150: {ID: 11150, Name: "2星张麻子", Cost: 1, Star: 2, YiZiType: 3, PosType: 1, LocType: 2, Bonds: [3]int32{2, 9, 0}, IsShop: true},
	11151: {ID: 11151, Name: "3星张麻子", Cost: 1, Star: 3, YiZiType: 3, PosType: 1, LocType: 2, Bonds: [3]int32{2, 9, 0}, IsShop: true},
	11152: {ID: 11152, Name: "4星张麻子", Cost: 1, Star: 4, YiZiType: 3, PosType: 1, LocType: 2, Bonds: [3]int32{2, 9, 0}, IsShop: true},
	11153: {ID: 11153, Name: "1星将臣", Cost: 1, Star: 1, YiZiType: 4, PosType: 1, LocType: 1, Bonds: [3]int32{2, 10, 0}, IsShop: true},
	11154: {ID: 11154, Name: "2星将臣", Cost: 1, Star: 2, YiZiType: 4, PosType: 1, LocType: 1, Bonds: [3]int32{2, 10, 0}, IsShop: true},
	11155: {ID: 11155, Name: "3星将臣", Cost: 1, Star: 3, YiZiType: 4, PosType: 1, LocType: 1, Bonds: [3]int32{2, 10, 0}, IsShop: true},
	11156: {ID: 11156, Name: "4星将臣", Cost: 1, Star: 4, YiZiType: 4, PosType: 1, LocType: 1, Bonds: [3]int32{2, 10, 0}, IsShop: true},
	11157: {ID: 11157, Name: "1星飞卫", Cost: 1, Star: 1, YiZiType: 5, PosType: 2, LocType: 0, Bonds: [3]int32{5, 8, 0}, IsShop: true},
	11158: {ID: 11158, Name: "2星飞卫", Cost: 1, Star: 2, YiZiType: 5, PosType: 2, LocType: 0, Bonds: [3]int32{5, 8, 0}, IsShop: true},
	11159: {ID: 11159, Name: "3星飞卫", Cost: 1, Star: 3, YiZiType: 5, PosType: 2, LocType: 0, Bonds: [3]int32{5, 8, 0}, IsShop: true},
	11160: {ID: 11160, Name: "4星飞卫", Cost: 1, Star: 4, YiZiType: 5, PosType: 2, LocType: 0, Bonds: [3]int32{5, 8, 0}, IsShop: true},
	11161: {ID: 11161, Name: "1星金明成", Cost: 1, Star: 1, YiZiType: 6, PosType: 2, LocType: 0, Bonds: [3]int32{6, 9, 0}, IsShop: true},
	11162: {ID: 11162, Name: "2星金明成", Cost: 1, Star: 2, YiZiType: 6, PosType: 2, LocType: 0, Bonds: [3]int32{6, 9, 0}, IsShop: true},
	11163: {ID: 11163, Name: "3星金明成", Cost: 1, Star: 3, YiZiType: 6, PosType: 2, LocType: 0, Bonds: [3]int32{6, 9, 0}, IsShop: true},
	11164: {ID: 11164, Name: "4星金明成", Cost: 1, Star: 4, YiZiType: 6, PosType: 2, LocType: 0, Bonds: [3]int32{6, 9, 0}, IsShop: true},
	11165: {ID: 11165, Name: "1星天泣", Cost: 2, Star: 1, YiZiType: 7, PosType: 1, LocType: 2, Bonds: [3]int32{1, 9, 0}, IsShop: true},
	11166: {ID: 11166, Name: "2星天泣", Cost: 2, Star: 2, YiZiType: 7, PosType: 1, LocType: 2, Bonds: [3]int32{1, 9, 0}, IsShop: true},
	11167: {ID: 11167, Name: "3星天泣", Cost: 2, Star: 3, YiZiType: 7, PosType: 1, LocType: 2, Bonds: [3]int32{1, 9, 0}, IsShop: true},
	11168: {ID: 11168, Name: "4星天泣", Cost: 2, Star: 4, YiZiType: 7, PosType: 1, LocType: 2, Bonds: [3]int32{1, 9, 0}, IsShop: true},
	11169: {ID: 11169, Name: "1星应龙", Cost: 2, Star: 1, YiZiType: 8, PosType: 2, LocType: 0, Bonds: [3]int32{2, 8, 0}, IsShop: true},
	11170: {ID: 11170, Name: "2星应龙", Cost: 2, Star: 2, YiZiType: 8, PosType: 2, LocType: 0, Bonds: [3]int32{2, 8, 0}, IsShop: true},
	11171: {ID: 11171, Name: "3星应龙", Cost: 2, Star: 3, YiZiType: 8, PosType: 2, LocType: 0, Bonds: [3]int32{2, 8, 0}, IsShop: true},
	11172: {ID: 11172, Name: "4星应龙", Cost: 2, Star: 4, YiZiType: 8, PosType: 2, LocType: 0, Bonds: [3]int32{2, 8, 0}, IsShop: true},
	11173: {ID: 11173, Name: "1星杨戬", Cost: 2, Star: 1, YiZiType: 9, PosType: 1, LocType: 1, Bonds: [3]int32{5, 10, 0}, IsShop: true},
	11174: {ID: 11174, Name: "2星杨戬", Cost: 2, Star: 2, YiZiType: 9, PosType: 1, LocType: 1, Bonds: [3]int32{5, 10, 0}, IsShop: true},
	11175: {ID: 11175, Name: "3星杨戬", Cost: 2, Star: 3, YiZiType: 9, PosType: 1, LocType: 1, Bonds: [3]int32{5, 10, 0}, IsShop: true},
	11176: {ID: 11176, Name: "4星杨戬", Cost: 2, Star: 4, YiZiType: 9, PosType: 1, LocType: 1, Bonds: [3]int32{5, 10, 0}, IsShop: true},
	11177: {ID: 11177, Name: "1星后羿", Cost: 2, Star: 1, YiZiType: 10, PosType: 2, LocType: 0, Bonds: [3]int32{5, 9, 0}, IsShop: true},
	11178: {ID: 11178, Name: "2星后羿", Cost: 2, Star: 2, YiZiType: 10, PosType: 2, LocType: 0, Bonds: [3]int32{5, 9, 0}, IsShop: true},
	11179: {ID: 11179, Name: "3星后羿", Cost: 2, Star: 3, YiZiType: 10, PosType: 2, LocType: 0, Bonds: [3]int32{5, 9, 0}, IsShop: true},
	11180: {ID: 11180, Name: "4星后羿", Cost: 2, Star: 4, YiZiType: 10, PosType: 2, LocType: 0, Bonds: [3]int32{5, 9, 0}, IsShop: true},
	11181: {ID: 11181, Name: "1星牡丹仙子", Cost: 2, Star: 1, YiZiType: 11, PosType: 1, LocType: 3, Bonds: [3]int32{6, 11, 0}, IsShop: true},
	11182: {ID: 11182, Name: "2星牡丹仙子", Cost: 2, Star: 2, YiZiType: 11, PosType: 1, LocType: 3, Bonds: [3]int32{6, 11, 0}, IsShop: true},
	11183: {ID: 11183, Name: "3星牡丹仙子", Cost: 2, Star: 3, YiZiType: 11, PosType: 1, LocType: 3, Bonds: [3]int32{6, 11, 0}, IsShop: true},
	11184: {ID: 11184, Name: "4星牡丹仙子", Cost: 2, Star: 4, YiZiType: 11, PosType: 1, LocType: 3, Bonds: [3]int32{6, 11, 0}, IsShop: true},
	11185: {ID: 11185, Name: "1星西门小吹", Cost: 2, Star: 1, YiZiType: 12, PosType: 1, LocType: 3, Bonds: [3]int32{7, 8, 0}, IsShop: true},
	11186: {ID: 11186, Name: "2星西门小吹", Cost: 2, Star: 2, YiZiType: 12, PosType: 1, LocType: 3, Bonds: [3]int32{7, 8, 0}, IsShop: true},
	11187: {ID: 11187, Name: "3星西门小吹", Cost: 2, Star: 3, YiZiType: 12, PosType: 1, LocType: 3, Bonds: [3]int32{7, 8, 0}, IsShop: true},
	11188: {ID: 11188, Name: "4星西门小吹", Cost: 2, Star: 4, YiZiType: 12, PosType: 1, LocType: 3, Bonds: [3]int32{7, 8, 0}, IsShop: true},
	11189: {ID: 11189, Name: "1星小白龙", Cost: 2, Star: 1, YiZiType: 13, PosType: 1, LocType: 1, Bonds: [3]int32{6, 7, 10}, IsShop: true},
	11190: {ID: 11190, Name: "2星小白龙", Cost: 2, Star: 2, YiZiType: 13, PosType: 1, LocType: 1, Bonds: [3]int32{6, 7, 10}, IsShop: true},
	11191: {ID: 11191, Name: "3星小白龙", Cost: 2, Star: 3, YiZiType: 13, PosType: 1, LocType: 1, Bonds: [3]int32{6, 7, 10}, IsShop: true},
	11192: {ID: 11192, Name: "4星小白龙", Cost: 2, Star: 4, YiZiType: 13, PosType: 1, LocType: 1, Bonds: [3]int32{6, 7, 10}, IsShop: true},
	11193: {ID: 11193, Name: "1星程仙狂", Cost: 2, Star: 1, YiZiType: 14, PosType: 2, LocType: 0, Bonds: [3]int32{3, 4, 12}, IsShop: true},
	11194: {ID: 11194, Name: "2星程仙狂", Cost: 2, Star: 2, YiZiType: 14, PosType: 2, LocType: 0, Bonds: [3]int32{3, 4, 12}, IsShop: true},
	11195: {ID: 11195, Name: "3星程仙狂", Cost: 2, Star: 3, YiZiType: 14, PosType: 2, LocType: 0, Bonds: [3]int32{3, 4, 12}, IsShop: true},
	11196: {ID: 11196, Name: "4星程仙狂", Cost: 2, Star: 4, YiZiType: 14, PosType: 2, LocType: 0, Bonds: [3]int32{3, 4, 12}, IsShop: true},
	11197: {ID: 11197, Name: "1星菩提小子", Cost: 3, Star: 1, YiZiType: 15, PosType: 1, LocType: 2, Bonds: [3]int32{1, 11, 0}, IsShop: true},
	11198: {ID: 11198, Name: "2星菩提小子", Cost: 3, Star: 2, YiZiType: 15, PosType: 1, LocType: 2, Bonds: [3]int32{1, 11, 0}, IsShop: true},
	11199: {ID: 11199, Name: "3星菩提小子", Cost: 3, Star: 3, YiZiType: 15, PosType: 1, LocType: 2, Bonds: [3]int32{1, 11, 0}, IsShop: true},
	11200: {ID: 11200, Name: "4星菩提小子", Cost: 3, Star: 4, YiZiType: 15, PosType: 1, LocType: 2, Bonds: [3]int32{1, 11, 0}, IsShop: true},
	11201: {ID: 11201, Name: "1星九天仙女", Cost: 3, Star: 1, YiZiType: 16, PosType: 2, LocType: 0, Bonds: [3]int32{1, 12, 0}, IsShop: true},
	11202: {ID: 11202, Name: "2星九天仙女", Cost: 3, Star: 2, YiZiType: 16, PosType: 2, LocType: 0, Bonds: [3]int32{1, 12, 0}, IsShop: true},
	11203: {ID: 11203, Name: "3星九天仙女", Cost: 3, Star: 3, YiZiType: 16, PosType: 2, LocType: 0, Bonds: [3]int32{1, 12, 0}, IsShop: true},
	11204: {ID: 11204, Name: "4星九天仙女", Cost: 3, Star: 4, YiZiType: 16, PosType: 2, LocType: 0, Bonds: [3]int32{1, 12, 0}, IsShop: true},
	11205: {ID: 11205, Name: "1星燕赤霞", Cost: 3, Star: 1, YiZiType: 17, PosType: 2, LocType: 0, Bonds: [3]int32{2, 9, 0}, IsShop: true},
	11206: {ID: 11206, Name: "2星燕赤霞", Cost: 3, Star: 2, YiZiType: 17, PosType: 2, LocType: 0, Bonds: [3]int32{2, 9, 0}, IsShop: true},
	11207: {ID: 11207, Name: "3星燕赤霞", Cost: 3, Star: 3, YiZiType: 17, PosType: 2, LocType: 0, Bonds: [3]int32{2, 9, 0}, IsShop: true},
	11208: {ID: 11208, Name: "4星燕赤霞", Cost: 3, Star: 4, YiZiType: 17, PosType: 2, LocType: 0, Bonds: [3]int32{2, 9, 0}, IsShop: true},
	11209: {ID: 11209, Name: "1星何仙姑", Cost: 3, Star: 1, YiZiType: 18, PosType: 1, LocType: 3, Bonds: [3]int32{2, 12, 0}, IsShop: true},
	11210: {ID: 11210, Name: "2星何仙姑", Cost: 3, Star: 2, YiZiType: 18, PosType: 1, LocType: 3, Bonds: [3]int32{2, 12, 0}, IsShop: true},
	11211: {ID: 11211, Name: "3星何仙姑", Cost: 3, Star: 3, YiZiType: 18, PosType: 1, LocType: 3, Bonds: [3]int32{2, 12, 0}, IsShop: true},
	11212: {ID: 11212, Name: "4星何仙姑", Cost: 3, Star: 4, YiZiType: 18, PosType: 1, LocType: 3, Bonds: [3]int32{2, 12, 0}, IsShop: true},
	11213: {ID: 11213, Name: "1星太白金星", Cost: 3, Star: 1, YiZiType: 19, PosType: 1, LocType: 2, Bonds: [3]int32{5, 10, 0}, IsShop: true},
	11214: {ID: 11214, Name: "2星太白金星", Cost: 3, Star: 2, YiZiType: 19, PosType: 1, LocType: 2, Bonds: [3]int32{5, 10, 0}, IsShop: true},
	11215: {ID: 11215, Name: "3星太白金星", Cost: 3, Star: 3, YiZiType: 19, PosType: 1, LocType: 2, Bonds: [3]int32{5, 10, 0}, IsShop: true},
	11216: {ID: 11216, Name: "4星太白金星", Cost: 3, Star: 4, YiZiType: 19, PosType: 1, LocType: 2, Bonds: [3]int32{5, 10, 0}, IsShop: true},
	11217: {ID: 11217, Name: "1星韩湘子", Cost: 3, Star: 1, YiZiType: 20, PosType: 2, LocType: 0, Bonds: [3]int32{5, 12, 0}, IsShop: true},
	11218: {ID: 11218, Name: "2星韩湘子", Cost: 3, Star: 2, YiZiType: 20, PosType: 2, LocType: 0, Bonds: [3]int32{5, 12, 0}, IsShop: true},
	11219: {ID: 11219, Name: "3星韩湘子", Cost: 3, Star: 3, YiZiType: 20, PosType: 2, LocType: 0, Bonds: [3]int32{5, 12, 0}, IsShop: true},
	11220: {ID: 11220, Name: "4星韩湘子", Cost: 3, Star: 4, YiZiType: 20, PosType: 2, LocType: 0, Bonds: [3]int32{5, 12, 0}, IsShop: true},
	11221: {ID: 11221, Name: "1星十九妹", Cost: 3, Star: 1, YiZiType: 21, PosType: 1, LocType: 2, Bonds: [3]int32{6, 8, 0}, IsShop: true},
	11222: {ID: 11222, Name: "2星十九妹", Cost: 3, Star: 2, YiZiType: 21, PosType: 1, LocType: 2, Bonds: [3]int32{6, 8, 0}, IsShop: true},
	11223: {ID: 11223, Name: "3星十九妹", Cost: 3, Star: 3, YiZiType: 21, PosType: 1, LocType: 2, Bonds: [3]int32{6, 8, 0}, IsShop: true},
	11224: {ID: 11224, Name: "4星十九妹", Cost: 3, Star: 4, YiZiType: 21, PosType: 1, LocType: 2, Bonds: [3]int32{6, 8, 0}, IsShop: true},
	11225: {ID: 11225, Name: "1星牛魔王", Cost: 3, Star: 1, YiZiType: 22, PosType: 2, LocType: 0, Bonds: [3]int32{7, 8, 0}, IsShop: true},
	11226: {ID: 11226, Name: "2星牛魔王", Cost: 3, Star: 2, YiZiType: 22, PosType: 2, LocType: 0, Bonds: [3]int32{7, 8, 0}, IsShop: true},
	11227: {ID: 11227, Name: "3星牛魔王", Cost: 3, Star: 3, YiZiType: 22, PosType: 2, LocType: 0, Bonds: [3]int32{7, 8, 0}, IsShop: true},
	11228: {ID: 11228, Name: "4星牛魔王", Cost: 3, Star: 4, YiZiType: 22, PosType: 2, LocType: 0, Bonds: [3]int32{7, 8, 0}, IsShop: true},
	11229: {ID: 11229, Name: "1星金吒", Cost: 3, Star: 1, YiZiType: 23, PosType: 1, LocType: 3, Bonds: [3]int32{3, 4, 11}, IsShop: true},
	11230: {ID: 11230, Name: "2星金吒", Cost: 3, Star: 2, YiZiType: 23, PosType: 1, LocType: 3, Bonds: [3]int32{3, 4, 11}, IsShop: true},
	11231: {ID: 11231, Name: "3星金吒", Cost: 3, Star: 3, YiZiType: 23, PosType: 1, LocType: 3, Bonds: [3]int32{3, 4, 11}, IsShop: true},
	11232: {ID: 11232, Name: "4星金吒", Cost: 3, Star: 4, YiZiType: 23, PosType: 1, LocType: 3, Bonds: [3]int32{3, 4, 11}, IsShop: true},
	11233: {ID: 11233, Name: "1星仙黄天化", Cost: 3, Star: 1, YiZiType: 24, PosType: 1, LocType: 1, Bonds: [3]int32{1, 6, 10}, IsShop: true},
	11234: {ID: 11234, Name: "2星仙黄天化", Cost: 3, Star: 2, YiZiType: 24, PosType: 1, LocType: 1, Bonds: [3]int32{1, 6, 10}, IsShop: true},
	11235: {ID: 11235, Name: "3星仙黄天化", Cost: 3, Star: 3, YiZiType: 24, PosType: 1, LocType: 1, Bonds: [3]int32{1, 6, 10}, IsShop: true},
	11236: {ID: 11236, Name: "4星仙黄天化", Cost: 3, Star: 4, YiZiType: 24, PosType: 1, LocType: 1, Bonds: [3]int32{1, 6, 10}, IsShop: true},
	11237: {ID: 11237, Name: "1星仙少年沉香", Cost: 3, Star: 1, YiZiType: 25, PosType: 2, LocType: 0, Bonds: [3]int32{2, 3, 12}, IsShop: true},
	11238: {ID: 11238, Name: "2星仙少年沉香", Cost: 3, Star: 2, YiZiType: 25, PosType: 2, LocType: 0, Bonds: [3]int32{2, 3, 12}, IsShop: true},
	11239: {ID: 11239, Name: "3星仙少年沉香", Cost: 3, Star: 3, YiZiType: 25, PosType: 2, LocType: 0, Bonds: [3]int32{2, 3, 12}, IsShop: true},
	11240: {ID: 11240, Name: "4星仙少年沉香", Cost: 3, Star: 4, YiZiType: 25, PosType: 2, LocType: 0, Bonds: [3]int32{2, 3, 12}, IsShop: true},
	11241: {ID: 11241, Name: "1星白虎", Cost: 3, Star: 1, YiZiType: 26, PosType: 1, LocType: 2, Bonds: [3]int32{5, 6, 9}, IsShop: true},
	11242: {ID: 11242, Name: "2星白虎", Cost: 3, Star: 2, YiZiType: 26, PosType: 1, LocType: 2, Bonds: [3]int32{5, 6, 9}, IsShop: true},
	11243: {ID: 11243, Name: "3星白虎", Cost: 3, Star: 3, YiZiType: 26, PosType: 1, LocType: 2, Bonds: [3]int32{5, 6, 9}, IsShop: true},
	11244: {ID: 11244, Name: "4星白虎", Cost: 3, Star: 4, YiZiType: 26, PosType: 1, LocType: 2, Bonds: [3]int32{5, 6, 9}, IsShop: true},
	11245: {ID: 11245, Name: "1星夸父", Cost: 4, Star: 1, YiZiType: 27, PosType: 1, LocType: 3, Bonds: [3]int32{1, 11, 0}, IsShop: true},
	11246: {ID: 11246, Name: "2星夸父", Cost: 4, Star: 2, YiZiType: 27, PosType: 1, LocType: 3, Bonds: [3]int32{1, 11, 0}, IsShop: true},
	11247: {ID: 11247, Name: "3星夸父", Cost: 4, Star: 3, YiZiType: 27, PosType: 1, LocType: 3, Bonds: [3]int32{1, 11, 0}, IsShop: true},
	11248: {ID: 11248, Name: "1星荆轲", Cost: 4, Star: 1, YiZiType: 28, PosType: 1, LocType: 2, Bonds: [3]int32{2, 9, 0}, IsShop: true},
	11249: {ID: 11249, Name: "2星荆轲", Cost: 4, Star: 2, YiZiType: 28, PosType: 1, LocType: 2, Bonds: [3]int32{2, 9, 0}, IsShop: true},
	11250: {ID: 11250, Name: "3星荆轲", Cost: 4, Star: 3, YiZiType: 28, PosType: 1, LocType: 2, Bonds: [3]int32{2, 9, 0}, IsShop: true},
	11251: {ID: 11251, Name: "1星盘古", Cost: 4, Star: 1, YiZiType: 29, PosType: 1, LocType: 1, Bonds: [3]int32{5, 10, 0}, IsShop: true},
	11252: {ID: 11252, Name: "2星盘古", Cost: 4, Star: 2, YiZiType: 29, PosType: 1, LocType: 1, Bonds: [3]int32{5, 10, 0}, IsShop: true},
	11253: {ID: 11253, Name: "3星盘古", Cost: 4, Star: 3, YiZiType: 29, PosType: 1, LocType: 1, Bonds: [3]int32{5, 10, 0}, IsShop: true},
	11254: {ID: 11254, Name: "1星圣青龙", Cost: 4, Star: 1, YiZiType: 30, PosType: 1, LocType: 1, Bonds: [3]int32{6, 10, 0}, IsShop: true},
	11255: {ID: 11255, Name: "2星圣青龙", Cost: 4, Star: 2, YiZiType: 30, PosType: 1, LocType: 1, Bonds: [3]int32{6, 10, 0}, IsShop: true},
	11256: {ID: 11256, Name: "3星圣青龙", Cost: 4, Star: 3, YiZiType: 30, PosType: 1, LocType: 1, Bonds: [3]int32{6, 10, 0}, IsShop: true},
	11257: {ID: 11257, Name: "1星圣玄武", Cost: 4, Star: 1, YiZiType: 31, PosType: 1, LocType: 3, Bonds: [3]int32{7, 11, 0}, IsShop: true},
	11258: {ID: 11258, Name: "2星圣玄武", Cost: 4, Star: 2, YiZiType: 31, PosType: 1, LocType: 3, Bonds: [3]int32{7, 11, 0}, IsShop: true},
	11259: {ID: 11259, Name: "3星圣玄武", Cost: 4, Star: 3, YiZiType: 31, PosType: 1, LocType: 3, Bonds: [3]int32{7, 11, 0}, IsShop: true},
	11260: {ID: 11260, Name: "1星轩辕黄帝", Cost: 4, Star: 1, YiZiType: 32, PosType: 1, LocType: 2, Bonds: [3]int32{3, 9, 0}, IsShop: true},
	11261: {ID: 11261, Name: "2星轩辕黄帝", Cost: 4, Star: 2, YiZiType: 32, PosType: 1, LocType: 2, Bonds: [3]int32{3, 9, 0}, IsShop: true},
	11262: {ID: 11262, Name: "3星轩辕黄帝", Cost: 4, Star: 3, YiZiType: 32, PosType: 1, LocType: 2, Bonds: [3]int32{3, 9, 0}, IsShop: true},
	11263: {ID: 11263, Name: "1星祝融", Cost: 4, Star: 1, YiZiType: 33, PosType: 2, LocType: 0, Bonds: [3]int32{4, 11, 0}, IsShop: true},
	11264: {ID: 11264, Name: "2星祝融", Cost: 4, Star: 2, YiZiType: 33, PosType: 2, LocType: 0, Bonds: [3]int32{4, 11, 0}, IsShop: true},
	11265: {ID: 11265, Name: "3星祝融", Cost: 4, Star: 3, YiZiType: 33, PosType: 2, LocType: 0, Bonds: [3]int32{4, 11, 0}, IsShop: true},
	11266: {ID: 11266, Name: "1星伏羲", Cost: 4, Star: 1, YiZiType: 34, PosType: 2, LocType: 0, Bonds: [3]int32{1, 5, 9}, IsShop: true},
	11267: {ID: 11267, Name: "2星伏羲", Cost: 4, Star: 2, YiZiType: 34, PosType: 2, LocType: 0, Bonds: [3]int32{1, 5, 9}, IsShop: true},
	11268: {ID: 11268, Name: "3星伏羲", Cost: 4, Star: 3, YiZiType: 34, PosType: 2, LocType: 0, Bonds: [3]int32{1, 5, 9}, IsShop: true},
	11269: {ID: 11269, Name: "1星嫦娥", Cost: 4, Star: 1, YiZiType: 35, PosType: 2, LocType: 0, Bonds: [3]int32{2, 7, 8}, IsShop: true},
	11270: {ID: 11270, Name: "2星嫦娥", Cost: 4, Star: 2, YiZiType: 35, PosType: 2, LocType: 0, Bonds: [3]int32{2, 7, 8}, IsShop: true},
	11271: {ID: 11271, Name: "3星嫦娥", Cost: 4, Star: 3, YiZiType: 35, PosType: 2, LocType: 0, Bonds: [3]int32{2, 7, 8}, IsShop: true},
	11272: {ID: 11272, Name: "1星唐僧", Cost: 4, Star: 1, YiZiType: 36, PosType: 1, LocType: 2, Bonds: [3]int32{7, 4, 12}, IsShop: true},
	11273: {ID: 11273, Name: "2星唐僧", Cost: 4, Star: 2, YiZiType: 36, PosType: 1, LocType: 2, Bonds: [3]int32{7, 4, 12}, IsShop: true},
	11274: {ID: 11274, Name: "3星唐僧", Cost: 4, Star: 3, YiZiType: 36, PosType: 1, LocType: 2, Bonds: [3]int32{7, 4, 12}, IsShop: true},
	11275: {ID: 11275, Name: "1星姜子牙", Cost: 5, Star: 1, YiZiType: 37, PosType: 1, LocType: 2, Bonds: [3]int32{2, 10, 0}, IsShop: true},
	11276: {ID: 11276, Name: "2星姜子牙", Cost: 5, Star: 2, YiZiType: 37, PosType: 1, LocType: 2, Bonds: [3]int32{2, 10, 0}, IsShop: true},
	11277: {ID: 11277, Name: "3星姜子牙", Cost: 5, Star: 3, YiZiType: 37, PosType: 1, LocType: 2, Bonds: [3]int32{2, 10, 0}, IsShop: true},
	11278: {ID: 11278, Name: "1星羲和", Cost: 5, Star: 1, YiZiType: 38, PosType: 1, LocType: 2, Bonds: [3]int32{6, 8, 0}, IsShop: true},
	11279: {ID: 11279, Name: "2星羲和", Cost: 5, Star: 2, YiZiType: 38, PosType: 1, LocType: 2, Bonds: [3]int32{6, 8, 0}, IsShop: true},
	11280: {ID: 11280, Name: "3星羲和", Cost: 5, Star: 3, YiZiType: 38, PosType: 1, LocType: 2, Bonds: [3]int32{6, 8, 0}, IsShop: true},
	11281: {ID: 11281, Name: "1星帝俊", Cost: 5, Star: 1, YiZiType: 39, PosType: 2, LocType: 0, Bonds: [3]int32{5, 9, 0}, IsShop: true},
	11282: {ID: 11282, Name: "2星帝俊", Cost: 5, Star: 2, YiZiType: 39, PosType: 2, LocType: 0, Bonds: [3]int32{5, 9, 0}, IsShop: true},
	11283: {ID: 11283, Name: "3星帝俊", Cost: 5, Star: 3, YiZiType: 39, PosType: 2, LocType: 0, Bonds: [3]int32{5, 9, 0}, IsShop: true},
	11284: {ID: 11284, Name: "1星黑无常", Cost: 5, Star: 1, YiZiType: 40, PosType: 1, LocType: 3, Bonds: [3]int32{1, 11, 0}, IsShop: true},
	11285: {ID: 11285, Name: "2星黑无常", Cost: 5, Star: 2, YiZiType: 40, PosType: 1, LocType: 3, Bonds: [3]int32{1, 11, 0}, IsShop: true},
	11286: {ID: 11286, Name: "3星黑无常", Cost: 5, Star: 3, YiZiType: 40, PosType: 1, LocType: 3, Bonds: [3]int32{1, 11, 0}, IsShop: true},
	11287: {ID: 11287, Name: "1星干将", Cost: 5, Star: 1, YiZiType: 41, PosType: 2, LocType: 0, Bonds: [3]int32{7, 9, 0}, IsShop: true},
	11288: {ID: 11288, Name: "2星干将", Cost: 5, Star: 2, YiZiType: 41, PosType: 2, LocType: 0, Bonds: [3]int32{7, 9, 0}, IsShop: true},
	11289: {ID: 11289, Name: "3星干将", Cost: 5, Star: 3, YiZiType: 41, PosType: 2, LocType: 0, Bonds: [3]int32{7, 9, 0}, IsShop: true},
	11290: {ID: 11290, Name: "1星梦瑶", Cost: 5, Star: 1, YiZiType: 42, PosType: 2, LocType: 0, Bonds: [3]int32{3, 12, 0}, IsShop: true},
	11291: {ID: 11291, Name: "2星梦瑶", Cost: 5, Star: 2, YiZiType: 42, PosType: 2, LocType: 0, Bonds: [3]int32{3, 12, 0}, IsShop: true},
	11292: {ID: 11292, Name: "3星梦瑶", Cost: 5, Star: 3, YiZiType: 42, PosType: 2, LocType: 0, Bonds: [3]int32{3, 12, 0}, IsShop: true},
	11293: {ID: 11293, Name: "玲珑", Cost: 5, Star: 3, YiZiType: 43, PosType: 1, LocType: 2, Bonds: [3]int32{0, 0, 0}, IsShop: false},
}

type XianYiBondMeta struct {
	ID         int32
	Name       string
	Thresholds []int32
}

var XianYiBonds = map[int32]XianYiBondMeta{
	1: {ID: 1, Name: "御兽者", Thresholds: []int32{2, 4, 6, 8}},
	2: {ID: 2, Name: "召唤师", Thresholds: []int32{2, 4, 6, 8}},
	3: {ID: 3, Name: "修者", Thresholds: []int32{2, 3, 4}},
	4: {ID: 4, Name: "神通者", Thresholds: []int32{2, 3, 4}},
	5: {ID: 5, Name: "天将", Thresholds: []int32{1, 2, 3, 4, 5, 6, 7}},
	6: {ID: 6, Name: "龙守", Thresholds: []int32{2, 3, 4, 6}},
	7: {ID: 7, Name: "禁地守卫", Thresholds: []int32{2, 3, 4, 6}},
	8: {ID: 8, Name: "征服者", Thresholds: []int32{2, 4, 6}},
	9: {ID: 9, Name: "御剑者", Thresholds: []int32{2, 4, 6}},
	10: {ID: 10, Name: "强身者", Thresholds: []int32{2, 4, 6}},
	11: {ID: 11, Name: "护卫", Thresholds: []int32{2, 4, 6}},
	12: {ID: 12, Name: "气修", Thresholds: []int32{2, 4, 6}},
}

type XianYiEquipMeta struct {
	ID     int32
	Name   string
	TypeID int32 // 1=灵材, 2=法宝, 3=金炼法宝, 4=弈徽, 5=神通
	Mat1   int32
	Mat2   int32
	BondID int32
}

var XianYiEquips = map[int32]XianYiEquipMeta{
	11088: {ID: 11088, Name: "仙弈·三攻灵材", TypeID: 1, Mat1: 0, Mat2: 0, BondID: 0},
	11089: {ID: 11089, Name: "仙弈·三防灵材", TypeID: 1, Mat1: 0, Mat2: 0, BondID: 0},
	11090: {ID: 11090, Name: "仙弈·生命灵材", TypeID: 1, Mat1: 0, Mat2: 0, BondID: 0},
	11091: {ID: 11091, Name: "仙弈·暴击灵材", TypeID: 1, Mat1: 0, Mat2: 0, BondID: 0},
	11092: {ID: 11092, Name: "仙弈·气势灵材", TypeID: 1, Mat1: 0, Mat2: 0, BondID: 0},
	11093: {ID: 11093, Name: "仙弈·南明离火剑", TypeID: 2, Mat1: 11088, Mat2: 11088, BondID: 0},
	11094: {ID: 11094, Name: "仙弈·猎魂枪", TypeID: 2, Mat1: 11088, Mat2: 11089, BondID: 0},
	11095: {ID: 11095, Name: "仙弈·混元金斗", TypeID: 2, Mat1: 11088, Mat2: 11090, BondID: 0},
	11096: {ID: 11096, Name: "仙弈·盘古幡", TypeID: 2, Mat1: 11088, Mat2: 11091, BondID: 0},
	11097: {ID: 11097, Name: "仙弈·飞龙宝杖", TypeID: 2, Mat1: 11088, Mat2: 11092, BondID: 0},
	11098: {ID: 11098, Name: "仙弈·玄黄宝塔", TypeID: 2, Mat1: 11089, Mat2: 11089, BondID: 0},
	11099: {ID: 11099, Name: "仙弈·山河社稷图", TypeID: 2, Mat1: 11089, Mat2: 11090, BondID: 0},
	11100: {ID: 11100, Name: "仙弈·紫金铃", TypeID: 2, Mat1: 11089, Mat2: 11091, BondID: 0},
	11101: {ID: 11101, Name: "仙弈·太极符印", TypeID: 2, Mat1: 11089, Mat2: 11092, BondID: 0},
	11102: {ID: 11102, Name: "仙弈·八卦仙衣", TypeID: 2, Mat1: 11090, Mat2: 11090, BondID: 0},
	11103: {ID: 11103, Name: "仙弈·通天神火柱", TypeID: 2, Mat1: 11090, Mat2: 11091, BondID: 0},
	11104: {ID: 11104, Name: "仙弈·三宝玉如意", TypeID: 2, Mat1: 11090, Mat2: 11092, BondID: 0},
	11105: {ID: 11105, Name: "仙弈·七宝妙树", TypeID: 2, Mat1: 11091, Mat2: 11091, BondID: 0},
	11106: {ID: 11106, Name: "仙弈·九霄雷符", TypeID: 2, Mat1: 11091, Mat2: 11092, BondID: 0},
	11107: {ID: 11107, Name: "仙弈·崆峒龙印", TypeID: 2, Mat1: 11092, Mat2: 11092, BondID: 0},
	11108: {ID: 11108, Name: "仙弈·金炼·南明离火剑", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11109: {ID: 11109, Name: "仙弈·金炼·猎魂枪", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11110: {ID: 11110, Name: "仙弈·金炼·混元金斗", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11111: {ID: 11111, Name: "仙弈·金炼·盘古幡", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11112: {ID: 11112, Name: "仙弈·金炼·飞龙宝杖", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11113: {ID: 11113, Name: "仙弈·金炼·玄黄宝塔", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11114: {ID: 11114, Name: "仙弈·金炼·山河社稷图", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11115: {ID: 11115, Name: "仙弈·金炼·紫金铃", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11116: {ID: 11116, Name: "仙弈·金炼·太极符印", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11117: {ID: 11117, Name: "仙弈·金炼·八卦仙衣", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11118: {ID: 11118, Name: "仙弈·金炼·通天神火柱", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11119: {ID: 11119, Name: "仙弈·金炼·三宝玉如意", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11120: {ID: 11120, Name: "仙弈·金炼·七宝妙树", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11121: {ID: 11121, Name: "仙弈·金炼·九霄雷符", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11122: {ID: 11122, Name: "仙弈·金炼·崆峒龙印", TypeID: 3, Mat1: 0, Mat2: 0, BondID: 0},
	11123: {ID: 11123, Name: "仙弈·仙棋", TypeID: 7, Mat1: 0, Mat2: 0, BondID: 0},
	11124: {ID: 11124, Name: "仙弈·神棋", TypeID: 7, Mat1: 0, Mat2: 0, BondID: 0},
	11125: {ID: 11125, Name: "仙弈·御兽弈徽", TypeID: 4, Mat1: 11123, Mat2: 11088, BondID: 1},
	11126: {ID: 11126, Name: "仙弈·召唤弈徽", TypeID: 4, Mat1: 11123, Mat2: 11092, BondID: 2},
	11127: {ID: 11127, Name: "仙弈·神通弈徽", TypeID: 4, Mat1: 11123, Mat2: 11090, BondID: 4},
	11128: {ID: 11128, Name: "仙弈·禁地守卫弈徽", TypeID: 4, Mat1: 11123, Mat2: 11091, BondID: 7},
	11129: {ID: 11129, Name: "仙弈·龙守弈徽", TypeID: 4, Mat1: 11123, Mat2: 11089, BondID: 6},
	11130: {ID: 11130, Name: "仙弈·征服弈徽", TypeID: 4, Mat1: 11124, Mat2: 11091, BondID: 8},
	11131: {ID: 11131, Name: "仙弈·御剑弈徽", TypeID: 4, Mat1: 11124, Mat2: 11088, BondID: 9},
	11132: {ID: 11132, Name: "仙弈·强身弈徽", TypeID: 4, Mat1: 11124, Mat2: 11090, BondID: 10},
	11133: {ID: 11133, Name: "仙弈·护卫弈徽", TypeID: 4, Mat1: 11124, Mat2: 11089, BondID: 11},
	11134: {ID: 11134, Name: "仙弈·气修弈徽", TypeID: 4, Mat1: 11124, Mat2: 11092, BondID: 12},
	11135: {ID: 11135, Name: "仙弈·见切神通", TypeID: 5, Mat1: 0, Mat2: 0, BondID: 0},
	11136: {ID: 11136, Name: "仙弈·本气神通", TypeID: 5, Mat1: 0, Mat2: 0, BondID: 0},
	11137: {ID: 11137, Name: "仙弈·祈愿神通", TypeID: 5, Mat1: 0, Mat2: 0, BondID: 0},
	11138: {ID: 11138, Name: "仙弈·根性神通", TypeID: 5, Mat1: 0, Mat2: 0, BondID: 0},
	11139: {ID: 11139, Name: "仙弈·灵刃神通", TypeID: 5, Mat1: 0, Mat2: 0, BondID: 0},
	11140: {ID: 11140, Name: "仙弈·虎啸神通", TypeID: 5, Mat1: 0, Mat2: 0, BondID: 0},
	11298: {ID: 11298, Name: "仙弈·神仙冠冕", TypeID: 6, Mat1: 11123, Mat2: 11124, BondID: 0},
	11299: {ID: 11299, Name: "仙弈·双仙冠冕", TypeID: 6, Mat1: 11123, Mat2: 11123, BondID: 0},
	11300: {ID: 11300, Name: "仙弈·双神冠冕", TypeID: 6, Mat1: 11124, Mat2: 11124, BondID: 0},
}

// XianYiRecommendedEquips 按弈子角色类型 (YiZiType) 索引官方推荐法宝 ID 列表。
var XianYiRecommendedEquips = map[int32][]int32{
	1: {11093, 11103, 11095},
	2: {11102, 11106, 11104},
	3: {11104, 11100, 11107},
	4: {11103, 11098, 11106},
	5: {11095, 11101, 11098},
	6: {11096, 11105, 11098},
	7: {11101, 11107, 11099},
	8: {11101, 11095, 11098},
	9: {11104, 11102, 11100},
	10: {11104, 11099, 11107},
	11: {11096, 11095, 11102},
	12: {11103, 11100, 11101},
	13: {11096, 11095, 11106},
	14: {11096, 11097, 11104},
	15: {11094, 11107, 11097},
	16: {11107, 11100, 11093},
	17: {11094, 11095, 11104},
	18: {11105, 11099, 11103},
	19: {11096, 11100, 11095},
	20: {11094, 11096, 11101},
	21: {11107, 11100, 11099},
	22: {11094, 11102, 11105},
	23: {11095, 11105, 11093},
	24: {11094, 11097, 11098},
	25: {11095, 11096, 11104},
	26: {11105, 11100, 11097},
	27: {11095, 11094, 11096},
	28: {11093, 11102, 11097},
	29: {11102, 11093, 11107},
	30: {11098, 11093, 11100},
	31: {11096, 11105, 11107},
	32: {11105, 11103, 11100},
	33: {11099, 11106, 11095},
	34: {11105, 11104, 11100},
	35: {11096, 11100, 11093},
	36: {11104, 11097, 11093},
	37: {11105, 11097, 11098},
	38: {11099, 11095, 11101},
	39: {11103, 11098, 11093},
	40: {11093, 11107, 11100},
	41: {11103, 11093, 11095},
	42: {11094, 11099, 11107},
	43: {11093, 11095, 11096},
}

var XianYiBoxTypes = map[int32]int32{
	11064: 1, // 仙弈铜宝箱·阶段1
	11065: 1, // 仙弈银宝箱·阶段1
	11066: 1, // 仙弈金宝箱·阶段1
	11067: 1, // 仙弈彩宝箱·阶段1
	11071: 3, // 奖励临时宝箱
	11295: 2, // 灵材自选箱
	11296: 2, // 法宝自选箱
	11297: 2, // 金炼法宝自选箱
	11311: 1, // 仙弈铜宝箱·阶段2
	11312: 1, // 仙弈银宝箱·阶段2
	11313: 1, // 仙弈金宝箱·阶段2
	11314: 1, // 仙弈彩宝箱·阶段2
	11315: 1, // 仙弈铜宝箱·阶段3
	11316: 1, // 仙弈银宝箱·阶段3
	11317: 1, // 仙弈金宝箱·阶段3
	11318: 1, // 仙弈彩宝箱·阶段3
	11319: 1, // 1费弈子随机宝箱
	11320: 1, // 2费弈子随机宝箱
	11321: 1, // 3费弈子随机宝箱
	11322: 1, // 4费弈子随机宝箱
	11323: 1, // 5费弈子随机宝箱
	11324: 1, // 仙弈随机灵材箱
	11325: 1, // 仙弈随机法宝箱
	11326: 1, // 仙弈随机金炼法宝箱
	11327: 1, // 仙弈随机弈徽箱
	11328: 2, // 仙弈自选弈徽箱
}

type XianYiEnvMeta struct {
	ID   int32
	Name string
}

var XianYiEnvs = map[int32]XianYiEnvMeta{
	1: {ID: 1, Name: "开局双箓"},
	2: {ID: 2, Name: "二阶金箓"},
	3: {ID: 3, Name: "三境赐金"},
	4: {ID: 4, Name: "积机得金"},
	5: {ID: 5, Name: "天元赐子"},
	6: {ID: 6, Name: "地元赐子"},
	7: {ID: 7, Name: "定品全彩"},
	8: {ID: 8, Name: "幻枰得金"},
	9: {ID: 9, Name: "三徽启局"},
	10: {ID: 10, Name: "徽器双赐"},
	11: {ID: 11, Name: "积机易价"},
	12: {ID: 12, Name: "定品首彩"},
	13: {ID: 13, Name: "定品三彩"},
	14: {ID: 14, Name: "仙棋启箓"},
	15: {ID: 15, Name: "神棋启箓"},
	16: {ID: 16, Name: "定品三才"},
	17: {ID: 17, Name: "七转问道"},
	18: {ID: 18, Name: "积势叠阵"},
	19: {ID: 19, Name: "定品金章"},
	20: {ID: 20, Name: "定品银章"},
	21: {ID: 21, Name: "六胜加冠"},
	22: {ID: 22, Name: "弈徽随缘"},
}

type XianYiStrategyMeta struct {
	ID      int32
	Name    string
	Quality int32 // 1=彩/2=金/3=银（按官方 strategy_quality_id）
	Desc    string
}

var XianYiStrategies = map[int32]XianYiStrategyMeta{
	1: {ID: 1, Name: "聚金守一", Quality: 1, Desc: "立即获得[-1]金，本局利息上限变更为[-2]；若上回合未花费金币则本回合获得的利息必定为利息上限"},
	2: {ID: 2, Name: "探囊摄子", Quality: 1, Desc: "本局游戏买经验花费-[-1]，升级时自动刷新商店并偷最贵[-2]个弈子"},
	3: {ID: 3, Name: "天机再引", Quality: 1, Desc: "刷新[-1]%概率得[-2]次免费刷新"},
	4: {ID: 4, Name: "点化授宝", Quality: 1, Desc: "获得[-1]个随机[-2]星[-3]费弈子+随机[-4]件该弈子的推荐法宝"},
	5: {ID: 5, Name: "首子问道", Quality: 1, Desc: "每次进入新回合获得经验，经验值=备战席最左弈子基础费用"},
	6: {ID: 6, Name: "天赐三才", Quality: 1, Desc: "获得[-1]个随机[-2]星[-3]费+[-4]次刷新+[-5]件随机灵材"},
	7: {ID: 7, Name: "聚金盈满", Quality: 1, Desc: "立即获得[-1]金，本局利息上限变更为[-2]"},
	8: {ID: 8, Name: "斩息问道", Quality: 1, Desc: "本局不再得利息，立即获得[-1]金和[-2]经验，每回合开始时获得[-3]经验"},
	9: {ID: 9, Name: "金衍小成", Quality: 1, Desc: "立即获得[-1]金；回合开始时，金币超[-2]金的部分每[-3]金得[-4]次免费刷新(单次获取上限为[-5])"},
	10: {ID: 10, Name: "金衍大成", Quality: 1, Desc: "立即获得[-1]金；回合开始时，金币超[-2]金的部分每[-3]金得[-4]次免费刷新(单次获取上限为[-5])"},
	11: {ID: 11, Name: "破境赐子", Quality: 1, Desc: "每次升级得[-1]个随机[-2]星弈子+[-3]金（弈子费用=等级-[-4]，最小[-5]，最大[-6]）"},
	12: {ID: 12, Name: "启藏彩箓", Quality: 1, Desc: "下一个奖励回合额外获得[-1]个cai_se宝箱"},
	13: {ID: 13, Name: "化形换子", Quality: 1, Desc: "每次购买经验时，商店中随机[-1]个弈子变化为高[-2]费随机弈子"},
	14: {ID: 14, Name: "散财问道", Quality: 1, Desc: "每次花费金币刷新商店获得[-1]经验"},
	15: {ID: 15, Name: "炼器双灵", Quality: 1, Desc: "获得[-1]件随机灵材+[-2]件随机金炼装备"},
	16: {ID: 16, Name: "对弈冠冕", Quality: 1, Desc: "获得[-1]个神仙冠冕，神仙冠冕装备获得属性：+[-2]%三攻三防生命上限；备注：冠冕使得人口+[-3]，但最终人口上限为[-4]"},
	17: {ID: 17, Name: "妙树赐灵", Quality: 1, Desc: "七宝妙树随机装备必定给推荐装备，立即获得[-1]个暴击灵材"},
	18: {ID: 18, Name: "灵泉五转", Quality: 1, Desc: "立即获得[-1]个随机灵材；之后[-2]回合每回合开始时再次获得[-3]个随机灵材"},
	19: {ID: 19, Name: "易器金箓", Quality: 1, Desc: "回合开始时，装备席上的装备随机变更为同品质的其他装备；立即获得[-1]随机的金炼法宝"},
	20: {ID: 20, Name: "借星耀阵", Quality: 1, Desc: "进入战斗时，阵上随机一个[-1]费弈子暂时升星为[-2]星，并且+[-3]%三攻三防生命上限。与【借星入阵】互斥"},
	21: {ID: 21, Name: "削劫一二", Quality: 1, Desc: "敌人难度-[-1]（最低为[-2]）"},
	22: {ID: 22, Name: "五气朝元", Quality: 2, Desc: "首次购买[-1]/[-2]/[-3]/[-4]/[-5]费时得[-6]/[-7]/[-8]/[-9]/[-10]经验"},
	23: {ID: 23, Name: "天机长明", Quality: 2, Desc: "立刻获得[-1]金和[-2]次免费刷新，之后每回合获得[-3]次免费刷新"},
	24: {ID: 24, Name: "衍子化形", Quality: 2, Desc: "立即获得[-1]个随机[-2]星[-3]费，之后每回合获得[-4]个该弈子的[-5]星版本（奖励回合额外获得[-6]个）"},
	25: {ID: 25, Name: "积胜赐灵", Quality: 2, Desc: "即刻获得[-1]个灵材，每[-2]次战斗胜利再获得[-3]个灵材（最多获得[-4]个）"},
	26: {ID: 26, Name: "五转蓄势", Quality: 2, Desc: "战斗[-1]回合后，在本场战斗中全队造成的全部伤害提升[-2]"},
	27: {ID: 27, Name: "七曜同尘", Quality: 2, Desc: "每[-1]次刷新会刷新出[-2]个同费的弈子（弈子费用=备战席最左弈子的费用；若备战席为空则随机刷新）[-n]与【五运归三】互斥"},
	28: {ID: 28, Name: "三花初聚", Quality: 2, Desc: "现在及后续[-1]回合开始获得[-2]金"},
	29: {ID: 29, Name: "三花满聚", Quality: 2, Desc: "现在及后续[-1]回合开始获得[-2]金"},
	30: {ID: 30, Name: "借星入阵", Quality: 2, Desc: "进入战斗时，阵上随机一个[-1]费弈子暂时升星为[-2]星。与【借星耀阵】互斥"},
	31: {ID: 31, Name: "血契连势", Quality: 2, Desc: "立即获得[-1]金。战斗失败时多掉[-2]点生命但视为保持连胜"},
	32: {ID: 32, Name: "渡劫初赐", Quality: 2, Desc: "现在及每阶段开始时获得[-1]经验和[-2]次免费刷新"},
	33: {ID: 33, Name: "渡劫重赐", Quality: 2, Desc: "现在及每阶段开始时获得[-1]经验和[-2]次免费刷新"},
	34: {ID: 34, Name: "清枰换金", Quality: 2, Desc: "立即出售场上和备战席上所有弈子并获得[-1]倍金币。立即获得[-2]次刷新"},
	35: {ID: 35, Name: "渡星成双", Quality: 2, Desc: "获得[-1]金。购买下个[-2]费升为[-3]星"},
	36: {ID: 36, Name: "虚室生白", Quality: 2, Desc: "立即获得[-1]件随机灵材；回合开始时若备战席上无装备，则获得[-2]经验"},
	37: {ID: 37, Name: "舍金待时", Quality: 2, Desc: "立即失去全部金币，[-1]回合后获得[-2]金币"},
	38: {ID: 38, Name: "疏席问道", Quality: 2, Desc: "回合开始时，备战席角色≤[-1]名则获得[-2]点经验"},
	39: {ID: 39, Name: "密席问道", Quality: 2, Desc: "回合开始时，备战席角色≥[-1]名则获得[-2]点经验"},
	40: {ID: 40, Name: "残局拾金", Quality: 2, Desc: "战斗结束时，每剩余[-1]回合则获得[-2]金币 (单次上限[-3]金币)"},
	41: {ID: 41, Name: "固本回春", Quality: 2, Desc: "立刻获得[-1]金币+[-2]点生命+[-3]点生命上限。战斗结束时，每剩[-4]回合恢复[-5]点生命(上限[-6]点)"},
	42: {ID: 42, Name: "散金易子", Quality: 2, Desc: "扣除身上金币（最多扣除[-1]），每[-2]个金币得[-3]个随机[-4]费[-5]弈子(最多[-6]个)+[-7]金"},
	43: {ID: 43, Name: "天元择仙", Quality: 2, Desc: "立即获得[-1]个[-2]费[-1]星弈子自选箱和[-3]个随机灵材"},
	44: {ID: 44, Name: "易器灵箓", Quality: 2, Desc: "回合开始时，装备席上的装备随机变更为同品质的其他装备；立即获得[-1]随机灵材"},
	45: {ID: 45, Name: "返璞化器", Quality: 2, Desc: "立即得[-1]件基础法宝，[-2]回合后获得[-3]件灵材。出售弈子时，弈子身上的基础法宝拆分成灵材[-n]与【合璧得机】互斥"},
	46: {ID: 46, Name: "淬器造宝", Quality: 2, Desc: "立即获得[-1]个重铸器和[-2]个拆卸器。对灵材使用重铸器时使其变随机一个基础法宝"},
	47: {ID: 47, Name: "削劫六重", Quality: 2, Desc: "敌人难度-[-1]（最低为[-2]）"},
	48: {ID: 48, Name: "临劫得金", Quality: 3, Desc: "进入首领回合时，获得[-1]金"},
	49: {ID: 49, Name: "临劫厚赐", Quality: 3, Desc: "进入首领回合时，获得[-1]金"},
	50: {ID: 50, Name: "醍醐灌顶", Quality: 3, Desc: "立刻获得[-1]点经验"},
	51: {ID: 51, Name: "天机十一", Quality: 3, Desc: "立刻获得[-1]次免费刷新"},
	52: {ID: 52, Name: "四象初阵", Quality: 3, Desc: "立刻获得[-1]个随机[-2]费[-3]星弈子"},
	53: {ID: 53, Name: "四象中阵", Quality: 3, Desc: "立刻获得[-1]个随机[-2]费[-3]星弈子"},
	54: {ID: 54, Name: "四象上阵", Quality: 3, Desc: "立刻获得[-1]个随机[-2]费[-3]星弈子"},
	55: {ID: 55, Name: "守一得机", Quality: 3, Desc: "若上回合未花费金币，则在回合开始时立即获得[-1]次免费刷新"},
	56: {ID: 56, Name: "收官厚赐", Quality: 3, Desc: "最后一个奖励回合开始时获得[-1]金"},
	57: {ID: 57, Name: "连势四起", Quality: 3, Desc: "立即获得[-1]金币。将当前连胜数设定为[-2]"},
	58: {ID: 58, Name: "天元镇位", Quality: 3, Desc: "主战[-1]号位获得[-2]%伤害加成和[-3]%生命上限"},
	59: {ID: 59, Name: "集仙返金", Quality: 3, Desc: "每次购[-1]个[-2]费弈子就获得[-3]金"},
	60: {ID: 60, Name: "灵金初赐", Quality: 3, Desc: "获得[-1]件随机灵材和[-2]金币"},
	61: {ID: 61, Name: "灵金盈赐", Quality: 3, Desc: "获得[-1]件随机灵材和[-2]金币"},
	62: {ID: 62, Name: "四转初赐", Quality: 3, Desc: "获得[-1]金币，[-2]回合后再获得[-3]金币"},
	63: {ID: 63, Name: "四转重赐", Quality: 3, Desc: "获得[-1]金币，[-2]回合后再获得[-3]金币"},
	64: {ID: 64, Name: "九转赐金", Quality: 3, Desc: "弈手升到[-1]级时获得[-2]金币"},
	65: {ID: 65, Name: "合璧得机", Quality: 3, Desc: "每次合成装备时获得[-1]次免费刷新。注该策略与“返璞化器”的策略互斥。[-n]与【返璞化器】互斥"},
	66: {ID: 66, Name: "闭关三席", Quality: 3, Desc: "[-1]回合内仅备战席上仅[-2]个空格生效。随后获得[-3]个灵材"},
	67: {ID: 67, Name: "戒市三转", Quality: 3, Desc: "[-1]回合内不能打开商店。随后获得[-2]金币"},
	68: {ID: 68, Name: "移形换席", Quality: 3, Desc: "立即获得[-1]个随机[-2]费[-3]弈子，星级不变。回合开始时，最右边的[-4]备战席上的弈子会变成随机的同费弈子"},
	69: {ID: 69, Name: "五运归三", Quality: 3, Desc: "立即获得[-1]次刷新。下次及每[-2]次刷新商店时，商店中全部为[-3]费弈子[-n]与【七曜同尘】互斥"},
	70: {ID: 70, Name: "终劫回春", Quality: 3, Desc: "本局游戏阶段三最终首领战胜利时恢复[-1]点生命"},
	71: {ID: 71, Name: "五子登阶", Quality: 3, Desc: "立即获得[-1]个随机[-2]费+[-3]个随机[-4]费+[-5]个随机[-6]费"},
	72: {ID: 72, Name: "灵赐双星", Quality: 3, Desc: "立即获得[-1]灵材和[-2]个随机[-3]费[-4]星弈子"},
	73: {ID: 73, Name: "灵赐天元", Quality: 3, Desc: "立即获得[-1]灵材、[-2]个随机[-3]费[-1]星弈子和[-4]个金币"},
	74: {ID: 74, Name: "易器凡箓", Quality: 3, Desc: "回合开始时，装备席上的装备随机变更为同品质的其他装备；立即获得[-1]随机灵材"},
	75: {ID: 75, Name: "十转金章", Quality: 3, Desc: "[-1]回合后得[-2]个金炼法宝自选箱"},
	76: {ID: 76, Name: "七宝妙树", Quality: 3, Desc: "立即获得[-1]个七宝妙树"},
	77: {ID: 77, Name: "阵缘共鸣", Quality: 3, Desc: "每激活[-1]羁绊，阵上角色获得[-2]%三攻三防"},
	78: {ID: 78, Name: "四御护主", Quality: 3, Desc: "当辅战角色>=[-1]时，己方主战角色获得[-2]%三攻三防"},
	79: {ID: 79, Name: "开局起势", Quality: 3, Desc: "进入战斗时获得[-1]点气势/[-2]点辅战能量"},
	80: {ID: 80, Name: "超凡跃阶", Quality: 3, Desc: "阵上的弈子永久变化为比自身高[-1]费随机弈子，星级不变（费用最高为[-2])，立即获得[-3]拆卸器"},
	81: {ID: 81, Name: "清枰换机", Quality: 3, Desc: "出售全部弈子，立即获得[-1]次刷新"},
	82: {ID: 82, Name: "重子拾金", Quality: 3, Desc: "立即获得[-1]次免费刷新。刷新商店时若出现相同弈子则获得[-2]金"},
	83: {ID: 83, Name: "残局护元", Quality: 3, Desc: "战斗结束时每有[-1]个主战弈子存活则获得[-2]金币。立即获得[-3]个生命灵材"},
	84: {ID: 84, Name: "金丹三转", Quality: 3, Desc: "立即获得[-1]个随机[-2]费和[-3]金币"},
	85: {ID: 85, Name: "金丹四转", Quality: 3, Desc: "立即获得[-1]个随机[-2]费和[-3]金币"},
	86: {ID: 86, Name: "培元添寿", Quality: 3, Desc: "立即获得[-1]点弈手生命和[-2]生命上限"},
	87: {ID: 87, Name: "利势初振", Quality: 3, Desc: "立即获得[-1]金；己方主战辅战三攻+[-2]%"},
	88: {ID: 88, Name: "利势大振", Quality: 3, Desc: "立即获得[-1]金；己方主战辅战三攻+[-2]%"},
	89: {ID: 89, Name: "九转加冠", Quality: 3, Desc: "弈手等级提升到[-1]级时获得神仙冠冕*[-2]"},
	90: {ID: 90, Name: "劫余拾宝", Quality: 3, Desc: "每损失[-1]点生命立即获得[-2]金和[-3]个随机灵材"},
	91: {ID: 91, Name: "择灵自取", Quality: 3, Desc: "获得灵材时更改为获得灵材自选箱。立即获得[-1]个灵材"},
	92: {ID: 92, Name: "舍身待宝", Quality: 3, Desc: "立即扣除[-1]生命，[-2]回合后获得[-3]个灵材自选箱"},
	93: {ID: 93, Name: "凡尘结阵", Quality: 3, Desc: "己方阵上每有[-1]个[-2]费弈子，则阵上角色获得[-3]%伤害加成和[-4]%伤害减免。[-5]星[-6]费弈子获得双倍加成"},
	94: {ID: 94, Name: "天诛斩魁", Quality: 3, Desc: "战斗中每波开始时对最高血量的敌人造成等同于己方角色三攻最高值[-1]%的伤害"},
	95: {ID: 95, Name: "削劫三重", Quality: 3, Desc: "敌人难度-[-1]（最低为[-2]）"},
}

type XianYiSkillBookNode struct {
	ID       int32
	BookType int32 // 1=常驻, 2=赛季
	Cost     int32
	Prereqs  []int32
	Desc     string
}

var XianYiSkillBookNodes = []XianYiSkillBookNode{
	{ID: 1, BookType: 1, Cost: 20, Prereqs: []int32{}, Desc: "选对弈环境时可刷新 1 次，重置所有选项"},
	{ID: 2, BookType: 1, Cost: 20, Prereqs: []int32{1}, Desc: "己方全体三攻+5%"},
	{ID: 3, BookType: 1, Cost: 20, Prereqs: []int32{1}, Desc: "己方生命上限+5%"},
	{ID: 4, BookType: 1, Cost: 20, Prereqs: []int32{1}, Desc: "己方全体三防+5%"},
	{ID: 5, BookType: 1, Cost: 20, Prereqs: []int32{2, 3, 4}, Desc: "通关第一阶段/第二阶段首领回合时，分别随机获得1件随机灵材"},
	{ID: 6, BookType: 1, Cost: 20, Prereqs: []int32{5}, Desc: "己方全体攻击概率属性+50"},
	{ID: 7, BookType: 1, Cost: 20, Prereqs: []int32{5}, Desc: "己方全体防御概率属性+50"},
	{ID: 8, BookType: 1, Cost: 20, Prereqs: []int32{5}, Desc: "己方初始气势+10/初始能量+5"},
	{ID: 9, BookType: 1, Cost: 20, Prereqs: []int32{6}, Desc: "选择对弈策略时，每个策略可分别刷新1次"},
	{ID: 10, BookType: 1, Cost: 20, Prereqs: []int32{7}, Desc: "连胜数为 0 时仍得 1 金连胜奖励"},
	{ID: 11, BookType: 1, Cost: 20, Prereqs: []int32{8}, Desc: "开局获得1件随机灵材"},
	{ID: 12, BookType: 1, Cost: 20, Prereqs: []int32{9}, Desc: "己方全体伤害加成+5%"},
	{ID: 13, BookType: 1, Cost: 20, Prereqs: []int32{10}, Desc: "己方全体伤害减免+5%"},
	{ID: 14, BookType: 1, Cost: 20, Prereqs: []int32{11}, Desc: "己方回合气势恢复+3"},
	{ID: 15, BookType: 1, Cost: 20, Prereqs: []int32{12, 13, 14}, Desc: "每回合战斗结束时恢复2点弈手生命值"},
	{ID: 16, BookType: 2, Cost: 20, Prereqs: []int32{}, Desc: "击败第一/第二阶段首领时，若剩余回合数不少于7回合则恢复20点弈手生命"},
	{ID: 17, BookType: 2, Cost: 20, Prereqs: []int32{16}, Desc: "己方全体三攻+3%"},
	{ID: 18, BookType: 2, Cost: 20, Prereqs: []int32{16}, Desc: "己方生命上限+3%"},
	{ID: 19, BookType: 2, Cost: 20, Prereqs: []int32{16}, Desc: "己方全体三防+3%"},
	{ID: 20, BookType: 2, Cost: 20, Prereqs: []int32{17, 18, 19}, Desc: "每阶段开始时分别额外获得2/4/6个金币"},
	{ID: 21, BookType: 2, Cost: 20, Prereqs: []int32{20}, Desc: "己方全体伤害加成+2%"},
	{ID: 22, BookType: 2, Cost: 20, Prereqs: []int32{20}, Desc: "己方全体伤害减免+2%"},
	{ID: 23, BookType: 2, Cost: 20, Prereqs: []int32{21}, Desc: "己方全体攻击概率属性+25"},
	{ID: 24, BookType: 2, Cost: 20, Prereqs: []int32{20}, Desc: "己方全体防御概率属性+25"},
	{ID: 25, BookType: 2, Cost: 20, Prereqs: []int32{22}, Desc: "己方回合气势恢复+1"},
	{ID: 26, BookType: 2, Cost: 20, Prereqs: []int32{23}, Desc: "己方初始气势+10/初始能量+5"},
	{ID: 27, BookType: 2, Cost: 20, Prereqs: []int32{23, 24}, Desc: "己方全体三攻+3%"},
	{ID: 28, BookType: 2, Cost: 20, Prereqs: []int32{24, 25}, Desc: "己方生命上限+3%"},
	{ID: 29, BookType: 2, Cost: 20, Prereqs: []int32{25}, Desc: "己方全体三防+3%"},
	{ID: 30, BookType: 2, Cost: 20, Prereqs: []int32{26, 27, 28, 29}, Desc: "弈手生命值首次降到50及以下时，获得5金币"},
	{ID: 31, BookType: 2, Cost: 20, Prereqs: []int32{30}, Desc: "己方全体三攻+3%"},
	{ID: 32, BookType: 2, Cost: 20, Prereqs: []int32{30}, Desc: "己方生命上限+3%"},
	{ID: 33, BookType: 2, Cost: 20, Prereqs: []int32{30}, Desc: "己方全体三防+3%"},
	{ID: 34, BookType: 2, Cost: 20, Prereqs: []int32{31, 32, 33}, Desc: "击败第三阶段首领时，若剩余回合数不少于7回合则恢复30点弈手生命"},
	{ID: 35, BookType: 2, Cost: 20, Prereqs: []int32{34}, Desc: "己方全体攻击概率属性+25"},
	{ID: 36, BookType: 2, Cost: 20, Prereqs: []int32{34}, Desc: "己方全体防御概率属性+25"},
	{ID: 37, BookType: 2, Cost: 20, Prereqs: []int32{35}, Desc: "己方全体伤害加成+2%"},
	{ID: 38, BookType: 2, Cost: 20, Prereqs: []int32{34}, Desc: "己方全体伤害减免+2%"},
	{ID: 39, BookType: 2, Cost: 20, Prereqs: []int32{36}, Desc: "己方初始气势+10/初始能量+5"},
	{ID: 40, BookType: 2, Cost: 20, Prereqs: []int32{37}, Desc: "己方回合气势恢复+1"},
	{ID: 41, BookType: 2, Cost: 20, Prereqs: []int32{37, 38}, Desc: "己方全体攻击概率属性+25"},
	{ID: 42, BookType: 2, Cost: 20, Prereqs: []int32{38, 39}, Desc: "己方全体防御概率属性+25"},
	{ID: 43, BookType: 2, Cost: 20, Prereqs: []int32{39}, Desc: "己方回合气势恢复+1"},
	{ID: 44, BookType: 2, Cost: 20, Prereqs: []int32{40, 41, 42, 43}, Desc: "第二位面开始时额外获得1个重铸器"},
	{ID: 45, BookType: 2, Cost: 20, Prereqs: []int32{44}, Desc: "己方全体伤害加成+2%"},
	{ID: 46, BookType: 2, Cost: 20, Prereqs: []int32{44}, Desc: "己方全体伤害减免+2%"},
	{ID: 47, BookType: 2, Cost: 20, Prereqs: []int32{45}, Desc: "己方全体三攻+3%"},
	{ID: 48, BookType: 2, Cost: 20, Prereqs: []int32{44}, Desc: "己方生命上限+3%"},
	{ID: 49, BookType: 2, Cost: 20, Prereqs: []int32{46}, Desc: "己方全体攻击概率属性+25"},
	{ID: 50, BookType: 2, Cost: 20, Prereqs: []int32{47}, Desc: "己方全体防御概率属性+25"},
	{ID: 51, BookType: 2, Cost: 20, Prereqs: []int32{47, 48}, Desc: "己方全体三防+3%"},
	{ID: 52, BookType: 2, Cost: 20, Prereqs: []int32{48, 49}, Desc: "己方初始气势+10/初始能量+5"},
	{ID: 53, BookType: 2, Cost: 20, Prereqs: []int32{49}, Desc: "己方回合气势恢复+1"},
	{ID: 54, BookType: 2, Cost: 20, Prereqs: []int32{50, 51, 52, 53}, Desc: "战斗后生命值扣除至0及以下时将生命值恢复至1，每个弈局限生效1次"},
}

var XianYiLevelExp = map[int8]int32{
	1: 0,
	2: 2,
	3: 2,
	4: 8,
	5: 20,
	6: 32,
	7: 40,
	8: 56,
	9: 64,
	10: 80,
}

type XianYiChallengeMissionMeta struct {
	ID    int32
	Tab   int32
	Type  int32
	Value int32
}

var XianYiChallengeMissions = map[int32]XianYiChallengeMissionMeta{
	1: {ID: 1, Tab: 1, Type: 1, Value: 10},
	2: {ID: 2, Tab: 1, Type: 2, Value: 400},
	3: {ID: 3, Tab: 1, Type: 3, Value: 1},
	4: {ID: 4, Tab: 1, Type: 4, Value: 1},
	5: {ID: 5, Tab: 1, Type: 5, Value: 1},
	6: {ID: 6, Tab: 1, Type: 6, Value: 1},
	7: {ID: 7, Tab: 1, Type: 7, Value: 1},
	8: {ID: 8, Tab: 1, Type: 8, Value: 1},
	9: {ID: 9, Tab: 1, Type: 9, Value: 100},
	10: {ID: 10, Tab: 2, Type: 10, Value: 1},
	11: {ID: 11, Tab: 2, Type: 11, Value: 1},
	12: {ID: 12, Tab: 2, Type: 12, Value: 1},
	13: {ID: 13, Tab: 2, Type: 13, Value: 1},
	14: {ID: 14, Tab: 2, Type: 14, Value: 1},
	15: {ID: 15, Tab: 2, Type: 15, Value: 1},
	16: {ID: 16, Tab: 2, Type: 16, Value: 1},
	17: {ID: 17, Tab: 2, Type: 17, Value: 1},
	18: {ID: 18, Tab: 2, Type: 18, Value: 1},
	19: {ID: 19, Tab: 2, Type: 19, Value: 1},
	20: {ID: 20, Tab: 2, Type: 20, Value: 1},
	21: {ID: 21, Tab: 2, Type: 21, Value: 1},
	22: {ID: 22, Tab: 2, Type: 22, Value: 7},
	23: {ID: 23, Tab: 3, Type: 23, Value: 1},
	24: {ID: 24, Tab: 3, Type: 24, Value: 5},
	25: {ID: 25, Tab: 3, Type: 25, Value: 1},
	26: {ID: 26, Tab: 3, Type: 26, Value: 7},
	27: {ID: 27, Tab: 3, Type: 27, Value: 120},
	28: {ID: 28, Tab: 3, Type: 28, Value: 24},
	29: {ID: 29, Tab: 3, Type: 29, Value: 1},
}

// XianYiFindCraftResult 查询两件灵材 (matA, matB) 能否合成基础法宝或冠冕。
func XianYiFindCraftResult(matA, matB int32) (XianYiEquipMeta, bool) {
	for _, eq := range XianYiEquips {
		if eq.Mat1 == 0 || eq.Mat2 == 0 {
			continue
		}
		if (eq.Mat1 == matA && eq.Mat2 == matB) || (eq.Mat1 == matB && eq.Mat2 == matA) {
			return eq, true
		}
	}
	return XianYiEquipMeta{}, false
}
