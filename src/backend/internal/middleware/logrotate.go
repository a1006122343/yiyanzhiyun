// 日志按天轮转 Writer
//
// 功能描述：实现 io.Writer 接口，自动按天轮转日志文件，
// 每日零点后将当天日志重命名为 app-YYYY-MM-DD.log，并开启新文件，
// 启动时自动清理超过保留天数的历史日志文件。
// 作者：易研智云团队
// 使用场景：InitLogger 中替代 os.OpenFile，实现文件日志的自动轮转与清理
package middleware

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// DailyRotateWriter 按天轮转的日志 Writer
//
// 同时实现 io.Writer 和 io.Closer 接口，
// 写入时自动检测日期变更并触发轮转。
type DailyRotateWriter struct {
	mu          sync.Mutex // 保护并发写入
	currentFile *os.File   // 当前日志文件句柄
	currentDate string     // 当前文件对应的日期（格式 "2006-01-02"）
	filePath    string     // 日志文件路径（如 /var/log/yiyanzhiyun/app.log）
	maxAge      int        // 日志保留天数，≤0 时不清理
}

// NewDailyRotateWriter 创建按天轮转的日志 Writer
//
// 自动创建日志文件所在父目录，启动时清理过期历史日志。
//
// @param filePath string 日志文件路径（如 /var/log/yiyanzhiyun/app.log）
// @param maxAge   int    日志保留天数，≤0 时不清理
// @return *DailyRotateWriter 轮转 Writer 实例
// @return error              创建目录或打开文件失败时返回错误
func NewDailyRotateWriter(filePath string, maxAge int) (*DailyRotateWriter, error) {
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("创建日志目录失败 %s: %w", dir, err)
	}

	today := time.Now().Format("2006-01-02")

	f, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("打开日志文件失败 %s: %w", filePath, err)
	}

	w := &DailyRotateWriter{
		currentFile: f,
		currentDate: today,
		filePath:    filePath,
		maxAge:      maxAge,
	}

	if maxAge > 0 {
		if err := w.cleanOldLogs(); err != nil {
			// 清理失败不影响正常写入，仅记录
			_, _ = fmt.Fprintf(os.Stderr, "[logrotate] 清理过期日志失败: %v\n", err)
		}
	}

	return w, nil
}

// Write 写入日志字节数据
//
// 写入前自动检查日期是否跨天，跨天则先执行轮转。
//
// @param p []byte 待写入的日志数据
// @return n   int  实际写入的字节数
// @return err error 写入失败时返回错误
func (w *DailyRotateWriter) Write(p []byte) (n int, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	today := time.Now().Format("2006-01-02")
	if w.currentDate != today {
		if err := w.rotate(); err != nil {
			return 0, fmt.Errorf("日志轮转失败: %w", err)
		}
	}

	return w.currentFile.Write(p)
}

// rotate 执行日志文件轮转
//
// 关闭当前文件，将其重命名为 app-YYYY-MM-DD.log（日期为当前文件对应的日期），
// 然后打开新的 app.log 开始写入新一天的日志。
//
// @return error 打开新文件失败时返回错误
func (w *DailyRotateWriter) rotate() error {
	if w.currentFile != nil {
		w.currentFile.Close()
		w.currentFile = nil
	}

	dir := filepath.Dir(w.filePath)
	base := filepath.Base(w.filePath)
	ext := filepath.Ext(base)                     // .log
	prefix := base[:len(base)-len(ext)]           // app
	oldName := prefix + "-" + w.currentDate + ext // app-2026-05-21.log
	oldPath := filepath.Join(dir, oldName)

	// 重命名当前日志为历史日志（Linux 下 os.Rename 为原子操作）
	if err := os.Rename(w.filePath, oldPath); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "[logrotate] 日志轮转重命名失败 %s -> %s: %v\n", w.filePath, oldPath, err)
	}

	f, err := os.OpenFile(w.filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}

	w.currentFile = f
	w.currentDate = time.Now().Format("2006-01-02")
	return nil
}

// cleanOldLogs 清理超过保留天数的历史日志文件
//
// 遍历日志目录中匹配 app-*.log 的文件，删除修改时间早于 maxAge 天的文件。
//
// @return error 遍历目录失败时返回错误
func (w *DailyRotateWriter) cleanOldLogs() error {
	dir := filepath.Dir(w.filePath)
	base := filepath.Base(w.filePath)
	ext := filepath.Ext(base)
	prefix := base[:len(base)-len(ext)]
	pattern := filepath.Join(dir, prefix+"-*"+ext)

	matches, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}

	cutoff := time.Now().AddDate(0, 0, -w.maxAge)
	datePrefix := prefix + "-"
	dateSuffix := ext
	for _, path := range matches {
		base := filepath.Base(path)
		// 优先从文件名解析日期（app-YYYY-MM-DD.log），解析失败则回退到 ModTime
		dateStr := strings.TrimPrefix(base, datePrefix)
		dateStr = strings.TrimSuffix(dateStr, dateSuffix)
		if t, err := time.Parse("2006-01-02", dateStr); err == nil {
			if t.Before(cutoff) {
				os.Remove(path)
			}
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			os.Remove(path)
		}
	}

	return nil
}

// Close 关闭当前日志文件
//
// 应用退出前调用，确保缓冲区数据刷盘。
//
// @return error 关闭失败时返回错误
func (w *DailyRotateWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.currentFile != nil {
		err := w.currentFile.Close()
		w.currentFile = nil
		return err
	}
	return nil
}
