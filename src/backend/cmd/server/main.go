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
	InitLogger(cfg.Log)
	gin.SetMode(cfg.Server.Mode)

	db := InitDB(cfg.Database)

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS(cfg.CORS))
	r.Use(middleware.Logger())

	if err := router.RegisterRoutes(r, cfg.JWT.Secret, db); err != nil {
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
// @param cfg config.LogConfig 日志配置（级别/格式/输出目标）
func InitLogger(cfg config.LogConfig) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(strings.ToUpper(cfg.Level))); err != nil {
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{Level: level}

	var handler slog.Handler
	textHandler := func(w io.Writer) slog.Handler {
		if cfg.Format == "json" {
			return slog.NewJSONHandler(w, opts)
		}
		return slog.NewTextHandler(w, opts)
	}

	switch cfg.Output {
	case "file":
		file, err := os.OpenFile(cfg.FilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			slog.Warn("无法打开日志文件，回退到 stdout", "path", cfg.FilePath, "error", err)
			handler = textHandler(os.Stdout)
		} else {
			handler = textHandler(file)
		}
	case "both":
		file, err := os.OpenFile(cfg.FilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			slog.Warn("无法打开日志文件，回退到 stdout", "path", cfg.FilePath, "error", err)
			handler = textHandler(os.Stdout)
		} else {
			handler = textHandler(io.MultiWriter(os.Stdout, file))
		}
	default: // "stdout" or any other value
		handler = textHandler(os.Stdout)
	}

	slog.SetDefault(slog.New(handler))
}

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
