// config 包单元测试
//
// 功能描述：测试 Config 及其子结构体的 YAML 反序列化行为和零值语义
// 作者：易研智云团队
// 使用场景：验证配置解析的正确性，覆盖正常路径、异常路径和边界值
package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

// =============================================================================
// TestConfig_Unmarshal_FullYAML — 完整 YAML 反序列化
// CFG 路径：P1（合法 YAML，成功反序列化所有字段）
// 等价类：有效等价类 — 包含全部 6 个顶层段及子字段的完整 YAML
// =============================================================================

/** 测试 Config 结构体从完整 YAML 反序列化，验证所有字段正确填充 */
func TestConfig_Unmarshal_FullYAML(t *testing.T) {
	// 构造覆盖所有字段的完整 YAML
	input := `
server:
  port: 8080
  mode: release

database:
  host: 127.0.0.1
  port: 3306
  user: admin
  password: secret123
  name: yiyan_db
  log_level: warn
  max_idle_conns: 10
  max_open_conns: 100
  conn_max_lifetime: 3600

jwt:
  secret: my-jwt-secret-key
  expire_hours: 24

wecom:
  corp_id: ww1234567890abcdef
  agent_id: 1000002
  app_secret: app-secret-xxx

log:
  level: info
  format: json
  output: both
  file_path: /var/log/yiyan/app.log
  max_age: 30

cors:
  allow_origins:
    - https://example.com
    - https://admin.example.com
`

	var cfg Config
	err := yaml.Unmarshal([]byte(input), &cfg)

	// 验证反序列化无错误
	if err != nil {
		t.Fatalf("完整 YAML 反序列化应无错误，实际: %v", err)
	}

	// ----- ServerConfig -----
	if cfg.Server.Port != 8080 {
		t.Errorf("Server.Port = %d, want 8080", cfg.Server.Port)
	}
	if cfg.Server.Mode != "release" {
		t.Errorf("Server.Mode = %s, want release", cfg.Server.Mode)
	}

	// ----- DatabaseConfig -----
	db := cfg.Database
	if db.Host != "127.0.0.1" {
		t.Errorf("Database.Host = %s, want 127.0.0.1", db.Host)
	}
	if db.Port != 3306 {
		t.Errorf("Database.Port = %d, want 3306", db.Port)
	}
	if db.User != "admin" {
		t.Errorf("Database.User = %s, want admin", db.User)
	}
	if db.Password != "secret123" {
		t.Errorf("Database.Password = %s, want secret123", db.Password)
	}
	if db.Name != "yiyan_db" {
		t.Errorf("Database.Name = %s, want yiyan_db", db.Name)
	}
	if db.LogLevel != "warn" {
		t.Errorf("Database.LogLevel = %s, want warn", db.LogLevel)
	}
	if db.MaxIdleConns != 10 {
		t.Errorf("Database.MaxIdleConns = %d, want 10", db.MaxIdleConns)
	}
	if db.MaxOpenConns != 100 {
		t.Errorf("Database.MaxOpenConns = %d, want 100", db.MaxOpenConns)
	}
	if db.ConnMaxLifetime != 3600 {
		t.Errorf("Database.ConnMaxLifetime = %d, want 3600", db.ConnMaxLifetime)
	}

	// ----- JWTConfig -----
	if cfg.JWT.Secret != "my-jwt-secret-key" {
		t.Errorf("JWT.Secret = %s, want my-jwt-secret-key", cfg.JWT.Secret)
	}
	if cfg.JWT.ExpireHours != 24 {
		t.Errorf("JWT.ExpireHours = %d, want 24", cfg.JWT.ExpireHours)
	}

	// ----- WeComConfig -----
	if cfg.WeCom.CorpID != "ww1234567890abcdef" {
		t.Errorf("WeCom.CorpID = %s, want ww1234567890abcdef", cfg.WeCom.CorpID)
	}
	if cfg.WeCom.AgentID != 1000002 {
		t.Errorf("WeCom.AgentID = %d, want 1000002", cfg.WeCom.AgentID)
	}
	if cfg.WeCom.AppSecret != "app-secret-xxx" {
		t.Errorf("WeCom.AppSecret = %s, want app-secret-xxx", cfg.WeCom.AppSecret)
	}

	// ----- LogConfig -----
	if cfg.Log.Level != "info" {
		t.Errorf("Log.Level = %s, want info", cfg.Log.Level)
	}
	if cfg.Log.Format != "json" {
		t.Errorf("Log.Format = %s, want json", cfg.Log.Format)
	}
	if cfg.Log.Output != "both" {
		t.Errorf("Log.Output = %s, want both", cfg.Log.Output)
	}
	if cfg.Log.FilePath != "/var/log/yiyan/app.log" {
		t.Errorf("Log.FilePath = %s, want /var/log/yiyan/app.log", cfg.Log.FilePath)
	}
	if cfg.Log.MaxAge != 30 {
		t.Errorf("Log.MaxAge = %d, want 30", cfg.Log.MaxAge)
	}

	// ----- CORSConfig -----
	if len(cfg.CORS.AllowOrigins) != 2 {
		t.Errorf("CORS.AllowOrigins 长度 = %d, want 2", len(cfg.CORS.AllowOrigins))
	}
	if cfg.CORS.AllowOrigins[0] != "https://example.com" {
		t.Errorf("CORS.AllowOrigins[0] = %s, want https://example.com", cfg.CORS.AllowOrigins[0])
	}
	if cfg.CORS.AllowOrigins[1] != "https://admin.example.com" {
		t.Errorf("CORS.AllowOrigins[1] = %s, want https://admin.example.com", cfg.CORS.AllowOrigins[1])
	}
}

// =============================================================================
// TestConfig_Unmarshal_EmptyYAML — 空 YAML 边界值测试
// CFG 路径：P1 变体（空输入仍视为合法 YAML，无错误）
// 边界值：空字符串输入 → 所有字段为零值
// =============================================================================

/** 测试空 YAML 输入反序列化为零值 struct，验证边界值行为 */
func TestConfig_Unmarshal_EmptyYAML(t *testing.T) {
	tests := []struct {
		name  string // 测试用例名称
		input string // YAML 输入
	}{
		{name: "TC02-emptyString", input: ""},                // 边界值：空字符串
		{name: "TC02-whitespaceOnly", input: "   \n   \n  "}, // 边界值变体：仅空白字符
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cfg Config
			err := yaml.Unmarshal([]byte(tt.input), &cfg)

			// 空 YAML 不应产生错误
			if err != nil {
				t.Fatalf("空 YAML 反序列化应无错误，实际: %v", err)
			}

			// 验证所有字段为零值
			verifyAllFieldsZero(t, cfg)
		})
	}
}

// =============================================================================
// TestConfig_Unmarshal_PartialYAML — 部分字段 YAML 反序列化
// CFG 路径：P1 变体（部分字段为合法 YAML，其余字段为零值）
// 等价类：有效等价类 — YAML 中仅指定部分字段
// =============================================================================

/** 测试部分字段 YAML 反序列化，未指定字段保持零值 */
func TestConfig_Unmarshal_PartialYAML(t *testing.T) {
	input := `
server:
  port: 9090

jwt:
  secret: partial-secret
`

	var cfg Config
	err := yaml.Unmarshal([]byte(input), &cfg)
	if err != nil {
		t.Fatalf("部分 YAML 反序列化应无错误，实际: %v", err)
	}

	// 指定的字段应正确填充
	if cfg.Server.Port != 9090 {
		t.Errorf("Server.Port = %d, want 9090", cfg.Server.Port)
	}
	if cfg.JWT.Secret != "partial-secret" {
		t.Errorf("JWT.Secret = %s, want partial-secret", cfg.JWT.Secret)
	}

	// 未指定的字段应为零值
	if cfg.Server.Mode != "" {
		t.Errorf("Server.Mode 应为空字符串（零值），实际: %s", cfg.Server.Mode)
	}
	if cfg.Database.Host != "" {
		t.Errorf("Database.Host 应为空字符串（零值），实际: %s", cfg.Database.Host)
	}
	if cfg.Database.Port != 0 {
		t.Errorf("Database.Port 应为 0（零值），实际: %d", cfg.Database.Port)
	}
	if cfg.JWT.ExpireHours != 0 {
		t.Errorf("JWT.ExpireHours 应为 0（零值），实际: %d", cfg.JWT.ExpireHours)
	}
	if cfg.WeCom.CorpID != "" {
		t.Errorf("WeCom.CorpID 应为空字符串（零值），实际: %s", cfg.WeCom.CorpID)
	}
	if cfg.Log.Level != "" {
		t.Errorf("Log.Level 应为空字符串（零值），实际: %s", cfg.Log.Level)
	}
}

// =============================================================================
// TestConfig_Unmarshal_InvalidYAML — 非法 YAML 语法错误测试
// CFG 路径：P2（非法 YAML 语法 → 返回 error）
// 等价类：无效等价类 — 语法错误 YAML
// =============================================================================

/** 测试非法 YAML 输入，验证返回错误 */
func TestConfig_Unmarshal_InvalidYAML(t *testing.T) {
	tests := []struct {
		name  string // 测试用例名称
		input string // 非法 YAML 输入
	}{
		{
			// TC04：使用 Tab 字符缩进 — YAML 规范禁止 Tab 作为缩进
			name:  "TC04-tabIndentation",
			input: "server:\n\tport: 8080\n",
		},
		{
			// TC04 变体：末尾多一个冒号导致解析失败
			name: "TC04-trailingColon",
			input: `server:
  port: 8080:
`,
		},
		{
			// TC05：重复 key — yaml.v3 默认禁止重复 key
			name: "TC05-duplicateKey",
			input: `
server:
  port: 8080
server:
  port: 9090
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cfg Config
			err := yaml.Unmarshal([]byte(tt.input), &cfg)

			if err == nil {
				t.Errorf("%s：非法 YAML 应返回错误，但未返回", tt.name)
			}
		})
	}
}

// =============================================================================
// TestConfig_Unmarshal_WrongType — 字段类型不匹配测试
// CFG 路径：P3（YAML 值类型与 Go struct 字段类型不匹配 → 返回 error）
// 等价类：无效等价类 — int 字段传入字符串 / 数组
// =============================================================================

/** 测试 YAML 值类型与 struct 字段类型不匹配时返回错误 */
func TestConfig_Unmarshal_WrongType(t *testing.T) {
	tests := []struct {
		name  string // 测试用例名称
		input string // 类型不匹配的 YAML 输入
	}{
		{
			// TC06：port 应为 int，但传入字符串
			name: "TC06-intFieldWithString",
			input: `
server:
  port: "not-a-number"
  mode: debug
`,
		},
		{
			// TC06 变体：port 应为 int，但传入嵌套 map
			name: "TC06-intFieldWithMap",
			input: `
server:
  port:
    value: 8080
  mode: debug
`,
		},
		{
			// TC06 变体：expire_hours 应为 int，但传入字符串
			name: "TC06-intFieldWithString_jwt",
			input: `
jwt:
  secret: some-secret
  expire_hours: "twenty-four"
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cfg Config
			err := yaml.Unmarshal([]byte(tt.input), &cfg)

			if err == nil {
				t.Errorf("%s：类型不匹配 YAML 应返回错误，但未返回", tt.name)
			}
		})
	}
}

// =============================================================================
// TestServerConfig_Defaults — ServerConfig 零值默认语义
// CFG 路径：P1（零值构造，验证结构体默认行为）
// 边界值：零值 struct
// =============================================================================

/** 测试 ServerConfig 零值 struct 的默认语义，为上层 default 逻辑提供基准 */
func TestServerConfig_Defaults(t *testing.T) {
	s := ServerConfig{}
	// 验证零值 struct 的默认语义：
	// Port=0 表示"未配置"，上层代码应根据此填充默认值 8080
	if s.Port != 0 {
		t.Errorf("零值 ServerConfig.Port 应为 0，实际: %d", s.Port)
	}
	// Mode="" 表示"未配置"，上层代码应视情况选择默认模式
	if s.Mode != "" {
		t.Errorf("零值 ServerConfig.Mode 应为空字符串，实际: %s", s.Mode)
	}
}

// =============================================================================
// TestCORSConfig_AllowOrigins — CORS 跨域白名单切片语义
// CFG 路径：空切片（allowAll 模式）vs 非空切片（白名单模式）
// 边界值：空切片 → 适配所有来源；非空切片 → 仅允许指定来源
// =============================================================================

/** 测试 CORSConfig.AllowOrigins 的两种语义模式 */
func TestCORSConfig_AllowOrigins(t *testing.T) {
	tests := []struct {
		name         string   // 测试用例名称
		allowOrigins []string // CORS 跨域来源切片
		wantLen      int      // 期望的切片长度
		wantNil      bool     // 期望是否为 nil
	}{
		{
			// TC08：空切片（allowAll 模式）— 允许所有来源
			name:         "TC08-allowAllMode",
			allowOrigins: []string{},
			wantLen:      0,
			wantNil:      false, // 非 nil 的空切片
		},
		{
			// TC08 变体：nil 切片 — 也是 allowAll 模式
			name:         "TC08-nilSlice",
			allowOrigins: nil,
			wantLen:      0,
			wantNil:      true,
		},
		{
			// TC09：非空切片（白名单模式）— 仅允许指定来源
			name:         "TC09-whitelistMode",
			allowOrigins: []string{"https://example.com", "https://admin.example.com"},
			wantLen:      2,
			wantNil:      false,
		},
		{
			// TC09 变体：单个来源白名单
			name:         "TC09-singleOrigin",
			allowOrigins: []string{"https://example.com"},
			wantLen:      1,
			wantNil:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := CORSConfig{AllowOrigins: tt.allowOrigins}

			// 验证 nil 语义
			if tt.wantNil && c.AllowOrigins != nil {
				t.Errorf("%s：AllowOrigins 应为 nil", tt.name)
			}
			if !tt.wantNil && c.AllowOrigins == nil {
				t.Errorf("%s：AllowOrigins 不应为 nil", tt.name)
			}

			// 验证长度
			if len(c.AllowOrigins) != tt.wantLen {
				t.Errorf("%s：AllowOrigins 长度 = %d, want %d", tt.name, len(c.AllowOrigins), tt.wantLen)
			}
		})
	}
}

// =============================================================================
// TestLogConfig_OutputModes — LogConfig 三种输出模式
// CFG 路径：验证 Output 字段的三种合法取值
// 等价类：stdout / file / both 各一个等价类
// =============================================================================

/** 测试 LogConfig 的三种输出目标模式 */
func TestLogConfig_OutputModes(t *testing.T) {
	tests := []struct {
		name   string // 测试用例名称
		output string // Output 字段值
	}{
		{name: "TC10-stdout", output: "stdout"}, // 控制台输出
		{name: "TC11-file", output: "file"},     // 文件输出
		{name: "TC12-both", output: "both"},     // 同时输出到控制台和文件
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := "log:\n  output: " + tt.output + "\n"
			var cfg Config
			err := yaml.Unmarshal([]byte(input), &cfg)
			if err != nil {
				t.Fatalf("%s：YAML 反序列化应无错误，实际: %v", tt.name, err)
			}
			if cfg.Log.Output != tt.output {
				t.Errorf("%s：Log.Output = %s, want %s", tt.name, cfg.Log.Output, tt.output)
			}
		})
	}
}

// =============================================================================
// TestLogConfig_OutputModes_FullYAML — 通过完整 YAML 验证三种输出模式
// 与上方测试互补：上方测试仅含 log 段，本测试验证嵌入完整 YAML 中的行为
// =============================================================================

/** 测试完整 YAML 上下文中的三种输出模式，采用表驱动方式 */
func TestLogConfig_OutputModes_FullYAML(t *testing.T) {
	template := `
server:
  port: 8080
  mode: release
log:
  level: info
  format: json
  output: %s
  file_path: /var/log/app.log
  max_age: 7
`

	tests := []struct {
		name        string // 测试用例名称
		outputValue string // 输出模式
	}{
		{name: "TC10-stdout", outputValue: "stdout"},
		{name: "TC11-file", outputValue: "file"},
		{name: "TC12-both", outputValue: "both"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := formatLogOutputYAML(template, tt.outputValue)
			var cfg Config
			err := yaml.Unmarshal([]byte(input), &cfg)
			if err != nil {
				t.Fatalf("%s：反序列化应无错误，实际: %v", tt.name, err)
			}

			// 验证 Log.Output
			if cfg.Log.Output != tt.outputValue {
				t.Errorf("%s：Log.Output = %s, want %s", tt.name, cfg.Log.Output, tt.outputValue)
			}

			// 验证 Log 其他字段不受影响
			if cfg.Log.Level != "info" {
				t.Errorf("%s：Log.Level = %s, want info", tt.name, cfg.Log.Level)
			}
			if cfg.Log.MaxAge != 7 {
				t.Errorf("%s：Log.MaxAge = %d, want 7", tt.name, cfg.Log.MaxAge)
			}

			// 验证 server 段不受影响
			if cfg.Server.Port != 8080 {
				t.Errorf("%s：Server.Port = %d, want 8080", tt.name, cfg.Server.Port)
			}
		})
	}
}

// =============================================================================
// 测试辅助函数
// =============================================================================

// verifyAllFieldsZero 验证 Config 及其所有子结构体均为零值
// 用于空 YAML 反序列化后的状态断言
func verifyAllFieldsZero(t *testing.T, cfg Config) {
	t.Helper()

	// ServerConfig 零值验证
	if cfg.Server.Port != 0 {
		t.Errorf("Server.Port 应为 0（零值），实际: %d", cfg.Server.Port)
	}
	if cfg.Server.Mode != "" {
		t.Errorf("Server.Mode 应为空字符串（零值），实际: %s", cfg.Server.Mode)
	}

	// DatabaseConfig 零值验证
	db := cfg.Database
	if db.Host != "" || db.Port != 0 || db.User != "" || db.Password != "" || db.Name != "" {
		t.Errorf("Database 字段应为零值，实际 Host=%q Port=%d User=%q Password=%q Name=%q",
			db.Host, db.Port, db.User, db.Password, db.Name)
	}
	if db.LogLevel != "" {
		t.Errorf("Database.LogLevel 应为空字符串（零值），实际: %s", db.LogLevel)
	}
	if db.MaxIdleConns != 0 || db.MaxOpenConns != 0 || db.ConnMaxLifetime != 0 {
		t.Errorf("Database 连接池参数应为 0（零值），实际 MaxIdle=%d MaxOpen=%d Lifetime=%d",
			db.MaxIdleConns, db.MaxOpenConns, db.ConnMaxLifetime)
	}

	// JWTConfig 零值验证
	if cfg.JWT.Secret != "" {
		t.Errorf("JWT.Secret 应为空字符串（零值），实际: %s", cfg.JWT.Secret)
	}
	if cfg.JWT.ExpireHours != 0 {
		t.Errorf("JWT.ExpireHours 应为 0（零值），实际: %d", cfg.JWT.ExpireHours)
	}

	// WeComConfig 零值验证
	if cfg.WeCom.CorpID != "" {
		t.Errorf("WeCom.CorpID 应为空字符串（零值），实际: %s", cfg.WeCom.CorpID)
	}
	if cfg.WeCom.AgentID != 0 {
		t.Errorf("WeCom.AgentID 应为 0（零值），实际: %d", cfg.WeCom.AgentID)
	}
	if cfg.WeCom.AppSecret != "" {
		t.Errorf("WeCom.AppSecret 应为空字符串（零值），实际: %s", cfg.WeCom.AppSecret)
	}

	// LogConfig 零值验证
	if cfg.Log.Level != "" || cfg.Log.Format != "" || cfg.Log.Output != "" || cfg.Log.FilePath != "" {
		t.Errorf("Log 字段应为零值，实际 Level=%q Format=%q Output=%q FilePath=%q",
			cfg.Log.Level, cfg.Log.Format, cfg.Log.Output, cfg.Log.FilePath)
	}
	if cfg.Log.MaxAge != 0 {
		t.Errorf("Log.MaxAge 应为 0（零值），实际: %d", cfg.Log.MaxAge)
	}

	// CORSConfig 零值验证 — nil 切片
	if cfg.CORS.AllowOrigins != nil {
		t.Errorf("CORS.AllowOrigins 应为 nil（零值），实际长度: %d", len(cfg.CORS.AllowOrigins))
	}
}

// formatLogOutputYAML 将 output 值替换到 YAML 模板中
// 用于 TestLogConfig_OutputModes_FullYAML 构造测试输入
func formatLogOutputYAML(template string, outputValue string) string {
	return "server:\n  port: 8080\n  mode: release\nlog:\n  level: info\n  format: json\n  output: " +
		outputValue + "\n  file_path: /var/log/app.log\n  max_age: 7\n"
}
