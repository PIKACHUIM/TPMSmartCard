package backend

import (
	"encoding/json"
	"math"
	"reflect"
	"strconv"
)

// fidoAsInt 把 CBOR/JSON 解码得到的数值安全转换为 int。
func fidoAsInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int8:
		return int(v), true
	case int16:
		return int(v), true
	case int32:
		return int(v), true
	case int64:
		if v < math.MinInt || v > math.MaxInt {
			return 0, false
		}
		return int(v), true
	case uint:
		if uint64(v) > uint64(math.MaxInt) {
			return 0, false
		}
		return int(v), true
	case uint8:
		return int(v), true
	case uint16:
		return int(v), true
	case uint32:
		return int(v), true
	case uint64:
		if v > uint64(math.MaxInt) {
			return 0, false
		}
		return int(v), true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || v != math.Trunc(v) {
			return 0, false
		}
		if v < float64(math.MinInt) || v > float64(math.MaxInt) {
			return 0, false
		}
		return int(v), true
	case float32:
		return fidoAsInt(float64(v))
	case json.Number:
		if n, err := strconv.ParseInt(string(v), 10, 64); err == nil {
			return fidoAsInt(n)
		}
		if f, err := strconv.ParseFloat(string(v), 64); err == nil {
			return fidoAsInt(f)
		}
		return 0, false
	}
	return 0, false
}

// fidoMapAny 把 CBOR map 或其他常见的 Go map 安全转换为 map[any]any。
func fidoMapAny(value any) (map[any]any, bool) {
	if value == nil {
		return nil, false
	}
	if m, ok := value.(map[any]any); ok {
		return m, true
	}
	rv := reflect.ValueOf(value)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, false
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Map {
		return nil, false
	}
	out := make(map[any]any, rv.Len())
	iter := rv.MapRange()
	for iter.Next() {
		out[iter.Key().Interface()] = iter.Value().Interface()
	}
	return out, true
}

// fidoMapGet 按 CBOR 键查找 map 值，兼容 int/uint/int64/float64 等数值键的差异。
func fidoMapGet(m map[any]any, key any) (any, bool) {
	if m == nil {
		return nil, false
	}
	if value, ok := m[key]; ok {
		return value, true
	}
	want, ok := fidoMapKeyNumber(key)
	if !ok {
		return nil, false
	}
	for k, value := range m {
		got, ok := fidoMapKeyNumber(k)
		if ok && got == want {
			return value, true
		}
	}
	return nil, false
}

// fidoMapKeyNumber 把整数/浮点键统一为 int64，非数值键返回 false。
func fidoMapKeyNumber(key any) (int64, bool) {
	switch k := key.(type) {
	case int:
		return int64(k), true
	case int8:
		return int64(k), true
	case int16:
		return int64(k), true
	case int32:
		return int64(k), true
	case int64:
		return k, true
	case uint:
		if uint64(k) > math.MaxInt64 {
			return 0, false
		}
		return int64(k), true
	case uint8:
		return int64(k), true
	case uint16:
		return int64(k), true
	case uint32:
		return int64(k), true
	case uint64:
		if k > math.MaxInt64 {
			return 0, false
		}
		return int64(k), true
	case float64:
		if math.IsNaN(k) || math.IsInf(k, 0) || k != math.Trunc(k) || k < math.MinInt64 || k >= math.MaxInt64 {
			return 0, false
		}
		return int64(k), true
	}
	return 0, false
}
