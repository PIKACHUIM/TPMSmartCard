package backend

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"unicode/utf8"
)

// fidoCBORError 对应 Python FidoCbor.CborError。
type fidoCBORError struct{ Message string }

func (e *fidoCBORError) Error() string { return e.Message }

func fidoCBORErrorf(format string, args ...any) error {
	return &fidoCBORError{Message: fmt.Sprintf(format, args...)}
}

func fidoCBORHead(major byte, value uint64, out *bytes.Buffer) {
	switch {
	case value < 24:
		out.WriteByte(major<<5 | byte(value))
	case value < 0x100:
		out.WriteByte(major<<5 | 24)
		out.WriteByte(byte(value))
	case value < 0x10000:
		out.WriteByte(major<<5 | 25)
		var raw [2]byte
		binary.BigEndian.PutUint16(raw[:], uint16(value))
		out.Write(raw[:])
	case value < 0x100000000:
		out.WriteByte(major<<5 | 26)
		var raw [4]byte
		binary.BigEndian.PutUint32(raw[:], uint32(value))
		out.Write(raw[:])
	default:
		out.WriteByte(major<<5 | 27)
		var raw [8]byte
		binary.BigEndian.PutUint64(raw[:], value)
		out.Write(raw[:])
	}
}

// fidoCBOREncode 把 Go 值编码成 CBOR，支持 CTAP2 需要的类型集合。
func fidoCBOREncode(obj any) ([]byte, error) {
	var out bytes.Buffer
	if err := fidoCBOREncodeInto(&out, obj); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func fidoCBOREncodeInto(out *bytes.Buffer, obj any) error {
	if obj == nil {
		out.WriteByte(0xF6)
		return nil
	}
	switch value := obj.(type) {
	case bool:
		if value {
			out.WriteByte(0xF5)
		} else {
			out.WriteByte(0xF4)
		}
		return nil
	case int:
		return fidoCBOREncodeSigned(out, int64(value))
	case int8:
		return fidoCBOREncodeSigned(out, int64(value))
	case int16:
		return fidoCBOREncodeSigned(out, int64(value))
	case int32:
		return fidoCBOREncodeSigned(out, int64(value))
	case int64:
		return fidoCBOREncodeSigned(out, value)
	case uint:
		return fidoCBOREncodeUnsigned(out, uint64(value))
	case uint8:
		return fidoCBOREncodeUnsigned(out, uint64(value))
	case uint16:
		return fidoCBOREncodeUnsigned(out, uint64(value))
	case uint32:
		return fidoCBOREncodeUnsigned(out, uint64(value))
	case uint64:
		return fidoCBOREncodeUnsigned(out, value)
	case []byte:
		fidoCBORHead(2, uint64(len(value)), out)
		out.Write(value)
		return nil
	case string:
		fidoCBORHead(3, uint64(len(value)), out)
		out.WriteString(value)
		return nil
	}

	rv := reflect.ValueOf(obj)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			out.WriteByte(0xF6)
			return nil
		}
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.Bool:
		if rv.Bool() {
			out.WriteByte(0xF5)
		} else {
			out.WriteByte(0xF4)
		}
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return fidoCBOREncodeSigned(out, rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return fidoCBOREncodeUnsigned(out, rv.Uint())
	case reflect.String:
		text := rv.String()
		fidoCBORHead(3, uint64(len(text)), out)
		out.WriteString(text)
		return nil
	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.Type().Elem().Kind() == reflect.Uint8 {
			fidoCBORHead(2, uint64(rv.Len()), out)
			out.Write(rv.Bytes())
			return nil
		}
		fidoCBORHead(4, uint64(rv.Len()), out)
		for i := 0; i < rv.Len(); i++ {
			if err := fidoCBOREncodeInto(out, rv.Index(i).Interface()); err != nil {
				return err
			}
		}
		return nil
	case reflect.Map:
		type pair struct {
			raw []byte
			val reflect.Value
		}
		pairs := make([]pair, 0, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			var key bytes.Buffer
			if err := fidoCBOREncodeInto(&key, iter.Key().Interface()); err != nil {
				return err
			}
			pairs = append(pairs, pair{raw: key.Bytes(), val: iter.Value()})
		}
		sort.SliceStable(pairs, func(i, j int) bool {
			if len(pairs[i].raw) != len(pairs[j].raw) {
				return len(pairs[i].raw) < len(pairs[j].raw)
			}
			return bytes.Compare(pairs[i].raw, pairs[j].raw) < 0
		})
		fidoCBORHead(5, uint64(len(pairs)), out)
		for _, item := range pairs {
			out.Write(item.raw)
			if err := fidoCBOREncodeInto(out, item.val.Interface()); err != nil {
				return err
			}
		}
		return nil
	}
	return fidoCBORErrorf("不支持的类型: %T", obj)
}

func fidoCBOREncodeSigned(out *bytes.Buffer, value int64) error {
	if value >= 0 {
		fidoCBORHead(0, uint64(value), out)
		return nil
	}
	// -obj-1 对 MinInt64 也不会溢出：先 +1 取负再转无符号。
	fidoCBORHead(1, uint64(-(value + 1)), out)
	return nil
}

func fidoCBOREncodeUnsigned(out *bytes.Buffer, value uint64) error {
	fidoCBORHead(0, value, out)
	return nil
}

// fidoCBORDecode 解码 CRT 风格的单条 CBOR 数据，必须恰好消费完。
func fidoCBORDecode(data []byte) (any, error) {
	value, offset, err := fidoCBORDecodeFrom(data, 0)
	if err != nil {
		return nil, err
	}
	if offset != len(data) {
		return nil, fidoCBORErrorf("CBOR 数据有多余字节（%d/%d）", offset, len(data))
	}
	return value, nil
}

func fidoCBORReadHead(data []byte, offset int, info byte) (uint64, int, error) {
	switch {
	case info < 24:
		return uint64(info), offset, nil
	case info == 24:
		if offset+1 > len(data) {
			return 0, offset, fidoCBORErrorf("CBOR 数据不完整")
		}
		return uint64(data[offset]), offset + 1, nil
	case info == 25:
		if offset+2 > len(data) {
			return 0, offset, fidoCBORErrorf("CBOR 数据不完整")
		}
		return uint64(binary.BigEndian.Uint16(data[offset : offset+2])), offset + 2, nil
	case info == 26:
		if offset+4 > len(data) {
			return 0, offset, fidoCBORErrorf("CBOR 数据不完整")
		}
		return uint64(binary.BigEndian.Uint32(data[offset : offset+4])), offset + 4, nil
	case info == 27:
		if offset+8 > len(data) {
			return 0, offset, fidoCBORErrorf("CBOR 数据不完整")
		}
		return binary.BigEndian.Uint64(data[offset : offset+8]), offset + 8, nil
	}
	return 0, offset, fidoCBORErrorf("非法的长度字段: %d", info)
}

// fidoCBORDecodeFrom 从 offset 开始解码一个对象，返回对象与新偏移。
func fidoCBORDecodeFrom(data []byte, offset int) (any, int, error) {
	if offset >= len(data) {
		return nil, offset, fidoCBORErrorf("CBOR 数据不完整")
	}
	initial := data[offset]
	offset++
	major := initial >> 5
	info := initial & 0x1F

	if major == 7 {
		switch info {
		case 20:
			return false, offset, nil
		case 21:
			return true, offset, nil
		case 22, 23:
			return nil, offset, nil
		case 25:
			if offset+2 > len(data) {
				return nil, offset, fidoCBORErrorf("CBOR 数据不完整")
			}
			raw := binary.BigEndian.Uint16(data[offset : offset+2])
			return fidoCBORHalfToFloat(raw), offset + 2, nil
		case 26:
			if offset+4 > len(data) {
				return nil, offset, fidoCBORErrorf("CBOR 数据不完整")
			}
			return float64(math.Float32frombits(binary.BigEndian.Uint32(data[offset : offset+4]))), offset + 4, nil
		case 27:
			if offset+8 > len(data) {
				return nil, offset, fidoCBORErrorf("CBOR 数据不完整")
			}
			return math.Float64frombits(binary.BigEndian.Uint64(data[offset : offset+8])), offset + 8, nil
		}
		return nil, offset, fidoCBORErrorf("不支持的简单值: %d", info)
	}

	value, offset, err := fidoCBORReadHead(data, offset, info)
	if err != nil {
		return nil, offset, err
	}
	switch major {
	case 0:
		if value > uint64(math.MaxInt) {
			return value, offset, nil
		}
		return int(value), offset, nil
	case 1:
		if value > uint64(math.MaxInt) {
			return nil, offset, fidoCBORErrorf("负数超出范围")
		}
		return -int(value) - 1, offset, nil
	case 2:
		if value > uint64(len(data)-offset) {
			return nil, offset, fidoCBORErrorf("CBOR 数据不完整")
		}
		end := offset + int(value)
		result := append([]byte(nil), data[offset:end]...)
		return result, end, nil
	case 3:
		if value > uint64(len(data)-offset) {
			return nil, offset, fidoCBORErrorf("CBOR 数据不完整")
		}
		end := offset + int(value)
		raw := data[offset:end]
		text := string(raw)
		if !utf8.Valid(raw) {
			text = strings.ToValidUTF8(text, "\uFFFD")
		}
		return text, end, nil
	case 4:
		if value > uint64(len(data)-offset) {
			return nil, offset, fidoCBORErrorf("CBOR 数据不完整")
		}
		items := make([]any, 0, int(value))
		for i := uint64(0); i < value; i++ {
			item, next, err := fidoCBORDecodeFrom(data, offset)
			if err != nil {
				return nil, offset, err
			}
			items = append(items, item)
			offset = next
		}
		return items, offset, nil
	case 5:
		if value > uint64(len(data)-offset)/2 {
			return nil, offset, fidoCBORErrorf("CBOR 数据不完整")
		}
		result := make(map[any]any, int(value))
		for i := uint64(0); i < value; i++ {
			key, next, err := fidoCBORDecodeFrom(data, offset)
			if err != nil {
				return nil, offset, err
			}
			if !fidoCBORKeyValid(key) {
				return nil, offset, fidoCBORErrorf("不支持的 map 键类型: %T", key)
			}
			item, end, err := fidoCBORDecodeFrom(data, next)
			if err != nil {
				return nil, next, err
			}
			result[key] = item
			offset = end
		}
		return result, offset, nil
	case 6:
		item, next, err := fidoCBORDecodeFrom(data, offset)
		if err != nil {
			return nil, offset, err
		}
		return item, next, nil
	}
	return nil, offset, fidoCBORErrorf("不支持的 CBOR 主类型: %d", major)
}

func fidoCBORKeyValid(key any) bool {
	if key == nil {
		return true
	}
	switch key.(type) {
	case bool, int, uint64, string, float64:
		return true
	}
	return false
}

func fidoCBORHalfToFloat(raw uint16) float64 {
	sign := (raw >> 15) & 1
	exponent := (raw >> 10) & 0x1F
	fraction := raw & 0x3FF
	var value float64
	switch exponent {
	case 0:
		value = float64(fraction) / 1024.0 * math.Pow(2.0, -14)
	case 31:
		if fraction == 0 {
			value = math.Inf(1)
		} else {
			value = math.NaN()
		}
	default:
		value = (1 + float64(fraction)/1024.0) * math.Pow(2.0, float64(int(exponent)-15))
	}
	if sign != 0 {
		value = -value
	}
	return value
}
