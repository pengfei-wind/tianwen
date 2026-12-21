package ui

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"strings"

	"tw_wind/lib/protocol"
)

// 动态窗体通用尺寸、控件类型、状态标志与布局常量
const (
	WidgetLabel    byte = 2
	WidgetPanel    byte = 4
	WidgetTextBox  byte = 7
	WidgetRichText byte = 11
	WidgetTable    byte = 12

	FlagVisible byte = 8
	FlagButton  byte = 12
	NoNeighbor  int8 = -1

	FormWidth  int16 = 240
	FormHeight int16 = 320
	ThemedCmd  int16 = -26858
	SoftKeyY   int16 = 300

	PlainTextFlag          int32 = 8
	CenterAlignFlag        int32 = 0x4000000
	TableSelectFlag        int32 = 256 | 1
	TableRowHighlightFlag  int32 = 256 | 4
	TableCompactSlotFlag   int32 = 256 | 2048
	TableNoGridFlag        int32 = 256
	TableCellHighlightMask int32 = 8 | 1
	ButtonTableFlag        int32 = 1
	TextModeFree           byte  = 4
	TextModeNumeric        byte  = 8
	TextModeMultilineFlag  int32 = 0x10

	BagGridCols       = 9
	DefaultBagRows    = 3
	MaxBagExpandCount = 3
)

// WidgetFlag 描述 OpCode 1608 SubCmd 2 的单条控件属性变更
type WidgetFlag struct {
	ID    int32
	Flag  int32
	Value int32
}

// RelID 计算控件相对所属窗体基址的单字节偏移
func RelID(base, id int32) int8 {
	if id <= 0 {
		return NoNeighbor
	}
	return int8(id - base)
}

// IconResource 根据 1103 风格图标编码拆解客户端贴图资源号与帧号
func IconResource(iconID int32) (int32, byte) {
	return iconID/100*10000 + 1616, byte(iconID % 100)
}

// ZipStoredBytes 将数据按 STORE（无压缩）方式打包为 ZIP
func ZipStoredBytes(name string, data []byte) []byte {
	nameBytes := []byte(name)
	buf := new(bytes.Buffer)
	buf.Write([]byte{0x50, 0x4b, 0x03, 0x04})
	writeU16LE(buf, 20)
	writeU16LE(buf, 0)
	writeU16LE(buf, 0)
	writeU16LE(buf, 0)
	writeU16LE(buf, 0)
	writeU32LE(buf, crc32.ChecksumIEEE(data))
	writeU32LE(buf, uint32(len(data)))
	writeU32LE(buf, uint32(len(data)))
	writeU16LE(buf, uint16(len(nameBytes)))
	writeU16LE(buf, 0)
	buf.Write(nameBytes)
	buf.Write(data)
	return buf.Bytes()
}

// UnzipStoredBytes 从 STORE 格式 ZIP 中解出原始数据
func UnzipStoredBytes(raw []byte) []byte {
	if len(raw) < 30 || raw[0] != 0x50 || raw[1] != 0x4b || raw[2] != 0x03 || raw[3] != 0x04 {
		return nil
	}
	method := uint16(raw[8]) | uint16(raw[9])<<8
	uncomp := int(uint32(raw[22]) | uint32(raw[23])<<8 | uint32(raw[24])<<16 | uint32(raw[25])<<24)
	nameLen := int(uint16(raw[26]) | uint16(raw[27])<<8)
	extraLen := int(uint16(raw[28]) | uint16(raw[29])<<8)
	start := 30 + nameLen + extraLen
	if method != 0 || start < 30 || start+uncomp > len(raw) {
		return nil
	}
	out := make([]byte, uncomp)
	copy(out, raw[start:start+uncomp])
	return out
}

// EstimateRichTextLines 按每行可容纳字数估算富文本渲染行数（忽略 *0~*9 色标）
func EstimateRichTextLines(text string, runesPerLine int) int {
	if runesPerLine <= 0 {
		runesPerLine = 12
	}
	total := 0
	for _, rawLine := range strings.Split(text, "_") {
		runes := []rune(rawLine)
		visible := 0
		for i := 0; i < len(runes); i++ {
			if runes[i] == '*' && i+1 < len(runes) && runes[i+1] >= '0' && runes[i+1] <= '9' {
				i++
				continue
			}
			visible++
		}
		if visible <= 1 {
			total++
			continue
		}
		total += (visible + runesPerLine - 1) / runesPerLine
	}
	return total
}

// PadRunes 将字符串按字符数用指定填充串补齐到目标长度
func PadRunes(s string, n int, pad string) string {
	r := []rune(s)
	if len(r) >= n {
		return s
	}
	return s + strings.Repeat(pad, n-len(r))
}

// ClampBagRows 将面板展示的背包行数限制在默认行数与最大扩展行数之间
func ClampBagRows(bagRows int) int {
	maxRows := DefaultBagRows + MaxBagExpandCount
	if bagRows < DefaultBagRows {
		return DefaultBagRows
	}
	if bagRows > maxRows {
		return maxRows
	}
	return bagRows
}

// CloseFormPacket 构造关闭动态窗体协议包（OpCode 1608 SubCmd 5）
func CloseFormPacket(formID int32) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(5)
	pkt.AddInt(formID)
	return pkt
}

// IsFormResource 判断资源编号是否属于指定动态窗体编号段
func IsFormResource(resourceID, formID, formBase int32) bool {
	return resourceID == formID || (resourceID >= formBase && resourceID < formBase+1000)
}

// FormBuilder 封装动态窗体二进制构建流程，自动维护控件计数与相对编号
type FormBuilder struct {
	base        int32
	body        *bytes.Buffer
	widgetCount byte
}

// NewFormBuilder 创建指定窗体基址的二进制布局构建器
func NewFormBuilder(formBase int32) *FormBuilder {
	return &FormBuilder{
		base: formBase,
		body: new(bytes.Buffer),
	}
}

// Rel 计算控件相对窗体基址的单字节偏移
func (b *FormBuilder) Rel(id int32) int8 {
	return RelID(b.base, id)
}

// AddLabel 写入文本标签或按钮控件
func (b *FormBuilder) AddLabel(id int32, n1, n2, n3, n4 int8, x, y, w, h int16, flags byte, text string) {
	WriteLabel(b.body, id, n1, n2, n3, n4, x, y, w, h, flags, text)
	b.widgetCount++
}

// AddRichText 写入多行富文本控件
func (b *FormBuilder) AddRichText(id int32, x, y, w, h int16, flags byte, text string) {
	WriteRichText(b.body, id, x, y, w, h, flags, text)
	b.widgetCount++
}

// AddTable 写入网格或列表表格控件
func (b *FormBuilder) AddTable(id int32, n1, n2, n3, n4 int8, x, y, w, h int16, cols []int16, rows []int8, flags byte) {
	WriteTable(b.body, id, n1, n2, n3, n4, x, y, w, h, cols, rows, flags)
	b.widgetCount++
}

// AddTextBox 写入文本输入框控件
func (b *FormBuilder) AddTextBox(id int32, n1, n2, n3, n4 int8, x, y, w, h int16, flags, maxLen, modeFlags byte) {
	WriteTextBox(b.body, id, n1, n2, n3, n4, x, y, w, h, flags, maxLen, modeFlags)
	b.widgetCount++
}

// AddSoftKeys 写入标准左右底部软键标签
func (b *FormBuilder) AddSoftKeys(leftID, rightID int32) {
	b.AddLabel(leftID, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	b.AddLabel(rightID, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
}

// Build 封装窗体头并返回完整 UI 二进制字节流
func (b *FormBuilder) Build(focusID, leftSoftID, rightSoftID int32) []byte {
	out := new(bytes.Buffer)
	WriteFormHeader(out, b.base, 1, FormWidth, FormHeight, b.Rel(focusID), b.Rel(leftSoftID), b.Rel(rightSoftID), ThemedCmd, b.widgetCount)
	_, _ = out.Write(b.body.Bytes())
	return out.Bytes()
}

// FormAssetPacket 构造下发打包 UI 布局资产包（OpCode 1407 类型 44）
func FormAssetPacket(fileName string, uiBytes []byte) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpMapAssets)
	pkt.AddByte(44)
	pkt.AddByte(0)
	pkt.AddBytes(ZipStoredBytes(fileName, uiBytes))
	return pkt
}

// OpenFormPacket 构造打开动态窗体及可选右键/弹窗菜单列表的协议包（OpCode 1608 SubCmd 1）
func OpenFormPacket(formID int32, popupMenus ...string) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(1)
	pkt.AddInt(formID)
	pkt.AddByte(int8(len(popupMenus)))
	for _, menu := range popupMenus {
		pkt.AddString(menu)
	}
	return pkt
}

// TextPacket 构造向指定控件注入文本的协议包（OpCode 2500）
func TextPacket(widgetID int32, text string) *protocol.Packet {
	return NewTextBatch().Add(widgetID, text).Packet()
}

// TextBatchBuilder 构建单包多控件 OpCode 2500 文本注入协议包
type TextBatchBuilder struct {
	pkt *protocol.Packet
}

// NewTextBatch 创建空的 OpCode 2500 批量文本注入构造器
func NewTextBatch() *TextBatchBuilder {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	return &TextBatchBuilder{pkt: pkt}
}

// Add 追加一个控件编号及其展示文本
func (b *TextBatchBuilder) Add(widgetID int32, text string) *TextBatchBuilder {
	if b == nil || b.pkt == nil {
		return b
	}
	b.pkt.AddInt(widgetID)
	b.pkt.AddShort(1)
	b.pkt.AddString(text)
	return b
}

// Packet 返回构建完成的 OpCode 2500 协议包
func (b *TextBatchBuilder) Packet() *protocol.Packet {
	if b == nil {
		return nil
	}
	return b.pkt
}

// StyleFlagsPacket 构造显隐控件与批量修改样式标志的协议包（OpCode 1608 SubCmd 2）
func StyleFlagsPacket(formID int32, showIDs, hideIDs []int32, flags ...WidgetFlag) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(formID)
	pkt.AddByte(int8(len(showIDs)))
	for _, id := range showIDs {
		pkt.AddInt(id)
	}
	pkt.AddByte(int8(len(hideIDs)))
	for _, id := range hideIDs {
		pkt.AddInt(id)
	}
	pkt.AddByte(0)
	pkt.AddByte(int8(len(flags)))
	for _, f := range flags {
		pkt.AddInt(f.ID)
		pkt.AddInt(f.Flag)
		pkt.AddInt(f.Value)
	}
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

// PlainFlagsPacket 构造将一组标签设为无边框纯文本的样式包（OpCode 1608 SubCmd 2）
func PlainFlagsPacket(formID int32, plainIDs ...int32) *protocol.Packet {
	flags := make([]WidgetFlag, 0, len(plainIDs))
	for _, id := range plainIDs {
		flags = append(flags, WidgetFlag{ID: id, Flag: PlainTextFlag, Value: 1})
	}
	return StyleFlagsPacket(formID, nil, nil, flags...)
}

// WriteFormHeader 写入动态窗体二进制头（默认左上角原点）
func WriteFormHeader(buf *bytes.Buffer, formID int32, formType byte, width, height int16, focus, leftSoft, rightSoft int8, cmd int16, widgetCount byte) {
	WriteFormHeaderAt(buf, formID, formType, 0, 0, width, height, focus, leftSoft, rightSoft, cmd, widgetCount)
}

// WriteFormHeaderAt 写入带自定义左上角坐标的动态窗体二进制头，供悬浮弹窗使用
func WriteFormHeaderAt(buf *bytes.Buffer, formID int32, formType byte, x, y, width, height int16, focus, leftSoft, rightSoft int8, cmd int16, widgetCount byte) {
	WriteI32(buf, formID)
	_ = buf.WriteByte(formType)
	WriteGeometry(buf, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, x, y, width, height, 0, -1, cmd, FlagVisible)
	_ = buf.WriteByte(byte(focus))
	_ = buf.WriteByte(byte(leftSoft))
	_ = buf.WriteByte(byte(rightSoft))
	_ = buf.WriteByte(widgetCount)
}

// WriteIcon 写入 16x16 技能或道具图标控件
func WriteIcon(buf *bytes.Buffer, id int32, x, y int16, iconID int32) {
	res, frame := IconResource(iconID)
	WriteI32(buf, id)
	_ = buf.WriteByte(WidgetLabel)
	WriteGeometry(buf, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, x, y, 16, 16, 0, -1, -1, FlagVisible)
	WriteJavaUTF(buf, "")
	WriteI32(buf, res)
	_ = buf.WriteByte(frame)
	_ = buf.WriteByte(0)
	_ = buf.WriteByte(0)
}

// WriteIconButton 写入带导航邻接关系和图集帧号的图标按钮控件
func WriteIconButton(buf *bytes.Buffer, id int32, left, right, up, down int8, x, y, w, h int16, flags byte, resID int32, frame byte) {
	WriteI32(buf, id)
	_ = buf.WriteByte(WidgetLabel)
	WriteGeometry(buf, left, right, up, down, x, y, w, h, 0, -1, -1, flags)
	WriteJavaUTF(buf, "")
	WriteI32(buf, resID)
	_ = buf.WriteByte(frame)
	_ = buf.WriteByte(0)
	_ = buf.WriteByte(0)
}

// WriteLabel 写入文本标签或按钮控件
func WriteLabel(buf *bytes.Buffer, id int32, up, down, left, right int8, x, y, w, h int16, flags byte, text string) {
	WriteI32(buf, id)
	_ = buf.WriteByte(WidgetLabel)
	WriteGeometry(buf, up, down, left, right, x, y, w, h, 0, -1, -1, flags)
	WriteJavaUTF(buf, text)
	WriteI32(buf, 0)
	_ = buf.WriteByte(0)
	_ = buf.WriteByte(0)
	_ = buf.WriteByte(0)
}

// WriteTextBox 写入文本输入框控件
func WriteTextBox(buf *bytes.Buffer, id int32, up, down, left, right int8, x, y, w, h int16, flags, maxLen, modeFlags byte) {
	WriteI32(buf, id)
	_ = buf.WriteByte(WidgetTextBox)
	WriteGeometry(buf, up, down, left, right, x, y, w, h, 0, -1, -1, flags)
	_ = buf.WriteByte(maxLen)
	WriteJavaUTF(buf, "")
	_ = buf.WriteByte(modeFlags)
}

// WriteRichText 写入多行富文本展示控件
func WriteRichText(buf *bytes.Buffer, id int32, x, y, w, h int16, flags byte, text string) {
	WriteI32(buf, id)
	_ = buf.WriteByte(WidgetRichText)
	WriteGeometry(buf, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, x, y, w, h, 0, -1, -1, flags)
	WriteJavaUTF(buf, text)
}

// WriteTable 写入网格或列表表格控件
func WriteTable(buf *bytes.Buffer, id int32, up, down, left, right int8, x, y, w, h int16, cols []int16, rows []int8, flags byte) {
	WriteI32(buf, id)
	_ = buf.WriteByte(WidgetTable)
	WriteGeometry(buf, up, down, left, right, x, y, w, h, 0, -1, -1, flags)
	_ = buf.WriteByte(byte(len(cols)))
	for _, col := range cols {
		WriteI16(buf, col)
	}
	_ = buf.WriteByte(byte(len(rows)))
	for _, row := range rows {
		_ = buf.WriteByte(byte(row))
	}
	_ = buf.WriteByte(1)
	_ = buf.WriteByte(0)
}

// WriteGeometry 写入控件导航邻接、坐标尺寸与事件标志
func WriteGeometry(buf *bytes.Buffer, up, down, left, right int8, x, y, w, h int16, color, extra int32, cmd int16, flags byte) {
	_ = buf.WriteByte(byte(up))
	_ = buf.WriteByte(byte(down))
	_ = buf.WriteByte(byte(left))
	_ = buf.WriteByte(byte(right))
	WriteI16(buf, x)
	WriteI16(buf, y)
	WriteI16(buf, w)
	WriteI16(buf, h)
	WriteI32(buf, color)
	WriteI32(buf, extra)
	WriteI16(buf, cmd)
	_ = buf.WriteByte(flags)
}

// WriteJavaUTF 写入大端两字节长度前缀的 UTF-8 字符串
func WriteJavaUTF(buf *bytes.Buffer, text string) {
	payload := []byte(text)
	WriteU16(buf, uint16(len(payload)))
	_, _ = buf.Write(payload)
}

// WriteI16 写入大端有符号 16 位整数
func WriteI16(buf *bytes.Buffer, value int16) {
	_ = binary.Write(buf, binary.BigEndian, value)
}

// WriteU16 写入大端无符号 16 位整数
func WriteU16(buf *bytes.Buffer, value uint16) {
	_ = binary.Write(buf, binary.BigEndian, value)
}

// WriteI32 写入大端有符号 32 位整数
func WriteI32(buf *bytes.Buffer, value int32) {
	_ = binary.Write(buf, binary.BigEndian, value)
}

func writeU16LE(buf *bytes.Buffer, value uint16) {
	_ = binary.Write(buf, binary.LittleEndian, value)
}

func writeU32LE(buf *bytes.Buffer, value uint32) {
	_ = binary.Write(buf, binary.LittleEndian, value)
}
