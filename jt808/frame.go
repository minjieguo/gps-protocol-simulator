package jt808

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
	"protocol-simulator/config"
)

func bcd(s string) []byte {
	out := make([]byte, len(s)/2)
	for i := range out {
		out[i] = (s[2*i]-'0')<<4 | (s[2*i+1] - '0')
	}
	return out
}

func encode(id, seq uint16, device []byte, body []byte) ([]byte, error) {
	if len(body) > 1023 {
		return nil, fmt.Errorf("报文体超过 1023 字节")
	}
	data := binary.BigEndian.AppendUint16(nil, id)
	data = binary.BigEndian.AppendUint16(data, uint16(len(body)))
	data = append(data, device...)
	data = binary.BigEndian.AppendUint16(data, seq)
	data = append(data, body...)
	var sum byte
	for _, v := range data {
		sum ^= v
	}
	out := []byte{0x7e}
	for _, v := range append(data, sum) {
		switch v {
		case 0x7d:
			out = append(out, 0x7d, 1)
		case 0x7e:
			out = append(out, 0x7d, 2)
		default:
			out = append(out, v)
		}
	}
	return append(out, 0x7e), nil
}

func decode(raw, device []byte) (uint16, []byte, error) {
	data := make([]byte, 0, len(raw))
	var sum byte
	for i := 0; i < len(raw); i++ {
		v := raw[i]
		if v == 0x7d {
			i++
			if i >= len(raw) || (raw[i] != 1 && raw[i] != 2) {
				return 0, nil, fmt.Errorf("转义无效")
			}
			v = 0x7c + raw[i]
		}
		data = append(data, v)
		sum ^= v
	}
	if len(data) < 13 || sum != 0 {
		return 0, nil, fmt.Errorf("长度或校验码无效")
	}
	attrs := binary.BigEndian.Uint16(data[2:4])
	if attrs&0xfc00 != 0 || int(attrs&1023) != len(data)-13 || string(data[4:10]) != string(device) {
		return 0, nil, fmt.Errorf("报文属性或终端号码不匹配")
	}
	return binary.BigEndian.Uint16(data), data[12 : len(data)-1], nil
}

func registration(r config.Registration) ([]byte, error) {
	body := binary.BigEndian.AppendUint16(nil, r.ProvinceID)
	body = binary.BigEndian.AppendUint16(body, r.CityID)
	for _, f := range []struct {
		text, name string
		size       int
	}{{r.ManufacturerID, "制造商 ID", 5}, {r.TerminalModel, "终端型号", 20}, {r.TerminalID, "终端 ID", 7}} {
		encoded, err := simplifiedchinese.GBK.NewEncoder().String(f.text)
		if err != nil || len(encoded) > f.size {
			return nil, fmt.Errorf("%s 无法编码或超过 %d 字节", f.name, f.size)
		}
		body = append(body, encoded...)
		body = append(body, make([]byte, f.size-len(encoded))...)
	}
	plate, err := simplifiedchinese.GBK.NewEncoder().String(r.PlateNumber)
	if err != nil {
		return nil, fmt.Errorf("车牌号码编码失败：%w", err)
	}
	return append(append(body, r.PlateColor), plate...), nil
}

func applyCustomBits(value uint32, items []config.CustomBit) uint32 {
	for _, item := range items {
		mask := uint32(1) << item.Bit
		if item.Value == 1 {
			value |= mask
		} else {
			value &^= mask
		}
	}
	return value
}

func location(cfg config.Config, now time.Time) []byte {
	p, s, a := cfg.Position, cfg.Status, cfg.Alarms
	var alarm, status uint32
	for bit, on := range map[uint]bool{0: a.Emergency, 1: a.Overspeed, 2: a.Fatigue, 3: a.Danger} {
		if on {
			alarm |= 1 << bit
		}
	}
	for bit, on := range map[uint]bool{0: s.ACC, 1: s.Positioned, 2: p.Latitude < 0, 3: p.Longitude < 0, 18: s.GPS, 19: s.BeiDou} {
		if on {
			status |= 1 << bit
		}
	}
	alarm = applyCustomBits(alarm, a.CustomBits)
	status = applyCustomBits(status, s.CustomBits)
	body := binary.BigEndian.AppendUint32(nil, alarm)
	body = binary.BigEndian.AppendUint32(body, status)
	body = binary.BigEndian.AppendUint32(body, uint32(math.Round(math.Abs(p.Latitude)*1e6)))
	body = binary.BigEndian.AppendUint32(body, uint32(math.Round(math.Abs(p.Longitude)*1e6)))
	body = binary.BigEndian.AppendUint16(body, p.Altitude)
	body = binary.BigEndian.AppendUint16(body, uint16(math.Round(p.Speed*10)))
	body = binary.BigEndian.AppendUint16(body, p.Direction)
	// JT808 位置时间使用 UTC+8 的 BCD 时钟。
	body = append(body, bcd(now.In(time.FixedZone("UTC+8", 8*3600)).Format("060102150405"))...)
	// 附加项按 ID、长度、值编码；里程单位为 0.1 千米。
	extra := cfg.Additional
	body = binary.BigEndian.AppendUint32(append(body, 0x01, 4), uint32(math.Round(extra.Mileage*10)))
	body = append(body, 0x30, 1, extra.Signal, 0x31, 1, extra.Satellites)
	for _, item := range extra.CustomItems {
		// 配置已在加载和保存时校验。
		id, data, _ := item.Decode()
		body = append(body, id, byte(len(data)))
		body = append(body, data...)
	}
	return body
}
