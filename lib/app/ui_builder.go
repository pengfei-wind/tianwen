package app

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"strings"
)

// 动态窗体控件类型、可见性标志与方向邻接常量
const (
	uiWidgetLabel    byte = 2
	uiWidgetPanel    byte = 4
	uiWidgetTextBox  byte = 7
	uiWidgetRichText byte = 11
	uiWidgetTable    byte = 12
	uiFlagVisible    byte = 8
	uiFlagButton     byte = 12
	uiNoNeighbor     int8 = -1
)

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

func estimateRichTextLines(text string, runesPerLine int) int {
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

func padRunes(s string, n int, pad string) string {
	r := []rune(s)
	if len(r) >= n {
		return s
	}
	return s + strings.Repeat(pad, n-len(r))
}

func writeUIFormHeader(buf *bytes.Buffer, formID int32, formType byte, width, height int16, focus, leftSoft, rightSoft int8, cmd int16, widgetCount byte) {
	writeI32(buf, formID)
	_ = buf.WriteByte(formType)
	writeUIGeometry(buf, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, 0, width, height, 0, -1, cmd, uiFlagVisible)
	_ = buf.WriteByte(byte(focus))
	_ = buf.WriteByte(byte(leftSoft))
	_ = buf.WriteByte(byte(rightSoft))
	_ = buf.WriteByte(widgetCount)
}

func writeUIIcon(buf *bytes.Buffer, id int32, x, y int16, iconID int32) {
	res, frame := SkillIconResource(iconID)
	writeI32(buf, id)
	_ = buf.WriteByte(uiWidgetLabel)
	writeUIGeometry(buf, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, x, y, 16, 16, 0, -1, -1, uiFlagVisible)
	writeJavaUTF(buf, "")
	writeI32(buf, res)
	_ = buf.WriteByte(frame)
	_ = buf.WriteByte(0)
	_ = buf.WriteByte(0)
}

func writeUILabel(buf *bytes.Buffer, id int32, up, down, left, right int8, x, y, w, h int16, flags byte, text string) {
	writeI32(buf, id)
	_ = buf.WriteByte(uiWidgetLabel)
	writeUIGeometry(buf, up, down, left, right, x, y, w, h, 0, -1, -1, flags)
	writeJavaUTF(buf, text)
	writeI32(buf, 0)
	_ = buf.WriteByte(0)
	_ = buf.WriteByte(0)
	_ = buf.WriteByte(0)
}

func writeUITextBox(buf *bytes.Buffer, id int32, up, down, left, right int8, x, y, w, h int16, flags, maxLen, modeFlags byte) {
	writeI32(buf, id)
	_ = buf.WriteByte(uiWidgetTextBox)
	writeUIGeometry(buf, up, down, left, right, x, y, w, h, 0, -1, -1, flags)
	_ = buf.WriteByte(maxLen)
	writeJavaUTF(buf, "")
	_ = buf.WriteByte(modeFlags)
}

func writeUIRichText(buf *bytes.Buffer, id int32, x, y, w, h int16, flags byte, text string) {
	writeI32(buf, id)
	_ = buf.WriteByte(uiWidgetRichText)
	writeUIGeometry(buf, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, x, y, w, h, 0, -1, -1, flags)
	writeJavaUTF(buf, text)
}

func writeUITable(buf *bytes.Buffer, id int32, up, down, left, right int8, x, y, w, h int16, cols []int16, rows []int8, flags byte) {
	writeI32(buf, id)
	_ = buf.WriteByte(uiWidgetTable)
	writeUIGeometry(buf, up, down, left, right, x, y, w, h, 0, -1, -1, flags)
	_ = buf.WriteByte(byte(len(cols)))
	for _, col := range cols {
		writeI16(buf, col)
	}
	_ = buf.WriteByte(byte(len(rows)))
	for _, row := range rows {
		_ = buf.WriteByte(byte(row))
	}
	_ = buf.WriteByte(1)
	_ = buf.WriteByte(0)
}

func writeUIGeometry(buf *bytes.Buffer, up, down, left, right int8, x, y, w, h int16, color, extra int32, cmd int16, flags byte) {
	_ = buf.WriteByte(byte(up))
	_ = buf.WriteByte(byte(down))
	_ = buf.WriteByte(byte(left))
	_ = buf.WriteByte(byte(right))
	writeI16(buf, x)
	writeI16(buf, y)
	writeI16(buf, w)
	writeI16(buf, h)
	writeI32(buf, color)
	writeI32(buf, extra)
	writeI16(buf, cmd)
	_ = buf.WriteByte(flags)
}

func writeJavaUTF(buf *bytes.Buffer, text string) {
	payload := []byte(text)
	writeU16(buf, uint16(len(payload)))
	_, _ = buf.Write(payload)
}

func writeI16(buf *bytes.Buffer, value int16) {
	_ = binary.Write(buf, binary.BigEndian, value)
}

func writeU16(buf *bytes.Buffer, value uint16) {
	_ = binary.Write(buf, binary.BigEndian, value)
}

func writeI32(buf *bytes.Buffer, value int32) {
	_ = binary.Write(buf, binary.BigEndian, value)
}

func writeU16LE(buf *bytes.Buffer, value uint16) {
	_ = binary.Write(buf, binary.LittleEndian, value)
}

func writeU32LE(buf *bytes.Buffer, value uint32) {
	_ = binary.Write(buf, binary.LittleEndian, value)
}
