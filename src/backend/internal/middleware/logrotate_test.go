// 日志按天轮转 Writer 单元测试
//
// 功能描述：覆盖 middleware/logrotate.go 中 DailyRotateWriter 的全部方法
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（路径覆盖率 ≥ 90%）
//	黑盒 — 等价类划分 + 边界值分析
//
// 测试用例表
//
//	+-------+------------------------------------------+-------------------+------------------------------------+------------------------------------+-------------------------------+
//	| 编号   | 测试用例名称                              | 白盒路径          | 输入                               | 预期输出                           | 覆盖说明                      |
//	+-------+------------------------------------------+-------------------+------------------------------------+------------------------------------+-------------------------------+
//	| TC01  | TestNewDailyRotateWriter_Normal          | P1（正常创建）    | filePath 有效, maxAge=7            | writer!=nil, err==nil             | 正常创建目录+文件+清理旧日志  |
//	| TC02  | TestNewDailyRotateWriter_MaxAgeZero      | P2（跳过清理）    | filePath 有效, maxAge=0            | writer!=nil, err==nil             | 边界值：maxAge=0 跳过清理     |
//	| TC03  | TestNewDailyRotateWriter_MaxAgeNegative  | P2（跳过清理）    | filePath 有效, maxAge=-1           | writer!=nil, err==nil             | 边界值：maxAge<0 跳过清理     |
//	| TC04  | TestNewDailyRotateWriter_CreateDirError  | P3（目录创建失败）| filePath 的父目录为文件            | err!=nil                          | MkdirAll 失败返回 error       |
//	| TC05  | TestNewDailyRotateWriter_OpenFileError   | P4（文件打开失败）| filePath 为现有目录                | err!=nil                          | OpenFile 失败返回 error       |
//	| TC06  | TestWrite_Normal                         | P1（直接写入）    | 有效字符串                         | n==len(data), err==nil            | 同一天写入不触发轮转          |
//	| TC07  | TestWrite_EmptySlice                     | P1（边界值）      | []byte{}                           | n==0, err==nil                    | 空字节切片写入                |
//	| TC08  | TestWrite_LargeData                      | P1（边界值）      | 1MB 数据                           | n==1MB, err==nil                  | 大块数据写入                  |
//	| TC09  | TestWrite_CrossDayRotation               | P2（跨天轮转）    | 手动设置 currentDate 为昨天       | n>0, err==nil, 生成日期文件      | 跨天触发轮转成功              |
//	| TC10  | TestWrite_CrossDayRenameFailure          | rotate-P2（重命名失败）| 手动删除源文件后触发轮转      | n>0, err==nil                     | Rename 失败不中断写入         |
//	| TC11  | TestWrite_RotateOpenFileFailure          | P3（轮转失败）    | 轮转时无法打开新文件               | err!=nil                          | 轮转失败返回 error            |
//	| TC12  | TestClose_Normal                         | P1（正常关闭）    | Close() 一次                       | err==nil                          | 关闭当前文件句柄              |
//	| TC13  | TestClose_Idempotent                     | P2（幂等关闭）    | Close() 两次                       | 第二次 err==nil                   | 重复关闭非 nil 后返回 nil    |
//	| TC14  | TestCleanOldLogs_NoFiles                 | P2（无匹配文件）  | 空目录, maxAge=7                   | err==nil, 无文件被删              | Glob 成功但无匹配             |
//	| TC15  | TestCleanOldLogs_ExpiredByName           | P3（按名解析过期）| 存在 app-YYYY-MM-DD.log, maxAge=1  | 过期文件被删除                    | 文件名解析日期 → 过期删除    |
//	| TC16  | TestCleanOldLogs_NonExpiredByName        | P4（按名解析未过期）| 存在当天日期文件, maxAge=7       | 当天文件保留                      | 文件名解析日期 → 未过期保留  |
//	| TC17  | TestCleanOldLogs_FallbackToModTime       | P5（回退 ModTime）| app-invalid.log, 修改时间很早     | 文件被删除                        | 文件日期解析失败回退 ModTime |
//	| TC18  | TestConcurrentWrite                      | 并发写入          | 10 goroutine 并发 Write            | 总写入字节数正确, 无竞态          | Mutex 保护并发写入            |
//	+-------+------------------------------------------+-------------------+------------------------------------+------------------------------------+-------------------------------+
package middleware

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// =============================================================================
// 测试辅助函数
// =============================================================================

// setupLogrotateTempDir 创建测试专用的临时日志目录
//
// 功能描述：使用 t.TempDir() 创建自动清理的临时目录，返回目录路径和日志文件路径。
// @param t    *testing.T 测试实例
// @param name string     日志文件名（如 "app.log"）
// @return string 临时目录路径
// @return string 日志文件完整路径
func setupLogrotateTempDir(t *testing.T, name string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, name)
	return dir, logPath
}

// createTestLogFile 在指定目录创建命名的日志文件并写入内容
//
// @param t       *testing.T 测试实例
// @param dir     string     目录路径
// @param name    string     文件名（如 "app-2026-05-20.log"）
// @param content string     写入内容
// @return string 文件完整路径
func createTestLogFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("创建测试日志文件 %s 失败: %v", name, err)
	}
	return path
}

// fileExists 检查文件是否存在
//
// @param path string 文件路径
// @return bool 是否存在
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// =============================================================================
// NewDailyRotateWriter 测试
// =============================================================================

// TestNewDailyRotateWriter_Normal TC01：正常创建，maxAge>0 触发 cleanOldLogs
//
// 功能描述：验证有效路径 + maxAge=7 时创建成功，目录和文件已创建
func TestNewDailyRotateWriter_Normal(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	writer, err := NewDailyRotateWriter(logPath, 7)
	if err != nil {
		t.Fatalf("NewDailyRotateWriter 不应返回错误，实际: %v", err)
	}
	defer writer.Close()

	if writer == nil {
		t.Fatal("writer 不应为 nil")
	}
	if !fileExists(logPath) {
		t.Error("日志文件应已创建")
	}

	// 验证 currentDate 已设置为今天
	today := time.Now().Format("2006-01-02")
	if writer.currentDate != today {
		t.Errorf("currentDate = %q, 期望 %q", writer.currentDate, today)
	}
}

// TestNewDailyRotateWriter_MaxAgeZero TC02：maxAge=0 边界值，跳过 cleanOldLogs
//
// 功能描述：验证 maxAge=0 时 cleanOldLogs 不被调用，创建成功
func TestNewDailyRotateWriter_MaxAgeZero(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	writer, err := NewDailyRotateWriter(logPath, 0)
	if err != nil {
		t.Fatalf("NewDailyRotateWriter(maxAge=0) 不应返回错误，实际: %v", err)
	}
	defer writer.Close()

	if writer == nil {
		t.Fatal("writer 不应为 nil")
	}
	if writer.maxAge != 0 {
		t.Errorf("maxAge = %d, 期望 0", writer.maxAge)
	}
}

// TestNewDailyRotateWriter_MaxAgeNegative TC03：maxAge<0 边界值，跳过 cleanOldLogs
//
// 功能描述：验证 maxAge=-1 时创建成功，不触发清理逻辑
func TestNewDailyRotateWriter_MaxAgeNegative(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	writer, err := NewDailyRotateWriter(logPath, -1)
	if err != nil {
		t.Fatalf("NewDailyRotateWriter(maxAge=-1) 不应返回错误，实际: %v", err)
	}
	defer writer.Close()

	if writer == nil {
		t.Fatal("writer 不应为 nil")
	}
}

// TestNewDailyRotateWriter_CreateDirError TC04：
// MkdirAll 失败 — 在文件上创建子目录
//
// 功能描述：验证当父路径是一个文件而非目录时，MkdirAll 失败返回 error
func TestNewDailyRotateWriter_CreateDirError(t *testing.T) {
	dir := t.TempDir()
	// 在临时目录创建一个名为 "blocker" 的文件
	blockerPath := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blockerPath, []byte("block"), 0644); err != nil {
		t.Fatalf("创建测试障碍文件失败: %v", err)
	}

	// 尝试在 blocker 文件下创建子目录 — 应失败
	logPath := filepath.Join(blockerPath, "sub", "app.log")
	writer, err := NewDailyRotateWriter(logPath, 7)
	if err == nil {
		writer.Close()
		t.Fatal("期望 MkdirAll 失败返回 error，但未返回错误")
	}
}

// TestNewDailyRotateWriter_OpenFileError TC05：
// OpenFile 失败 — filePath 为现有目录
//
// 功能描述：验证当 filePath 指向一个现有目录时，OpenFile 失败返回 error
func TestNewDailyRotateWriter_OpenFileError(t *testing.T) {
	dir := t.TempDir()
	// 尝试以文件方式打开一个目录 — 应失败
	writer, err := NewDailyRotateWriter(dir, 7)
	if err == nil {
		writer.Close()
		t.Fatal("期望 OpenFile 失败返回 error，但未返回错误")
	}
}

// =============================================================================
// Write 测试
// =============================================================================

// TestWrite_Normal TC06：同一天正常写入，不触发轮转
//
// 功能描述：验证同一日期内 Write 直接写入文件，不触发 rotate
func TestWrite_Normal(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	writer, err := NewDailyRotateWriter(logPath, 7)
	if err != nil {
		t.Fatalf("预处理 NewDailyRotateWriter 失败: %v", err)
	}
	defer writer.Close()

	data := []byte("test log entry\n")
	n, err := writer.Write(data)
	if err != nil {
		t.Fatalf("Write 不应返回错误，实际: %v", err)
	}
	if n != len(data) {
		t.Errorf("写入字节数 = %d, 期望 %d", n, len(data))
	}

	// 验证数据已写入文件
	content, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("读取日志文件失败: %v", err)
	}
	if string(content) != string(data) {
		t.Errorf("文件内容 = %q, 期望 %q", string(content), string(data))
	}
}

// TestWrite_EmptySlice TC07：边界值 — 写入空字节切片
//
// 功能描述：验证写入空切片时 n=0 且无错误
func TestWrite_EmptySlice(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	writer, err := NewDailyRotateWriter(logPath, 7)
	if err != nil {
		t.Fatalf("预处理 NewDailyRotateWriter 失败: %v", err)
	}
	defer writer.Close()

	n, err := writer.Write([]byte{})
	if err != nil {
		t.Fatalf("Write([]byte{}) 不应返回错误，实际: %v", err)
	}
	if n != 0 {
		t.Errorf("写入字节数 = %d, 期望 0", n)
	}
}

// TestWrite_LargeData TC08：边界值 — 写入 1MB 大块数据
//
// 功能描述：验证大块日志数据写入成功，不丢失内容
func TestWrite_LargeData(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	writer, err := NewDailyRotateWriter(logPath, 7)
	if err != nil {
		t.Fatalf("预处理 NewDailyRotateWriter 失败: %v", err)
	}
	defer writer.Close()

	// 构造 1MB 数据块
	const size = 1024 * 1024
	largeData := make([]byte, size)
	for i := range largeData {
		largeData[i] = byte('A' + (i % 26))
	}

	n, err := writer.Write(largeData)
	if err != nil {
		t.Fatalf("Write 大块数据不应返回错误，实际: %v", err)
	}
	if n != size {
		t.Errorf("写入字节数 = %d, 期望 %d", n, size)
	}
}

// TestWrite_CrossDayRotation TC09：跨天触发轮转成功
//
// 功能描述：手动将 currentDate 设置为昨天，验证下一次 Write 触发轮转，
// 旧文件被重命名为 app-YYYY-MM-DD.log，新文件继续写入
func TestWrite_CrossDayRotation(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	writer, err := NewDailyRotateWriter(logPath, 7)
	if err != nil {
		t.Fatalf("预处理 NewDailyRotateWriter 失败: %v", err)
	}
	defer writer.Close()

	// 先写入一条当天日志
	_, err = writer.Write([]byte("day1 log\n"))
	if err != nil {
		t.Fatalf("第一次 Write 失败: %v", err)
	}

	// 手动将 currentDate 设置为昨天，模拟跨天
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	writer.currentDate = yesterday

	// 第二次写入应触发轮转
	data := []byte("day2 log\n")
	n, err := writer.Write(data)
	if err != nil {
		t.Fatalf("跨天 Write 不应返回错误，实际: %v", err)
	}
	if n != len(data) {
		t.Errorf("写入字节数 = %d, 期望 %d", n, len(data))
	}

	// 验证 currentDate 已更新为今天
	today := time.Now().Format("2006-01-02")
	if writer.currentDate != today {
		t.Errorf("轮转后 currentDate = %q, 期望 %q", writer.currentDate, today)
	}

	// 验证历史日志文件已生成（app-YYYY-MM-DD.log）
	base := filepath.Base(logPath)
	ext := filepath.Ext(base)
	prefix := base[:len(base)-len(ext)]
	historicName := prefix + "-" + yesterday + ext
	historicPath := filepath.Join(filepath.Dir(logPath), historicName)
	if !fileExists(historicPath) {
		t.Errorf("轮转后历史文件 %s 应存在", historicName)
	}

	// 验证新文件包含第二次写入的数据
	content, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("读取新日志文件失败: %v", err)
	}
	if string(content) != string(data) {
		t.Errorf("新文件内容 = %q, 期望 %q", string(content), string(data))
	}

	// 验证历史文件包含第一次写入的数据
	historicContent, err := os.ReadFile(historicPath)
	if err != nil {
		t.Fatalf("读取历史日志文件失败: %v", err)
	}
	if !strings.Contains(string(historicContent), "day1 log") {
		t.Errorf("历史文件应包含第一天的日志，内容: %q", string(historicContent))
	}
}

// TestWrite_CrossDayRenameFailure TC10：
// rotate 中 os.Rename 失败不中断，仍能打开新文件写入
//
// 功能描述：触发跨天轮转时，如果 os.Rename 失败（源文件已不存在），
// 仅向 stderr 输出日志，不返回错误，继续打开新文件正常写入
func TestWrite_CrossDayRenameFailure(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	writer, err := NewDailyRotateWriter(logPath, 7)
	if err != nil {
		t.Fatalf("预处理 NewDailyRotateWriter 失败: %v", err)
	}
	defer writer.Close()

	data := []byte("before rotation\n")
	_, err = writer.Write(data)
	if err != nil {
		t.Fatalf("预处理写入失败: %v", err)
	}

	// 设置昨天日期以触发轮转
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	writer.currentDate = yesterday

	// 关闭当前文件，然后删除它 — 这样 Rename 会失败
	if err := writer.currentFile.Close(); err != nil {
		t.Fatalf("关闭当前文件失败: %v", err)
	}
	writer.currentFile = nil

	if err := os.Remove(logPath); err != nil {
		t.Fatalf("删除日志文件失败: %v", err)
	}

	// Write 触发 rotate，Rename 失败但应继续打开新文件
	rotationData := []byte("after rotation\n")
	n, err := writer.Write(rotationData)
	if err != nil {
		t.Fatalf("Rename 失败后 Write 不应返回错误，实际: %v", err)
	}
	if n != len(rotationData) {
		t.Errorf("写入字节数 = %d, 期望 %d", n, len(rotationData))
	}

	// 验证新文件存在且包含旋转后的数据
	if !fileExists(logPath) {
		t.Error("即使 Rename 失败，新日志文件应已创建")
	}
	content, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("读取日志文件失败: %v", err)
	}
	if string(content) != string(rotationData) {
		t.Errorf("文件内容 = %q, 期望 %q", string(content), string(rotationData))
	}
}

// TestWrite_RotateOpenFileFailure TC11：
// rotate 中 os.Rename 成功后 os.OpenFile 失败，Write 返回轮转错误
//
// 功能描述：触发跨天轮转时，删除日志目录使 os.OpenFile 失败，
// 验证 Write 返回包含"日志轮转失败"的错误信息
func TestWrite_RotateOpenFileFailure(t *testing.T) {
	dir, _ := setupLogrotateTempDir(t, "app.log")

	// 在子目录中创建 writer，方便后续删除目录来模拟 OpenFile 失败
	subDir := filepath.Join(dir, "logs")
	subLogPath := filepath.Join(subDir, "app.log")

	writer, err := NewDailyRotateWriter(subLogPath, 7)
	if err != nil {
		t.Fatalf("预处理 NewDailyRotateWriter 失败: %v", err)
	}

	// 写入一条日志
	_, err = writer.Write([]byte("initial log\n"))
	if err != nil {
		t.Fatalf("预处理写入失败: %v", err)
	}

	// 设置昨天日期以触发跨天轮转
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	writer.currentDate = yesterday

	// 删除日志目录 —— rotate 中 Rename 失败（仅 stderr），OpenFile 失败（返回 error）
	if err := os.RemoveAll(subDir); err != nil {
		t.Fatalf("删除日志目录失败: %v", err)
	}

	// Write 触发 rotate → os.OpenFile 失败 → 应返回 error
	_, err = writer.Write([]byte("should fail\n"))
	if err == nil {
		t.Error("期望 Write 返回轮转失败 error，但 err 为 nil")
	}
}

// =============================================================================
// Close 测试
// =============================================================================

// TestClose_Normal TC12：正常关闭打开的文件
//
// 功能描述：验证 Close 正常关闭 currentFile 并置为 nil
func TestClose_Normal(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	writer, err := NewDailyRotateWriter(logPath, 7)
	if err != nil {
		t.Fatalf("预处理 NewDailyRotateWriter 失败: %v", err)
	}

	// 写入数据后关闭
	_, err = writer.Write([]byte("test\n"))
	if err != nil {
		t.Fatalf("预处理写入失败: %v", err)
	}

	err = writer.Close()
	if err != nil {
		t.Errorf("Close 不应返回错误，实际: %v", err)
	}

	// 验证 currentFile 已被置为 nil
	if writer.currentFile != nil {
		t.Error("Close 后 currentFile 应为 nil")
	}
}

// TestClose_Idempotent TC13：重复关闭幂等性
//
// 功能描述：验证首次 Close 成功后再次 Close 返回 nil（非 nil panic）
func TestClose_Idempotent(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	writer, err := NewDailyRotateWriter(logPath, 7)
	if err != nil {
		t.Fatalf("预处理 NewDailyRotateWriter 失败: %v", err)
	}

	// 首次关闭
	err1 := writer.Close()
	if err1 != nil {
		t.Fatalf("首次 Close 不应返回错误，实际: %v", err1)
	}

	// 重复关闭
	err2 := writer.Close()
	if err2 != nil {
		t.Errorf("重复 Close 应返回 nil，实际: %v", err2)
	}
}

// =============================================================================
// cleanOldLogs 测试
// =============================================================================

// TestCleanOldLogs_NoFiles TC14：无匹配日志文件，清理不报错
//
// 功能描述：验证在空目录下创建 writer 时 cleanOldLogs 不报错
func TestCleanOldLogs_NoFiles(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	writer, err := NewDailyRotateWriter(logPath, 7)
	if err != nil {
		t.Fatalf("NewDailyRotateWriter 失败: %v", err)
	}
	defer writer.Close()

	// cleanOldLogs 已在构造时调用，到达此处说明无 panic/error
	// 验证无匹配文件时返回 nil
	err = writer.cleanOldLogs()
	if err != nil {
		t.Errorf("cleanOldLogs 应返回 nil，实际: %v", err)
	}
}

// TestCleanOldLogs_ExpiredByName TC15：按文件名解析日期，过期文件被删除
//
// 功能描述：创建 N 天前的日期文件名日志文件，maxAge 小于该天数时文件被清理
func TestCleanOldLogs_ExpiredByName(t *testing.T) {
	dir, logPath := setupLogrotateTempDir(t, "app.log")

	// 创建过期文件（2 天前日期作为文件名）
	twoDaysAgo := time.Now().AddDate(0, 0, -2).Format("2006-01-02")
	expiredName := "app-" + twoDaysAgo + ".log"
	expiredPath := createTestLogFile(t, dir, expiredName, "expired content")

	// 创建非过期文件（今天日期作为文件名）
	today := time.Now().Format("2006-01-02")
	recentName := "app-" + today + ".log"
	recentPath := createTestLogFile(t, dir, recentName, "recent content")

	// maxAge=1，只保留 1 天内的日志
	writer, err := NewDailyRotateWriter(logPath, 1)
	if err != nil {
		t.Fatalf("NewDailyRotateWriter 失败: %v", err)
	}
	defer writer.Close()

	// 验证过期文件被删除
	if fileExists(expiredPath) {
		t.Errorf("过期文件 %s 应已删除", expiredName)
	}

	// 验证当天文件未被删除
	if !fileExists(recentPath) {
		t.Errorf("当天文件 %s 不应被删除", recentName)
	}
}

// TestCleanOldLogs_NonExpiredByName TC16：按文件名解析日期，未过期文件保留
//
// 功能描述：今天日期的文件名日志文件在 maxAge=7 时应保留
func TestCleanOldLogs_NonExpiredByName(t *testing.T) {
	dir, logPath := setupLogrotateTempDir(t, "app.log")

	today := time.Now().Format("2006-01-02")
	recentName := "app-" + today + ".log"
	recentPath := createTestLogFile(t, dir, recentName, "recent content")

	// maxAge=7，今天日期 < 7 天前，不应删除
	writer, err := NewDailyRotateWriter(logPath, 7)
	if err != nil {
		t.Fatalf("NewDailyRotateWriter 失败: %v", err)
	}
	defer writer.Close()

	if !fileExists(recentPath) {
		t.Errorf("当天日期文件 %s 不应被删除", recentName)
	}
}

// TestCleanOldLogs_FallbackToModTime TC17：文件名无法解析日期时回退到 ModTime
//
// 功能描述：创建 app-invalid.log（无法解析日期），但将文件 ModTime 设为
// maxAge+1 天之前，验证通过 ModTime 判断后删除该文件
func TestCleanOldLogs_FallbackToModTime(t *testing.T) {
	dir, logPath := setupLogrotateTempDir(t, "app.log")

	// 创建无法解析日期的文件
	invalidPath := createTestLogFile(t, dir, "app-invalid.log", "invalid date log")

	// 将文件 ModTime 设为 2 天前
	oldTime := time.Now().AddDate(0, 0, -2)
	if err := os.Chtimes(invalidPath, oldTime, oldTime); err != nil {
		t.Fatalf("设置文件 ModTime 失败: %v", err)
	}

	// maxAge=1，应通过 ModTime 判断删除
	writer, err := NewDailyRotateWriter(logPath, 1)
	if err != nil {
		t.Fatalf("NewDailyRotateWriter 失败: %v", err)
	}
	defer writer.Close()

	if fileExists(invalidPath) {
		t.Error("无法解析文件名但 ModTime 过期的文件应被删除")
	}
}

// =============================================================================
// 并发写入测试
// =============================================================================

// TestConcurrentWrite TC18：10 个 goroutine 并发写入，无竞态
//
// 功能描述：启动多个 goroutine 并发写入，验证 Mutex 正确保护，写入总字节数准确
func TestConcurrentWrite(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	writer, err := NewDailyRotateWriter(logPath, 7)
	if err != nil {
		t.Fatalf("预处理 NewDailyRotateWriter 失败: %v", err)
	}
	defer writer.Close()

	const goroutines = 10
	const writesPerGoroutine = 100
	data := []byte("concurrent log entry\n")
	dataLen := len(data)

	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := 0; i < goroutines; i++ {
		go func(id int) {
			defer wg.Done()
			for j := 0; j < writesPerGoroutine; j++ {
				n, err := writer.Write(data)
				if err != nil {
					// 并发测试中出现错误应记录
					t.Errorf("goroutine %d: Write 返回错误: %v", id, err)
					return
				}
				if n != dataLen {
					t.Errorf("goroutine %d: 写入 %d 字节, 期望 %d", id, n, dataLen)
				}
			}
		}(i)
	}

	wg.Wait()

	// 验证总写入字节数
	expectedTotal := int64(goroutines * writesPerGoroutine * dataLen)
	fileInfo, err := os.Stat(logPath)
	if err != nil {
		t.Fatalf("Stat 日志文件失败: %v", err)
	}
	if fileInfo.Size() != expectedTotal {
		t.Errorf("文件大小 = %d, 期望 %d", fileInfo.Size(), expectedTotal)
	}
}

// =============================================================================
// 综合测试
// =============================================================================

// TestDailyRotateWriter_FullLifecycle 完整生命周期测试
//
// 功能描述：验证创建→写入→关闭→跨天轮转→写入→关闭的完整流程
func TestDailyRotateWriter_FullLifecycle(t *testing.T) {
	_, logPath := setupLogrotateTempDir(t, "app.log")

	// 阶段1：创建 writer
	writer, err := NewDailyRotateWriter(logPath, 7)
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}

	// 阶段2：写入日志
	entry1 := []byte("2026-05-21 23:59:59 INFO 用户登录\n")
	if _, err := writer.Write(entry1); err != nil {
		t.Fatalf("写入失败: %v", err)
	}

	// 阶段3：模拟跨天
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	writer.currentDate = yesterday

	// 阶段4：写入第二天日志（触发轮转）
	entry2 := []byte("2026-05-22 00:00:01 INFO 系统启动\n")
	if _, err := writer.Write(entry2); err != nil {
		t.Fatalf("跨天写入失败: %v", err)
	}

	// 阶段5：关闭
	if err := writer.Close(); err != nil {
		t.Errorf("关闭失败: %v", err)
	}

	// 阶段6：关闭后 currentFile 为 nil
	if writer.currentFile != nil {
		t.Error("Close 后 currentFile 应为 nil")
	}

	// 阶段7：幂等关闭
	if err := writer.Close(); err != nil {
		t.Errorf("幂等 Close 失败: %v", err)
	}

	// 验证历史文件存在
	base := filepath.Base(logPath)
	ext := filepath.Ext(base)
	prefix := base[:len(base)-len(ext)]
	historyFile := fmt.Sprintf("%s-%s%s", prefix, yesterday, ext)
	historyPath := filepath.Join(filepath.Dir(logPath), historyFile)

	if !fileExists(historyPath) {
		t.Error("历史日志文件应存在")
	}
}
