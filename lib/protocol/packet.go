package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// TLV 数据标签类型
const (
	TagShort1 = 1 // 16位有符号大端整数
	TagByte   = 2 // 8位有符号整数
	TagShort2 = 3 // 16位有符号大端整数
	TagInt1   = 4 // 32位有符号大端整数
	TagInt2   = 5 // 32位有符号大端整数
	TagString = 6 // 变长字符串，前2字节为大端长度
	TagRaw    = 7 // 原始字节切片，前2字节为大端长度
)

// 协议操作码
const (
	OpLoginGateway          = 1052 // 登录响应及 TCP 网关地址下发
	OpServerList            = 1073 // 服务器分区列表
	OpClientLogin           = 1090 // 账号密码登录请求
	OpQueryLogin            = 1067 // 次级登录校验请求
	OpCreateCharacter       = 1001 // 创建新角色
	OpChat                  = 1004 // 多频道聊天
	OpMovement              = 1005 // 地图移动与坐标同步
	OpPlayerBaseData        = 1006 // 角色基础属性与气血法力下发
	OpCameraAnchor          = 1010 // 相机锚点与黑屏解除
	OpOtherPlayerAppearance = 1014 // 场景内其他角色外观同步与查询
	OpSelectCharacter       = 1081 // 选定角色进入游戏
	OpCharacterList         = 1080 // 账号下已有角色列表
	OpOpenCreationUI        = 1082 // 打开创角界面
	OpMapInfo               = 1110 // 地图编号与名称下发
	OpSkillPacket           = 1103 // 技能与招式配置
	OpMapPortals            = 1126 // 场景传送阵下发
	OpPetData               = 1127 // 宠物与坐骑属性面板
	OpAllocatePoints        = 1128 // 分配自由潜能点
	OpManualLevelUp         = 1129 // 手动升级
	OpPetControl            = 1130 // 宠物与坐骑状态及跟随控制
	OpPetAttr               = 1134 // 宠物属性与状态详情同步
	OpMailPoll              = 1303 // 邮件轮询
	OpMailBadge             = 1500 // 邮件未读信封图标状态同步
	OpMapAssets             = 1407 // 地图图元矩阵与网格数据下发
	OpMallPacket            = 1508 // 仙晶商城与贵宾商店
	OpMaterialSynth         = 1520 // 材料合成与分解
	OpShortcut              = 1523 // 快捷栏同步与自定义设置
	OpAnnouncementResp      = 1527 // 系统公告与传音响应
	OpAnnouncementQuery     = 1528 // 公告与信道查询请求
	OpActivityPoll          = 1529 // 活动公告轮询
	OpBulletinBoard         = 1533 // 登录公告弹窗与系统公告面板（Form 87）
	OpHeartbeat             = 1074 // 心跳保活
	OpSystemNotice          = 1044 // 系统公告通知
	OpBattleReward          = 1049 // 战后经验银两修为与掉落横幅通知
	OpUIForm                = 1608 // 动态 UI 窗体交互
	OpSpecialShop           = 1601 // 特殊货币商店（通宝/积分/声望/功德商店，Form 7）
	OpSectDescription       = 1602 // 门派说明与加点推荐查询
	OpAppearance            = 1603 // 角色装备、武器及羽翼外观下发
	OpFabaoAppearance       = 1180 // 法宝地图环绕外观显示与隐藏
	OpDynamicMenu           = 1612 // 动态主菜单注入与点击交互
	OpLineSync              = 1702 // 当前分线编号同步
	OpSceneResource         = 1617 // 场景通行边界与跳点查询
	OpNPCData               = 2030 // 场景常驻 NPC 下发
	OpTaskDialog            = 2032 // 原生任务与批量输入弹窗（Form 6）
	OpWarehouseMeta         = 1107 // 仓库容量与权限元数据同步
	OpStatRespec            = 2403 // 人物洗点面板与潜能重置
	OpNPCInteract           = 2405 // NPC 点击交互
	OpNPCDialog             = 1176 // NPC 对话弹窗
	OpShopPacket            = 1033 // NPC 商店购买
	OpInventorySync         = 1008 // 背包物品同步
	OpInventoryAction       = 1009 // 物品穿戴、卸下、使用与整理
	OpItemDetail            = 1032 // 物品详情查看
	OpPlayerWealth          = 1017 // 角色财富与数值属性同步
	OpBattleControl         = 1040 // 战斗回合状态与动画控制
	OpBattleCommand         = 1041 // 战斗回合操作指令
	OpBattleAction          = 1042 // 战斗单位出手动作与受击效果
	OpBattleUnit            = 1048 // 参战单位属性下发
	OpBattleEffect          = 1059 // 战斗伤害、治疗与状态飘字
	OpBattleInstant         = 1060 // 战斗开场状态与冷却同步
	OpSparPacket            = 1157 // 玩家切磋请求与应答
	OpBattleInteract        = 1158 // 强杀与观战请求
	OpTeamControl           = 1023 // 组队创建、邀请、申请、离队与跟随控制
	OpTeamRoster            = 1026 // 队伍成员名单同步
	OpTeamFollowMove        = 1038 // 队长移动带动跟随队员同步位移
	OpFriend                = 1019 // 好友、加友与黑名单社交同步
	OpUITextInjector        = 2500 // UI 文本与排版注入
)

// Element 单个 TLV 数据单元
type Element struct {
	Tag   byte
	Value any // int8, int16, int32, string 或 []byte
}

// Packet 二进制网络封包，由操作码与顺序排列的 TLV 元素组成
type Packet struct {
	OpCode   uint16
	Elements []Element
}

// NewPacket 创建指定操作码的空封包
func NewPacket(opCode uint16) *Packet {
	return &Packet{
		OpCode:   opCode,
		Elements: make([]Element, 0),
	}
}

func (p *Packet) AddByte(v int8) *Packet {
	p.Elements = append(p.Elements, Element{Tag: TagByte, Value: v})
	return p
}

func (p *Packet) AddShort(v int16) *Packet {
	p.Elements = append(p.Elements, Element{Tag: TagShort2, Value: v})
	return p
}

func (p *Packet) AddInt(v int32) *Packet {
	p.Elements = append(p.Elements, Element{Tag: TagInt1, Value: v})
	return p
}

func (p *Packet) AddString(v string) *Packet {
	p.Elements = append(p.Elements, Element{Tag: TagString, Value: v})
	return p
}

func (p *Packet) AddBytes(v []byte) *Packet {
	p.Elements = append(p.Elements, Element{Tag: TagRaw, Value: v})
	return p
}

func (p *Packet) GetByte(index int) (int8, bool) {
	if index < 0 || index >= len(p.Elements) {
		return 0, false
	}
	v, ok := p.Elements[index].Value.(int8)
	return v, ok
}

func (p *Packet) GetShort(index int) (int16, bool) {
	if index < 0 || index >= len(p.Elements) {
		return 0, false
	}
	v, ok := p.Elements[index].Value.(int16)
	return v, ok
}

func (p *Packet) GetInt(index int) (int32, bool) {
	if index < 0 || index >= len(p.Elements) {
		return 0, false
	}
	v, ok := p.Elements[index].Value.(int32)
	return v, ok
}

// GetInteger 读取整型元素并转为 int64，兼容 Byte、Short 与 Int 标签
func (p *Packet) GetInteger(index int) (int64, bool) {
	if index < 0 || index >= len(p.Elements) {
		return 0, false
	}
	switch v := p.Elements[index].Value.(type) {
	case int8:
		return int64(v), true
	case int16:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	default:
		return 0, false
	}
}

func (p *Packet) GetString(index int) (string, bool) {
	if index < 0 || index >= len(p.Elements) {
		return "", false
	}
	v, ok := p.Elements[index].Value.(string)
	return v, ok
}

func (p *Packet) GetBytes(index int) ([]byte, bool) {
	if index < 0 || index >= len(p.Elements) {
		return nil, false
	}
	v, ok := p.Elements[index].Value.([]byte)
	return v, ok
}

// Encode 将封包编码为大端序 TLV 二进制字节流
func (p *Packet) Encode() ([]byte, error) {
	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.BigEndian, p.OpCode); err != nil {
		return nil, err
	}
	for _, el := range p.Elements {
		if err := binary.Write(buf, binary.BigEndian, el.Tag); err != nil {
			return nil, err
		}
		switch v := el.Value.(type) {
		case int8:
			if err := binary.Write(buf, binary.BigEndian, v); err != nil {
				return nil, err
			}
		case int16:
			if err := binary.Write(buf, binary.BigEndian, v); err != nil {
				return nil, err
			}
		case int32:
			if err := binary.Write(buf, binary.BigEndian, v); err != nil {
				return nil, err
			}
		case string:
			b := []byte(v)
			if len(b) > math.MaxUint16 {
				return nil, fmt.Errorf("string element too long: %d", len(b))
			}
			if err := binary.Write(buf, binary.BigEndian, uint16(len(b))); err != nil {
				return nil, err
			}
			if _, err := buf.Write(b); err != nil {
				return nil, err
			}
		case []byte:
			if len(v) > math.MaxUint16 {
				return nil, fmt.Errorf("bytes element too long: %d", len(v))
			}
			if err := binary.Write(buf, binary.BigEndian, uint16(len(v))); err != nil {
				return nil, err
			}
			if _, err := buf.Write(v); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unsupported element type: %T", el.Value)
		}
	}
	return buf.Bytes(), nil
}

// ReadPacket 从输入流读取并解析单个 TLV 封包
func ReadPacket(reader io.Reader) (*Packet, error) {
	var opCode uint16
	if err := binary.Read(reader, binary.BigEndian, &opCode); err != nil {
		return nil, err
	}
	p := NewPacket(opCode)
	for {
		var tag byte
		err := binary.Read(reader, binary.BigEndian, &tag)
		if err == io.EOF {
			break
		}
		if err != nil {
			return p, err
		}
		switch tag {
		case TagShort1, TagShort2:
			var val int16
			if err := binary.Read(reader, binary.BigEndian, &val); err != nil {
				return p, err
			}
			p.Elements = append(p.Elements, Element{Tag: tag, Value: val})
		case TagByte:
			var val int8
			if err := binary.Read(reader, binary.BigEndian, &val); err != nil {
				return p, err
			}
			p.Elements = append(p.Elements, Element{Tag: tag, Value: val})
		case TagInt1, TagInt2:
			var val int32
			if err := binary.Read(reader, binary.BigEndian, &val); err != nil {
				return p, err
			}
			p.Elements = append(p.Elements, Element{Tag: tag, Value: val})
		case TagString:
			var length uint16
			if err := binary.Read(reader, binary.BigEndian, &length); err != nil {
				return p, err
			}
			buf := make([]byte, length)
			if _, err := io.ReadFull(reader, buf); err != nil {
				return p, err
			}
			p.Elements = append(p.Elements, Element{Tag: tag, Value: string(buf)})
		case TagRaw:
			var length uint16
			if err := binary.Read(reader, binary.BigEndian, &length); err != nil {
				return p, err
			}
			buf := make([]byte, length)
			if _, err := io.ReadFull(reader, buf); err != nil {
				return p, err
			}
			p.Elements = append(p.Elements, Element{Tag: tag, Value: buf})
		default:
			return p, errors.New("unknown tag type encountered")
		}
	}
	return p, nil
}

// WritePacket 编码封包并写入输出流
func WritePacket(writer io.Writer, pkt *Packet) error {
	data, err := pkt.Encode()
	if err != nil {
		return err
	}
	_, err = writer.Write(data)
	return err
}

// ReadFrame 按 2 字节大端长度前缀读取并解析单个封包
func ReadFrame(reader io.Reader) (*Packet, error) {
	var frameLen uint16
	if err := binary.Read(reader, binary.BigEndian, &frameLen); err != nil {
		return nil, err
	}
	if frameLen < 2 {
		return nil, errors.New("frame length too short")
	}
	packetLen := frameLen - 2
	data := make([]byte, packetLen)
	if _, err := io.ReadFull(reader, data); err != nil {
		return nil, err
	}
	return ReadPacket(bytes.NewReader(data))
}

// ReadClientFrame 读取客户端上行封包，并在遇到客户端偶发竞态导致的 0 长度心跳坏帧（00 00 04 32 02 <byte>）时自动恢复流同步
func ReadClientFrame(reader io.Reader) (*Packet, error) {
	var frameLen uint16
	if err := binary.Read(reader, binary.BigEndian, &frameLen); err != nil {
		return nil, err
	}
	if frameLen == 0 {
		var probe [4]byte
		if _, err := io.ReadFull(reader, probe[:]); err != nil {
			return nil, err
		}
		if binary.BigEndian.Uint16(probe[0:2]) == OpHeartbeat && probe[2] == TagByte {
			pkt := NewPacket(OpHeartbeat)
			pkt.AddByte(int8(probe[3]))
			return pkt, nil
		}
		return nil, fmt.Errorf("frame length zero with unrecoverable prefix %x", probe)
	}
	if frameLen < 2 {
		return nil, errors.New("frame length too short")
	}
	packetLen := frameLen - 2
	data := make([]byte, packetLen)
	if _, err := io.ReadFull(reader, data); err != nil {
		return nil, err
	}
	return ReadPacket(bytes.NewReader(data))
}

// EncodeFrame 将封包编码为带 2 字节大端总长度前缀（含前缀自身 2 字节）的完整字节帧
func EncodeFrame(pkt *Packet) ([]byte, error) {
	data, err := pkt.Encode()
	if err != nil {
		return nil, err
	}
	if 2+len(data) > math.MaxUint16 {
		return nil, fmt.Errorf("frame length exceeds uint16 limit: %d", 2+len(data))
	}
	frameLen := uint16(2 + len(data))
	frame := make([]byte, frameLen)
	binary.BigEndian.PutUint16(frame[:2], frameLen)
	copy(frame[2:], data)
	return frame, nil
}

// OpPlayerWealth (1017) 常用角色属性与货币字段编号
const (
	WealthAttrLevel      int32 = 5
	WealthAttrHP         int32 = 10
	WealthAttrMaxHP      int32 = 11
	WealthAttrMP         int32 = 12
	WealthAttrMaxMP      int32 = 13
	WealthAttrSP         int32 = 14
	WealthAttrSilver     int32 = 15
	WealthAttrCrystal    int32 = 17
	WealthAttrRealmBadge int32 = 39
	WealthAttrReserve    int32 = 40
	WealthAttrExp        int32 = 45
)

// ReadHandshake 读取客户端建立 TCP 连接后的 2 字节握手头
func ReadHandshake(reader io.Reader) ([2]byte, error) {
	var handshake [2]byte
	_, err := io.ReadFull(reader, handshake[:])
	return handshake, err
}

// WriteFrame 为封包加上 2 字节大端总长度前缀（含前缀自身 2 字节）后单次写入输出流
func WriteFrame(writer io.Writer, pkt *Packet) error {
	frame, err := EncodeFrame(pkt)
	if err != nil {
		return err
	}
	_, err = writer.Write(frame)
	return err
}
