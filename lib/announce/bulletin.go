package announce

import "tw_wind/lib/protocol"

// BulletinParagraph 登录公告弹窗（Form 87）的单个段落
type BulletinParagraph struct {
	Text     string
	Centered bool
}

// DefaultLoginBulletinParagraphs 返回登录公告弹窗默认展示内容
func DefaultLoginBulletinParagraphs() []BulletinParagraph {
	return []BulletinParagraph{
		{Text: "*6《天问修真》游戏公告", Centered: true},
		{Text: "*0当前已开放以下玩法与功能：", Centered: false},
		{Text: "*9【角色养成】_*0开放全门派技能、手动升级、洗点与双属性切换；云游真人处可用经验兑换潜能点；开放修为、武魂十三星宿及魔魂系统。", Centered: false},
		{Text: "*9【装备羽翼】_*0开放装备打造、鉴定、追加、打孔、灵石镶嵌与套装效果；羽翼大师处支持羽翼进阶、重铸与羽毛镶嵌。", Centered: false},
		{Text: "*9【背包合成】_*0随身背包与材料背包支持整理、合并、拆分与丢弃，仓库支持存取；材料合成宗师处开放合成、快速合成与分解。", Centered: false},
		{Text: "*9【交互战斗】_*0开放组队、好友与黑名单、世界和私聊频道、切磋观战、宠物培养、信件收发及随身商店。", Centered: false},
		{Text: "*6祝各位道友修行顺遂，按右软键或点击右下角关闭本窗口。", Centered: false},
	}
}

// BuildBulletinPackets 构建深蓝色可滚动系统公告窗体（Form 87）的完整 OpCode 1533 封包序列
func BuildBulletinPackets(paragraphs []BulletinParagraph) []*protocol.Packet {
	pkts := make([]*protocol.Packet, 0, len(paragraphs)+2)
	pkts = append(pkts, protocol.NewPacket(protocol.OpBulletinBoard).AddByte(0))
	for _, para := range paragraphs {
		var centered int8
		if para.Centered {
			centered = 1
		}
		pkts = append(pkts, protocol.NewPacket(protocol.OpBulletinBoard).
			AddByte(2).
			AddInt(0).
			AddString(para.Text).
			AddByte(centered))
	}
	pkts = append(pkts, protocol.NewPacket(protocol.OpBulletinBoard).AddByte(1))
	return pkts
}
