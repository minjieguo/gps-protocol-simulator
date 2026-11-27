package jt808

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"time"

	"protocol-simulator/config"
)

type message struct {
	id   uint16
	body []byte
}

// Run 建立 TCP 会话，完成注册或鉴权，并周期上报位置。
func Run(ctx context.Context, cfg config.Config, current func() config.Config, log func(string)) error {
	address := net.JoinHostPort(cfg.Server.IP, strconv.Itoa(cfg.Server.Port))
	log("正在连接服务器 " + address)
	dialer := net.Dialer{Timeout: 8 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("连接失败：%w", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	log("服务器连接成功 " + address)
	defer log("服务器连接断开")
	device := bcd(fmt.Sprintf("%012s", cfg.Server.DeviceID))
	reader := bufio.NewReader(conn)
	var seq uint16
	send := func(id uint16, body []byte) error {
		seq++
		frame, err := encode(id, seq, device, body)
		if err != nil {
			return err
		}
		if err = conn.SetWriteDeadline(time.Now().Add(8 * time.Second)); err != nil {
			return err
		}
		if _, err = conn.Write(frame); err != nil {
			return err
		}
		log(fmt.Sprintf("发送 0x%04X：% X", id, frame))
		return nil
	}
	started := false
	receive := func() (message, error) {
		raw := make([]byte, 0, 128)
		for {
			v, err := reader.ReadByte()
			if err != nil {
				return message{}, err
			}
			if v == 0x7e {
				if started && len(raw) > 0 {
					id, body, err := decode(raw, device)
					if err == nil {
						log(fmt.Sprintf("接收 0x%04X：7E % X 7E", id, raw))
						return message{id, body}, nil
					}
					log("忽略无效报文：" + err.Error())
				}
				started = true
				raw = raw[:0]
				continue
			}
			if started {
				if len(raw) >= 2072 {
					started = false
					raw = raw[:0]
					continue
				}
				raw = append(raw, v)
			}
		}
	}
	wait := func(id, replyTo uint16) ([]byte, error) {
		if err := conn.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
			return nil, err
		}
		for {
			m, err := receive()
			if err != nil {
				return nil, err
			}
			if m.id != id || len(m.body) < 3 || binary.BigEndian.Uint16(m.body) != replyTo {
				continue
			}
			if id == 0x8001 && (len(m.body) < 5 || binary.BigEndian.Uint16(m.body[2:]) != 0x0102) {
				continue
			}
			return m.body, nil
		}
	}
	auth := []byte(cfg.Registration.AuthCode)
	if len(auth) == 0 {
		body, err := registration(cfg.Registration)
		if err != nil {
			return err
		}
		if err = send(0x0100, body); err != nil {
			return err
		}
		reply, err := wait(0x8100, seq)
		if err != nil {
			return fmt.Errorf("等待注册应答失败：%w", err)
		}
		if reply[2] != 0 || len(reply) == 3 {
			return fmt.Errorf("注册失败或未返回鉴权码（结果码 %d）", reply[2])
		}
		auth = reply[3:]
	}
	if err := send(0x0102, auth); err != nil {
		return err
	}
	reply, err := wait(0x8001, seq)
	if err != nil {
		return fmt.Errorf("等待鉴权应答失败：%w", err)
	}
	if reply[4] != 0 {
		return fmt.Errorf("鉴权失败（结果码 %d）", reply[4])
	}
	log("鉴权成功，开始位置上报")
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		return err
	}
	readErr := make(chan error, 1)
	go func() {
		for {
			if _, err := receive(); err != nil {
				readErr <- err
				return
			}
		}
	}()
	heartbeat := time.NewTicker(time.Minute)
	defer heartbeat.Stop()
	report := time.NewTimer(0)
	defer report.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-readErr:
			return fmt.Errorf("接收失败：%w", err)
		case <-heartbeat.C:
			if err := send(0x0002, nil); err != nil {
				return err
			}
		case <-report.C:
			live := current()
			if err := send(0x0200, location(live, time.Now())); err != nil {
				return err
			}
			report.Reset(time.Duration(live.Position.Interval) * time.Second)
		}
	}
}
