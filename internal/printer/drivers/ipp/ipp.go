// Package ipp 实现纯 Go 的 IPP/1.1 协议编解码（RFC 8010）与客户端。
// 用于网络打印机直连（IPP/IPPS）以及 CUPS 状态查询，无任何 cgo 依赖。
package ipp

import (
	"encoding/binary"
	"fmt"
	"io"
)

// 属性组标签（RFC 8010 §3.5.1）
const (
	TagOperationAttributes byte = 0x01
	TagJobAttributes       byte = 0x02
	TagEndOfAttributes     byte = 0x03
	TagPrinterAttributes   byte = 0x04
	TagUnsupportedAttrs    byte = 0x05
)

// 值标签（RFC 8010 §3.5.2）
const (
	TagInteger             byte = 0x21
	TagBoolean             byte = 0x22
	TagEnum                byte = 0x23
	TagOctetString         byte = 0x30
	TagDateTime            byte = 0x31
	TagResolution          byte = 0x32
	TagRangeOfInteger      byte = 0x33
	TagTextWithoutLanguage byte = 0x41
	TagNameWithoutLanguage byte = 0x42
	TagKeyword             byte = 0x44
	TagURI                 byte = 0x45
	TagCharset             byte = 0x47
	TagNaturalLanguage     byte = 0x48
	TagMimeMediaType       byte = 0x49
)

// 操作码（RFC 8011 / IANA 注册表）
const (
	OpPrintJob             uint16 = 0x0002
	OpValidateJob          uint16 = 0x0004
	OpCreateJob            uint16 = 0x0005
	OpSendDocument         uint16 = 0x0006
	OpCancelJob            uint16 = 0x0008
	OpGetJobAttributes     uint16 = 0x0009
	OpGetJobs              uint16 = 0x000A
	OpGetPrinterAttributes uint16 = 0x000B
	OpCUPSGetPrinters      uint16 = 0x4002 // CUPS 扩展：枚举全部打印队列
)

// 打印机状态（RFC 8011 §4.4.11）
const (
	PrinterIdle       int32 = 3
	PrinterProcessing int32 = 4
	PrinterStopped    int32 = 5
)

// 任务状态（RFC 8011 §4.3.7）
const (
	JobPending    int32 = 3
	JobHeld       int32 = 4
	JobProcessing int32 = 5
	JobStopped    int32 = 6
	JobCanceled   int32 = 7
	JobAborted    int32 = 8
	JobCompleted  int32 = 9
)

// Value 表示一个 IPP 属性值。
type Value struct {
	Tag  byte
	Data []byte // 原始字节（整数/枚举为大端 4 字节）
}

// String 返回值的字符串形式（文本类直接转换，整数类转十进制）。
func (v Value) String() string {
	switch v.Tag {
	case TagInteger, TagEnum:
		if len(v.Data) == 4 {
			return fmt.Sprintf("%d", int32(binary.BigEndian.Uint32(v.Data)))
		}
	case TagBoolean:
		if len(v.Data) == 1 && v.Data[0] != 0 {
			return "true"
		}
		return "false"
	}
	return string(v.Data)
}

// Int 返回整数值（非整数类型返回 0）。
func (v Value) Int() int32 {
	if len(v.Data) == 4 {
		return int32(binary.BigEndian.Uint32(v.Data))
	}
	return 0
}

// Text 构造 textWithoutLanguage 值。
func Text(s string) Value { return Value{Tag: TagTextWithoutLanguage, Data: []byte(s)} }

// Name 构造 nameWithoutLanguage 值。
func Name(s string) Value { return Value{Tag: TagNameWithoutLanguage, Data: []byte(s)} }

// Keyword 构造 keyword 值。
func Keyword(s string) Value { return Value{Tag: TagKeyword, Data: []byte(s)} }

// URI 构造 uri 值。
func URI(s string) Value { return Value{Tag: TagURI, Data: []byte(s)} }

// Charset 构造 charset 值。
func Charset(s string) Value { return Value{Tag: TagCharset, Data: []byte(s)} }

// NaturalLanguage 构造 naturalLanguage 值。
func NaturalLanguage(s string) Value { return Value{Tag: TagNaturalLanguage, Data: []byte(s)} }

// MIME 构造 mimeMediaType 值。
func MIME(s string) Value { return Value{Tag: TagMimeMediaType, Data: []byte(s)} }

// Int 构造 integer 值。
func IntVal(n int32) Value {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(n))
	return Value{Tag: TagInteger, Data: b}
}

// Enum 构造 enum 值。
func Enum(n int32) Value {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(n))
	return Value{Tag: TagEnum, Data: b}
}

// Bool 构造 boolean 值。
func Bool(b bool) Value {
	v := byte(0)
	if b {
		v = 1
	}
	return Value{Tag: TagBoolean, Data: []byte{v}}
}

// Resolution 构造 resolution 值（RFC 8010 §3.9：cross-feed/feed 各 4 字节 + 单位）。
// units: 3=dpi, 4=dpcm。
func Resolution(xfeed, yfeed int32, units byte) Value {
	b := make([]byte, 9)
	binary.BigEndian.PutUint32(b[0:4], uint32(xfeed))
	binary.BigEndian.PutUint32(b[4:8], uint32(yfeed))
	b[8] = units
	return Value{Tag: TagResolution, Data: b}
}

// Attribute 是一个具名属性（可含多个值，1setOf）。
type Attribute struct {
	Name   string
	Values []Value
}

// Group 是一个属性组。
type Group struct {
	Tag        byte
	Attributes []Attribute
}

// Message 是完整的 IPP 请求/响应消息。
type Message struct {
	VersionMajor byte
	VersionMinor byte
	OperationID  uint16 // 请求：操作码；响应：状态码
	RequestID    uint32
	Groups       []Group
	Data         []byte // 文档数据（Print-Job 等）
}

// NewRequest 构造 IPP/1.1 请求，自动附带 charset/natural-language 操作属性。
func NewRequest(op uint16, requestID uint32, printerURI, user string) *Message {
	m := &Message{
		VersionMajor: 1, VersionMinor: 1,
		OperationID: op, RequestID: requestID,
	}
	ops := Group{Tag: TagOperationAttributes}
	ops.Attributes = append(ops.Attributes,
		Attribute{Name: "attributes-charset", Values: []Value{Charset("utf-8")}},
		Attribute{Name: "attributes-natural-language", Values: []Value{NaturalLanguage("en")}},
	)
	if printerURI != "" {
		ops.Attributes = append(ops.Attributes, Attribute{Name: "printer-uri", Values: []Value{URI(printerURI)}})
	}
	if user != "" {
		ops.Attributes = append(ops.Attributes, Attribute{Name: "requesting-user-name", Values: []Value{Name(user)}})
	}
	m.Groups = append(m.Groups, ops)
	return m
}

// AddOperationAttr 向操作属性组追加属性。
func (m *Message) AddOperationAttr(name string, values ...Value) {
	m.addAttr(TagOperationAttributes, name, values)
}

// AddJobAttr 向任务属性组追加属性（不存在则创建）。
func (m *Message) AddJobAttr(name string, values ...Value) {
	m.addAttr(TagJobAttributes, name, values)
}

func (m *Message) addAttr(groupTag byte, name string, values []Value) {
	for i := range m.Groups {
		if m.Groups[i].Tag == groupTag {
			m.Groups[i].Attributes = append(m.Groups[i].Attributes, Attribute{Name: name, Values: values})
			return
		}
	}
	m.Groups = append(m.Groups, Group{Tag: groupTag, Attributes: []Attribute{{Name: name, Values: values}}})
}

// FindGroup 返回指定标签的第一个属性组。
func (m *Message) FindGroup(tag byte) *Group {
	for i := range m.Groups {
		if m.Groups[i].Tag == tag {
			return &m.Groups[i]
		}
	}
	return nil
}

// Find 在全部属性组中查找属性。
func (m *Message) Find(name string) *Attribute {
	for i := range m.Groups {
		for j := range m.Groups[i].Attributes {
			if m.Groups[i].Attributes[j].Name == name {
				return &m.Groups[i].Attributes[j]
			}
		}
	}
	return nil
}

// FirstString 返回属性第一个值的字符串形式（不存在返回空串）。
func (m *Message) FirstString(name string) string {
	a := m.Find(name)
	if a == nil || len(a.Values) == 0 {
		return ""
	}
	return a.Values[0].String()
}

// FirstInt 返回属性第一个整数值（不存在返回 0）。
func (m *Message) FirstInt(name string) int32 {
	a := m.Find(name)
	if a == nil || len(a.Values) == 0 {
		return 0
	}
	return a.Values[0].Int()
}

// Strings 返回属性全部值的字符串形式。
func (m *Message) Strings(name string) []string {
	a := m.Find(name)
	if a == nil {
		return nil
	}
	out := make([]string, 0, len(a.Values))
	for _, v := range a.Values {
		out = append(out, v.String())
	}
	return out
}

// Encode 将消息序列化为 IPP 字节流（RFC 8010 §3.1.1）。
func (m *Message) Encode() []byte {
	buf := make([]byte, 0, 512+len(m.Data))
	buf = append(buf, m.VersionMajor, m.VersionMinor)
	buf = binary.BigEndian.AppendUint16(buf, m.OperationID)
	buf = binary.BigEndian.AppendUint32(buf, m.RequestID)
	for _, g := range m.Groups {
		buf = append(buf, g.Tag)
		for _, a := range g.Attributes {
			for k, v := range a.Values {
				buf = append(buf, v.Tag)
				if k == 0 {
					buf = binary.BigEndian.AppendUint16(buf, uint16(len(a.Name)))
					buf = append(buf, a.Name...)
				} else {
					// 附加值：name-length = 0（1setOf 语法）
					buf = binary.BigEndian.AppendUint16(buf, 0)
				}
				buf = binary.BigEndian.AppendUint16(buf, uint16(len(v.Data)))
				buf = append(buf, v.Data...)
			}
		}
	}
	buf = append(buf, TagEndOfAttributes)
	buf = append(buf, m.Data...)
	return buf
}

// Decode 从字节流解析 IPP 消息。maxSize 限制消息大小防止恶意输入耗尽内存。
func Decode(data []byte, maxSize int) (*Message, error) {
	if maxSize <= 0 {
		maxSize = 64 << 20
	}
	if len(data) > maxSize {
		return nil, fmt.Errorf("ipp: 消息超过大小限制 %d", maxSize)
	}
	if len(data) < 8 {
		return nil, fmt.Errorf("ipp: 消息头不完整")
	}
	m := &Message{
		VersionMajor: data[0], VersionMinor: data[1],
		OperationID: binary.BigEndian.Uint16(data[2:4]),
		RequestID:   binary.BigEndian.Uint32(data[4:8]),
	}
	p := 8
	var cur *Group
	for p < len(data) {
		tag := data[p]
		p++
		if tag == TagEndOfAttributes {
			break
		}
		if tag < 0x10 {
			// 分隔标签：开启新属性组
			m.Groups = append(m.Groups, Group{Tag: tag})
			cur = &m.Groups[len(m.Groups)-1]
			continue
		}
		// 值标签：读取属性
		if cur == nil {
			return nil, fmt.Errorf("ipp: 属性出现在属性组之前")
		}
		if p+2 > len(data) {
			return nil, fmt.Errorf("ipp: name-length 截断")
		}
		nameLen := int(binary.BigEndian.Uint16(data[p : p+2]))
		p += 2
		if p+nameLen > len(data) {
			return nil, fmt.Errorf("ipp: name 截断")
		}
		name := string(data[p : p+nameLen])
		p += nameLen
		if p+2 > len(data) {
			return nil, fmt.Errorf("ipp: value-length 截断")
		}
		valLen := int(binary.BigEndian.Uint16(data[p : p+2]))
		p += 2
		if p+valLen > len(data) {
			return nil, fmt.Errorf("ipp: value 截断")
		}
		val := Value{Tag: tag, Data: append([]byte(nil), data[p:p+valLen]...)}
		p += valLen
		if nameLen == 0 && len(cur.Attributes) > 0 {
			// 附加到上一个属性（1setOf）
			last := &cur.Attributes[len(cur.Attributes)-1]
			last.Values = append(last.Values, val)
		} else {
			cur.Attributes = append(cur.Attributes, Attribute{Name: name, Values: []Value{val}})
		}
	}
	if p < len(data) {
		m.Data = data[p:]
	}
	return m, nil
}

// DecodeReader 从流中读取并解析（用于测试与 mock 服务端）。
func DecodeReader(r io.Reader, maxSize int) (*Message, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(maxSize)+1))
	if err != nil {
		return nil, err
	}
	return Decode(data, maxSize)
}
