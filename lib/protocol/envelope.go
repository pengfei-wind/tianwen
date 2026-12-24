package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net/http"
)

// HTTPEnvelope HTTP 信道传输的数据信封
type HTTPEnvelope struct {
	Session uint32 // 会话 ID
	Counter uint32 // 包序号
	Packets []*Packet
}

// ParseHTTPEnvelope 解析 HTTP 二进制信封及携带的子包
func ParseHTTPEnvelope(body []byte) (HTTPEnvelope, error) {
	var env HTTPEnvelope
	if len(body) < 11 {
		return env, errors.New("信封长度小于协议头部最小长度")
	}

	declared := int(binary.BigEndian.Uint16(body[:2]))
	if declared+2 > len(body) {
		return env, errors.New("声明的数据负载长度超过实际接收字节数")
	}

	env.Session = binary.BigEndian.Uint32(body[2:6])
	env.Counter = binary.BigEndian.Uint32(body[6:10])
	count := int(body[10])
	pos := 11

	for i := 0; i < count; i++ {
		if pos+2 > len(body) {
			break
		}
		frameLen := int(binary.BigEndian.Uint16(body[pos : pos+2]))
		pos += 2
		packetLen := frameLen - 2
		if packetLen < 2 || pos+packetLen > len(body) {
			break
		}

		pkt, err := ReadPacket(bytes.NewReader(body[pos : pos+packetLen]))
		if err == nil {
			env.Packets = append(env.Packets, pkt)
		}
		pos += packetLen
	}

	return env, nil
}

// PackHTTPEnvelope 将一个或多个封包打包为 HTTP 二进制信封
func PackHTTPEnvelope(session, counter uint32, packets ...*Packet) ([]byte, error) {
	payloadBuf := new(bytes.Buffer)
	pktCount := 0
	for _, pkt := range packets {
		if pkt == nil {
			continue
		}
		frame, err := EncodeFrame(pkt)
		if err != nil {
			return nil, fmt.Errorf("envelope sub-packet encode failed: %w", err)
		}
		if _, err := payloadBuf.Write(frame); err != nil {
			return nil, err
		}
		pktCount++
	}

	if pktCount > 255 {
		return nil, fmt.Errorf("envelope packet count exceeds byte limit: %d", pktCount)
	}
	payloadBytes := payloadBuf.Bytes()
	if 9+len(payloadBytes) > math.MaxUint16 {
		return nil, fmt.Errorf("envelope payload exceeds uint16 limit: %d", 9+len(payloadBytes))
	}
	declared := uint16(9 + len(payloadBytes))

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.BigEndian, declared); err != nil {
		return nil, err
	}
	if err := binary.Write(buf, binary.BigEndian, session); err != nil {
		return nil, err
	}
	if err := binary.Write(buf, binary.BigEndian, counter); err != nil {
		return nil, err
	}
	if err := buf.WriteByte(byte(pktCount)); err != nil {
		return nil, err
	}
	if _, err := buf.Write(payloadBytes); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// WriteHTTPResponse 将封包打包为 HTTP 信封并写入响应
func WriteHTTPResponse(w http.ResponseWriter, session, counter uint32, packets ...*Packet) error {
	respBytes, err := PackHTTPEnvelope(session, counter, packets...)
	if err != nil {
		http.Error(w, "packet encode failed", http.StatusInternalServerError)
		return err
	}

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(respBytes)))
	w.WriteHeader(http.StatusOK)
	_, err = w.Write(respBytes)
	return err
}

// NewLoginSuccessPacket 构造登录成功回包，下发账号 ID、一次性票据与 TCP 网关地址
func NewLoginSuccessPacket(accountID int64, ticket int32, host string, port int32) *Packet {
	p := NewPacket(OpLoginGateway)
	p.AddInt(int32(accountID))
	p.AddInt(ticket)
	p.AddInt(port)
	p.AddString(host)
	p.AddByte(1)
	p.AddByte(0)
	return p
}

// NewLoginFailurePacket 构造登录失败回包（IDFAIL）
func NewLoginFailurePacket() *Packet {
	p := NewPacket(OpLoginGateway)
	p.AddInt(1)
	p.AddInt(0)
	p.AddInt(0)
	p.AddString("IDFAIL")
	p.AddByte(0)
	p.AddByte(0)
	return p
}

// NewFloatingNoticePacket 构造屏幕飘字提示封包（OpChat 频道 2023），在登录界面与游戏内均可弹出提示
func NewFloatingNoticePacket(message string) *Packet {
	return NewPacket(OpChat).
		AddInt(0).
		AddShort(2023).
		AddShort(0).
		AddInt(0).
		AddString("").
		AddString("").
		AddString(message).
		AddByte(0)
}

// NewServerListPacket 构造服务器列表封包
func NewServerListPacket() *Packet {
	p := NewPacket(OpServerList)
	p.AddByte(1) // 服务器数量
	p.AddString("1区 梦回大唐")
	p.AddString("tw_server_1") // 服务器标识
	p.AddByte(1)               // 推荐标记
	p.AddByte(0)
	return p
}
