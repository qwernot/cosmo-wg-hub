// Package config 负责加载 WG-Hub 的运行期配置。
// 配置来源优先级：命令行参数 > WGHUB_* 环境变量 > 默认值。
package config

import (
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config 是 WG-Hub 的运行期配置。
type Config struct {
	Version  string
	Port     int
	Bind     string
	DataDir  string
	Dev      bool
	LogLevel string
	Once     bool
	Cleanup  bool
}

// Load 解析命令行参数与环境变量。
func Load(args []string) *Config {
	defaultData := envOr("WGHUB_DATA_DIR", "/var/lib/wghub")
	c := &Config{
		Version:  "1.2.1",
		Port:     envInt("WGHUB_PORT", 9090),
		Bind:     envOr("WGHUB_BIND", "0.0.0.0"),
		DataDir:  defaultData,
		Dev:      envBool("WGHUB_DEV", false),
		LogLevel: envOr("WGHUB_LOG_LEVEL", "info"),
	}

	fs := flag.NewFlagSet("wghub", flag.ContinueOnError)
	fs.IntVar(&c.Port, "port", c.Port, "Web 监听端口")
	fs.StringVar(&c.Bind, "bind", c.Bind, "Web 监听地址")
	fs.StringVar(&c.DataDir, "data", c.DataDir, "数据目录（数据库、密钥、日志、备份）")
	fs.BoolVar(&c.Dev, "dev", c.Dev, "开发模式：使用内存后端，不操作真实网络")
	fs.BoolVar(&c.Once, "once", false, "只执行一次配置收敛后退出")
	fs.BoolVar(&c.Cleanup, "cleanup", false, "删除本应用创建的全部网络对象后退出")
	fs.StringVar(&c.LogLevel, "log-level", c.LogLevel, "日志级别：debug / info / warn / error")
	_ = fs.Parse(args)

	if c.Port == 0 {
		c.Port = 9090
	}
	return c
}

// SlogLevel 把 LogLevel 文本转成 slog 级别，无法识别时回退 info。
func (c *Config) SlogLevel() slog.Level {
	switch strings.ToLower(strings.TrimSpace(c.LogLevel)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// DBPath 返回 SQLite 数据库文件路径。
func (c *Config) DBPath() string { return filepath.Join(c.DataDir, "wghub.db") }

// MasterKeyPath 返回主密钥文件路径（AES-256-GCM，用于加密私钥与凭据落库）。
func (c *Config) MasterKeyPath() string { return filepath.Join(c.DataDir, "master.key") }

// NetStatePath 返回网络安全状态文件路径。
func (c *Config) NetStatePath() string { return filepath.Join(c.DataDir, "netstate.json") }

// LogDir 返回日志目录。
func (c *Config) LogDir() string { return filepath.Join(c.DataDir, "log") }

// ShareDir 返回内置备份与快照导出目录。
func (c *Config) ShareDir() string { return filepath.Join(c.DataDir, "backups") }

// BackupDirs 返回额外配置的计划备份目录（通过 WGHUB_BACKUP_DIRS，冒号分隔）。
func (c *Config) BackupDirs() []string {
	raw := strings.TrimSpace(os.Getenv("WGHUB_BACKUP_DIRS"))
	if raw == "" {
		return nil
	}
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, p := range strings.Split(raw, ":") {
		p = strings.TrimSpace(p)
		if p == "" || !filepath.IsAbs(p) || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, filepath.Clean(p))
	}
	return out
}

// EnsureDirs 创建所有必需目录。
func (c *Config) EnsureDirs() error {
	for _, d := range []string{c.DataDir, c.LogDir(), c.ShareDir()} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return err
		}
	}
	return nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envBool(key string, def bool) bool {
	if v := strings.ToLower(strings.TrimSpace(os.Getenv(key))); v != "" {
		return v == "1" || v == "true" || v == "yes"
	}
	return def
}
