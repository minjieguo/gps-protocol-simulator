package config

import (
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"gopkg.in/yaml.v3"
)

// Config 定义应用的持久化配置。
type Config struct {
	Window       Window       `yaml:"window" json:"window"`
	Server       Server       `yaml:"server" json:"server"`
	Registration Registration `yaml:"registration" json:"registration"`
	Position     Position     `yaml:"position" json:"position"`
	Status       Status       `yaml:"status" json:"status"`
	Alarms       Alarms       `yaml:"alarms" json:"alarms"`
	Additional   Additional   `yaml:"additional" json:"additional"`
}

type Window struct {
	Width  int `yaml:"width" json:"width"`
	Height int `yaml:"height" json:"height"`
}

type Server struct {
	IP       string `yaml:"ip" json:"ip"`
	Port     int    `yaml:"port" json:"port"`
	DeviceID string `yaml:"deviceId" json:"deviceId"`
	Protocol string `yaml:"protocol" json:"protocol"`
}

type Registration struct {
	ProvinceID     uint16 `yaml:"provinceId" json:"provinceId"`
	CityID         uint16 `yaml:"cityId" json:"cityId"`
	ManufacturerID string `yaml:"manufacturerId" json:"manufacturerId"`
	TerminalModel  string `yaml:"terminalModel" json:"terminalModel"`
	TerminalID     string `yaml:"terminalId" json:"terminalId"`
	PlateColor     uint8  `yaml:"plateColor" json:"plateColor"`
	PlateNumber    string `yaml:"plateNumber" json:"plateNumber"`
	AuthCode       string `yaml:"authCode" json:"authCode"`
}

type Position struct {
	Interval  int     `yaml:"interval" json:"interval"`
	Longitude float64 `yaml:"longitude" json:"longitude"`
	Latitude  float64 `yaml:"latitude" json:"latitude"`
	Altitude  uint16  `yaml:"altitude" json:"altitude"`
	Speed     float64 `yaml:"speed" json:"speed"`
	Direction uint16  `yaml:"direction" json:"direction"`
}

// CustomBit 定义状态或告警字段中的一个自定义位。
type CustomBit struct {
	Bit   uint8  `yaml:"bit" json:"bit"`
	Value uint8  `yaml:"value" json:"value"`
	Note  string `yaml:"note" json:"note"`
}

type Status struct {
	CustomBits []CustomBit `yaml:"customBits,omitempty" json:"customBits"`
	ACC        bool        `yaml:"acc" json:"acc"`
	Positioned bool        `yaml:"positioned" json:"positioned"`
	GPS        bool        `yaml:"gps" json:"gps"`
	BeiDou     bool        `yaml:"beiDou" json:"beiDou"`
}

type Alarms struct {
	CustomBits []CustomBit `yaml:"customBits,omitempty" json:"customBits"`
	Emergency  bool        `yaml:"emergency" json:"emergency"`
	Overspeed  bool        `yaml:"overspeed" json:"overspeed"`
	Fatigue    bool        `yaml:"fatigue" json:"fatigue"`
	Danger     bool        `yaml:"danger" json:"danger"`
}

// Additional 定义 JT808 位置报文的附加信息。
type Additional struct {
	CustomItems []CustomItem `yaml:"customItems,omitempty" json:"customItems"`
	Mileage     float64      `yaml:"mileage" json:"mileage"` // 千米
	Signal      uint8        `yaml:"signal" json:"signal"`
	Satellites  uint8        `yaml:"satellites" json:"satellites"`
}

// CustomItem 定义一条以十六进制保存的位置附加项。
type CustomItem struct {
	ID    string `yaml:"id" json:"id"`
	Value string `yaml:"value" json:"value"`
	Note  string `yaml:"note" json:"note"`
}

// Decode 将附加项转换为单字节 ID 和原始报文数据。
func (item CustomItem) Decode() (byte, []byte, error) {
	if len(item.ID) != 4 || item.ID[:2] != "0x" {
		return 0, nil, fmt.Errorf("附加项 ID 必须为 0x 加两位十六进制数字")
	}
	id, err := strconv.ParseUint(item.ID[2:], 16, 8)
	if err != nil {
		return 0, nil, fmt.Errorf("附加项 ID %q 无效", item.ID)
	}
	if len(item.Value) < 2 || len(item.Value) > 510 {
		return 0, nil, fmt.Errorf("附加项 %s 的值必须为 1–255 字节", item.ID)
	}
	data, err := hex.DecodeString(item.Value)
	if err != nil {
		return 0, nil, fmt.Errorf("附加项 %s 的值必须由完整的十六进制字节组成", item.ID)
	}
	return byte(id), data, nil
}

var deviceIDPattern = regexp.MustCompile(`^[0-9]{11,12}$`)

func (cfg Config) validate() error {
	if cfg.Window.Width <= 0 || cfg.Window.Height <= 0 {
		return fmt.Errorf("窗口宽度和高度必须大于零")
	}
	if net.ParseIP(cfg.Server.IP) == nil || cfg.Server.Port < 1 || cfg.Server.Port > 65535 {
		return fmt.Errorf("服务器 IP 或端口无效")
	}
	if !deviceIDPattern.MatchString(cfg.Server.DeviceID) || cfg.Server.Protocol != "JT808-2013" {
		return fmt.Errorf("设备号必须为 11 至 12 位数字，协议必须为 JT808-2013")
	}
	p := cfg.Position
	if !(p.Longitude >= -180 && p.Longitude <= 180 && p.Latitude >= -90 && p.Latitude <= 90 && p.Speed >= 0 && p.Speed <= 6553.5) || p.Direction > 359 || p.Interval < 1 || p.Interval > 86400 {
		return fmt.Errorf("经纬度、速度、方向或上报间隔超出有效范围")
	}
	if !(cfg.Additional.Mileage >= 0 && cfg.Additional.Mileage <= 429496729.5) {
		return fmt.Errorf("里程必须在 0 至 429496729.5 千米之间")
	}
	if cfg.Additional.Signal > 100 || cfg.Additional.Satellites > 99 {
		return fmt.Errorf("信号强度必须在 0 至 100 之间，卫星数必须在 0 至 99 之间")
	}
	usedIDs := map[byte]bool{0x01: true, 0x30: true, 0x31: true}
	bodySize := 40 // 固定位置字段及三项内置附加信息。
	for _, item := range cfg.Additional.CustomItems {
		id, data, err := item.Decode()
		if err != nil {
			return err
		}
		if usedIDs[id] {
			return fmt.Errorf("附加项 ID 0x%02X 已被占用或重复", id)
		}
		usedIDs[id] = true
		bodySize += 2 + len(data)
		if bodySize > 1023 {
			return fmt.Errorf("位置报文体不能超过 1023 字节")
		}
	}
	if err := validateCustomBits(cfg.Status.CustomBits, 0x000c000f); err != nil {
		return fmt.Errorf("状态自定义位：%w", err)
	}
	if err := validateCustomBits(cfg.Alarms.CustomBits, 0x0000000f); err != nil {
		return fmt.Errorf("告警自定义位：%w", err)
	}
	return nil
}

func validateCustomBits(items []CustomBit, occupied uint32) error {
	for _, item := range items {
		if item.Bit > 31 || item.Value > 1 {
			return fmt.Errorf("位号必须在 0–31 之间，值必须为 0 或 1")
		}
		mask := uint32(1) << item.Bit
		if occupied&mask != 0 {
			return fmt.Errorf("位 %d 已被占用或重复", item.Bit)
		}
		occupied |= mask
	}
	return nil
}

// Load 读取 YAML 配置，未配置的字段沿用默认值。
func Load(path string) (Config, error) {
	cfg := Config{
		Position: Position{Interval: 10},
		Window:   Window{Width: 1024, Height: 768},
		Server:   Server{IP: "127.0.0.1", Port: 8800, DeviceID: "00000000000", Protocol: "JT808-2013"},
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return cfg, Save(path, cfg)
	}
	if err != nil {
		return cfg, fmt.Errorf("读取配置 %s：%w", path, err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("解析配置 %s：%w", path, err)
	}
	return cfg, cfg.validate()
}

// Save 校验配置，并通过同目录临时文件替换已有配置。
func Save(path string, cfg Config) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".config-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
