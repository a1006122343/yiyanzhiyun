// 统一配置结构体
//
// 功能描述：定义 config.yaml 的解析结构，覆盖服务器、数据库、JWT、企业微信、日志五类配置
// 作者：易研智云团队
// 使用场景：main.go 启动时读取配置
package config

// Config 应用配置根结构
type Config struct {
	Server   ServerConfig   `yaml:"server"`   // 服务器配置
	Database DatabaseConfig `yaml:"database"` // 数据库配置
	JWT      JWTConfig      `yaml:"jwt"`      // JWT 鉴权配置
	WeCom    WeComConfig    `yaml:"wecom"`    // 企业微信集成配置
	Log      LogConfig      `yaml:"log"`      // 日志配置
	CORS     CORSConfig     `yaml:"cors"`     // 跨域配置
	Upload   UploadConfig   `yaml:"upload"`   // 文件上传配置
}

// ServerConfig 服务器配置
type ServerConfig struct {
	Port int    `yaml:"port"` // 监听端口，默认 8080
	Mode string `yaml:"mode"` // 运行模式：debug / release
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Host     string `yaml:"host"`     // 数据库主机地址
	Port     int    `yaml:"port"`     // 数据库端口
	User     string `yaml:"user"`     // 数据库用户
	Password string `yaml:"password"` // 数据库密码
	Name     string `yaml:"name"`     // 数据库名称

	LogLevel        string `yaml:"log_level"`         // GORM 日志级别：silent / error / warn / info
	MaxIdleConns    int    `yaml:"max_idle_conns"`    // 最大空闲连接数
	MaxOpenConns    int    `yaml:"max_open_conns"`    // 最大打开连接数
	ConnMaxLifetime int    `yaml:"conn_max_lifetime"` // 连接最大存活时间（秒）
}

// JWTConfig JWT 鉴权配置
type JWTConfig struct {
	Secret      string `yaml:"secret"`       // JWT 签名密钥
	ExpireHours int    `yaml:"expire_hours"` // Token 过期时间（小时）
}

// WeComConfig 企业微信配置
type WeComConfig struct {
	CorpID    string `yaml:"corp_id"`    // 企业微信 CorpID
	AgentID   int    `yaml:"agent_id"`   // 企业微信应用 AgentID
	AppSecret string `yaml:"app_secret"` // 企业微信应用 Secret
}

// CORSConfig 跨域配置
type CORSConfig struct {
	AllowOrigins []string `yaml:"allow_origins"` // 允许的跨域来源，为空时允许所有
}

// LogConfig 日志配置
type LogConfig struct {
	Level    string `yaml:"level"`     // 日志级别：debug / info / warn / error
	Format   string `yaml:"format"`    // 日志格式：json / text
	Output   string `yaml:"output"`    // 输出目标：file / stdout / both
	FilePath string `yaml:"file_path"` // 文件日志路径
	MaxAge   int    `yaml:"max_age"`   // 日志保留天数（预留，日志轮转时使用）
}

// UploadConfig 文件上传配置
type UploadConfig struct {
	Dir       string `yaml:"dir"`         // 上传目录路径
	MaxSizeMB int64  `yaml:"max_size_mb"` // 单文件最大大小（MB）
}
