package config

import (
	"os"
	"time"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Server  ServerConfig  `toml:"server"`
	Storage StorageConfig `toml:"storage"`
	Limits  LimitsConfig  `toml:"limits"`
	Cleanup CleanupConfig `toml:"cleanup"`
	Admin   AdminConfig   `toml:"admin"`
}

type ServerConfig struct {
	Host     string    `toml:"host"`
	Port     int       `toml:"port"`
	BaseURL  string    `toml:"base_url"`
	TLS      TLSConfig `toml:"tls"`
}

type TLSConfig struct {
	Enabled  bool   `toml:"enabled"`
	CertFile string `toml:"cert_file"`
	KeyFile  string `toml:"key_file"`
	AutoCert bool   `toml:"auto_cert"`
}

type StorageConfig struct {
	Type string   `toml:"type"`
	Path string   `toml:"path"`
	S3   S3Config `toml:"s3"`
}

type S3Config struct {
	Endpoint  string `toml:"endpoint"`
	Bucket    string `toml:"bucket"`
	AccessKey string `toml:"access_key"`
	SecretKey string `toml:"secret_key"`
	Region    string `toml:"region"`
}

type LimitsConfig struct {
	MaxFileSize   string `toml:"max_file_size"`
	MaxExpiry     string `toml:"max_expiry"`
	DefaultExpiry string `toml:"default_expiry"`
}

type CleanupConfig struct {
	Interval string `toml:"interval"`
}

type AdminConfig struct {
	Token string `toml:"token"`
}

func (c *Config) MaxFileSizeBytes() int64 {
	return parseSize(c.Limits.MaxFileSize, 2*1024*1024*1024) // default 2GB
}

func (c *Config) MaxExpiryDuration() time.Duration {
	return parseDuration(c.Limits.MaxExpiry, 7*24*time.Hour)
}

func (c *Config) DefaultExpiryDuration() time.Duration {
	return parseDuration(c.Limits.DefaultExpiry, 24*time.Hour)
}

func (c *Config) CleanupInterval() time.Duration {
	return parseDuration(c.Cleanup.Interval, 5*time.Minute)
}

func Load(path string) (*Config, error) {
	cfg := &Config{
		Server: ServerConfig{
			Host:    "0.0.0.0",
			Port:    8080,
			BaseURL: "http://localhost:8080",
		},
		Storage: StorageConfig{
			Type: "local",
			Path: "./data/files",
		},
		Limits: LimitsConfig{
			MaxFileSize:   "2GB",
			MaxExpiry:     "7d",
			DefaultExpiry: "24h",
		},
		Cleanup: CleanupConfig{
			Interval: "5m",
		},
	}

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if err := toml.Unmarshal(data, cfg); err != nil {
			return nil, err
		}
	}

	return cfg, nil
}

func parseSize(s string, defaultVal int64) int64 {
	if s == "" {
		return defaultVal
	}
	var num int64
	var unit string
	for i, c := range s {
		if c < '0' || c > '9' {
			num = parseInt64(s[:i])
			unit = s[i:]
			break
		}
	}
	if num == 0 {
		return defaultVal
	}
	switch unit {
	case "KB", "kb":
		return num * 1024
	case "MB", "mb":
		return num * 1024 * 1024
	case "GB", "gb":
		return num * 1024 * 1024 * 1024
	default:
		return num
	}
}

func parseDuration(s string, defaultVal time.Duration) time.Duration {
	if s == "" {
		return defaultVal
	}
	var num int64
	var unit string
	for i, c := range s {
		if c < '0' || c > '9' {
			num = parseInt64(s[:i])
			unit = s[i:]
			break
		}
	}
	if num == 0 {
		return defaultVal
	}
	switch unit {
	case "s":
		return time.Duration(num) * time.Second
	case "m":
		return time.Duration(num) * time.Minute
	case "h":
		return time.Duration(num) * time.Hour
	case "d":
		return time.Duration(num) * 24 * time.Hour
	default:
		return defaultVal
	}
}

func parseInt64(s string) int64 {
	var n int64
	for _, c := range s {
		n = n*10 + int64(c-'0')
	}
	return n
}
