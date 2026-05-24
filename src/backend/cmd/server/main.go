// 易研智云 — 后端入口
//
// 功能描述：初始化数据库连接、注册路由、启动 HTTP 服务
// 作者：易研智云团队
// 使用场景：Docker / 本地开发
package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v3"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"yiyan-backend/config"
	"yiyan-backend/internal/middleware"
	"yiyan-backend/internal/router"
)

func main() {
	cfg := LoadConfig()
	logCloser := InitLogger(cfg.Log)
	defer logCloser.Close()
	slog.Info("配置加载成功")
	gin.SetMode(cfg.Server.Mode)

	db := InitDB(cfg.Database)

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS(cfg.CORS))
	r.Use(middleware.RequestID())
	r.Use(middleware.Logger())

	// 附件上传目录与大小限制（提供默认值）
	uploadDir := cfg.Upload.Dir
	if uploadDir == "" {
		uploadDir = "./uploads"
	}
	maxSizeMB := cfg.Upload.MaxSizeMB
	if maxSizeMB <= 0 {
		maxSizeMB = 50
	}

	if err := router.RegisterRoutes(r, cfg.JWT.Secret, cfg.JWT.ExpireHours, cfg.WeCom, db, uploadDir, maxSizeMB); err != nil {
		logFatal("路由注册失败", err)
	}

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	slog.Info("服务器启动", "addr", addr)
	if err := r.Run(addr); err != nil {
		slog.Error("服务器启动失败", "error", err)
		os.Exit(1)
	}
}

// LoadConfig 读取并解析 config.yaml
//
// @param 无（路径优先取环境变量 CONFIG_PATH，默认 "config/config.yaml"）
// @return *config.Config 配置对象指针
// @throws 读取或解析失败时退出进程
func LoadConfig() *config.Config {
	path := os.Getenv("CONFIG_PATH")
	if path == "" {
		path = "config/config.yaml"
	}

	data, err := os.ReadFile(path)
	if err != nil {
		logFatal("读取配置文件失败", err)
	}
	var cfg config.Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		logFatal("解析配置文件失败", err)
	}
	// 环境变量覆盖 Docker 场景下的敏感配置（数据库密码、JWT密钥等）
	if v := os.Getenv("DB_HOST"); v != "" {
		cfg.Database.Host = v
	}
	if v := os.Getenv("DB_PORT"); v != "" {
		if _, err := fmt.Sscanf(v, "%d", &cfg.Database.Port); err != nil {
			slog.Warn("环境变量 DB_PORT 格式无效，使用配置文件默认值", "value", v)
		}
	}
	if v := os.Getenv("DB_USER"); v != "" {
		cfg.Database.User = v
	}
	if v := os.Getenv("DB_PASSWORD"); v != "" {
		cfg.Database.Password = v
	}
	if v := os.Getenv("JWT_SECRET"); v != "" {
		cfg.JWT.Secret = v
	}
	return &cfg
}

// logFatal 记录错误日志并退出进程
//
// @param msg string 错误描述
// @param err error 错误对象
func logFatal(msg string, err error) {
	slog.Error(msg, "error", err)
	os.Exit(1)
}

// InitLogger 初始化结构化日志
//
// 当 output 为 "file" 或 "both" 时，使用 DailyRotateWriter 实现按天日志轮转。
// 返回 io.Closer 供调用方在应用退出前关闭日志文件。
//
// @param cfg config.LogConfig 日志配置（级别/格式/输出目标）
// @return io.Closer 日志文件关闭器，调用方应 defer Close()
func InitLogger(cfg config.LogConfig) io.Closer {
	var level slog.Level
	if err := level.UnmarshalText([]byte(strings.ToUpper(cfg.Level))); err != nil {
		level = slog.LevelInfo
		_, _ = fmt.Fprintf(os.Stderr, "[init] 无效的日志级别配置 %q，回退到 info\n", cfg.Level)
	}

	opts := &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				a.Value = slog.StringValue(a.Value.Time().Format("2006-01-02 15:04:05.000"))
			}
			return a
		},
	}

	var handler slog.Handler
	var closer io.Closer = nopCloser{} // 默认空 Closer，在 file/both 模式下替换为 DailyRotateWriter

	textHandler := func(w io.Writer) slog.Handler {
		if cfg.Format == "json" {
			return slog.NewJSONHandler(w, opts)
		}
		return slog.NewTextHandler(w, opts)
	}

	switch cfg.Output {
	case "file", "both":
		// 确保日志目录存在（MkdirAll 幂等）
		if err := os.MkdirAll(filepath.Dir(cfg.FilePath), 0755); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "[init] 无法创建日志目录 %s: %v，回退到 stdout\n", cfg.FilePath, err)
			handler = textHandler(os.Stdout)
			break
		}
		writer, err := middleware.NewDailyRotateWriter(cfg.FilePath, cfg.MaxAge)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "[init] 无法创建日志轮转Writer %s: %v，回退到 stdout\n", cfg.FilePath, err)
			handler = textHandler(os.Stdout)
		} else {
			closer = writer
			if cfg.Output == "both" {
				handler = textHandler(io.MultiWriter(os.Stdout, writer))
			} else {
				handler = textHandler(writer)
			}
		}
	default: // "stdout" or any other value
		handler = textHandler(os.Stdout)
	}

	slog.SetDefault(slog.New(handler))
	slog.Info("日志系统初始化完成",
		"level", cfg.Level,
		"format", cfg.Format,
		"output", cfg.Output,
	)
	return closer
}

// nopCloser 空 Closer，用于 stdout 模式下的占位返回值
//
// 实现 io.Closer 接口，Close() 为空操作。
type nopCloser struct{}

func (nopCloser) Close() error { return nil }

// InitDB 初始化 GORM 数据库连接池
//
// @param cfg config.DatabaseConfig 数据库配置（主机/端口/账号/密码/连接池大小/日志级别）
// @return *gorm.DB GORM 数据库实例
// @throws 连接失败时退出进程
func InitDB(cfg config.DatabaseConfig) *gorm.DB {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Name)

	gormLogLevel := parseGormLogLevel(cfg.LogLevel)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormLogLevel),
	})
	if err != nil {
		logFatal("数据库连接失败", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		logFatal("获取底层 sql.DB 失败", err)
	}
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(time.Duration(cfg.ConnMaxLifetime) * time.Second)

	slog.Info("数据库连接成功",
		"host", cfg.Host,
		"port", cfg.Port,
	)
	return db
}

// parseGormLogLevel 将字符串日志级别转换为 GORM 级别常量
//
// @param level string 日志级别字符串（silent / error / warn / info）
// @return gormlogger.LogLevel GORM 日志级别常量
func parseGormLogLevel(level string) gormlogger.LogLevel {
	switch strings.ToLower(level) {
	case "silent":
		return gormlogger.Silent
	case "error":
		return gormlogger.Error
	case "warn":
		return gormlogger.Warn
	default:
		return gormlogger.Info
	}
}
