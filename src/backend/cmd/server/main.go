// 易研智云 — 后端入口
//
// 功能描述：初始化数据库连接、注册路由、启动 HTTP 服务
// 作者：易研智云团队
// 使用场景：Docker / 本地开发
package main

import (
	"fmt"
	"log/slog"
	"os"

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
	db := InitDB(cfg.Database)

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())
	r.Use(middleware.Logger(db))

	router.RegisterRoutes(r, db, cfg)

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	slog.Info("服务器启动", "addr", addr)
	if err := r.Run(addr); err != nil {
		slog.Error("服务器启动失败", "error", err)
		os.Exit(1)
	}
}

// LoadConfig 读取并解析 config.yaml
//
// @return *config.Config 配置对象指针，解析失败时直接退出进程
func LoadConfig() *config.Config {
	data, err := os.ReadFile("config/config.yaml")
	if err != nil {
		slog.Error("读取配置文件失败", "error", err)
		os.Exit(1)
	}
	var cfg config.Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		slog.Error("解析配置文件失败", "error", err)
		os.Exit(1)
	}
	// 环境变量覆盖 Docker 场景下的敏感配置（数据库密码、JWT密钥等）
	if v := os.Getenv("DB_HOST"); v != "" {
		cfg.Database.Host = v
	}
	if v := os.Getenv("DB_PORT"); v != "" {
		fmt.Sscanf(v, "%d", &cfg.Database.Port)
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

// InitLogger 初始化结构化日志
//
// @param cfg config.LogConfig 日志配置（级别/格式）
func InitLogger(cfg config.LogConfig) {
	var level slog.Level
	switch cfg.Level {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	if cfg.Format == "json" {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}
	slog.SetDefault(slog.New(handler))
}

// InitDB 初始化 GORM 数据库连接池
//
// @param cfg config.DatabaseConfig 数据库配置（主机/端口/账号/密码/连接池大小）
// @return *gorm.DB GORM 数据库实例，连接失败时直接退出进程
func InitDB(cfg config.DatabaseConfig) *gorm.DB {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Name)

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Info),
	})
	if err != nil {
		slog.Error("数据库连接失败", "error", err)
		os.Exit(1)
	}

	sqlDB, err := db.DB()
	if err != nil {
		slog.Error("获取底层 sql.DB 失败", "error", err)
		os.Exit(1)
	}
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)

	slog.Info("数据库连接成功",
		"host", cfg.Host,
		"port", cfg.Port,
	)
	return db
}
