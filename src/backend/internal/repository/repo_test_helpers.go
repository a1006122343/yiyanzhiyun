// 仓储层单元测试公共辅助函数
//
// 功能描述：提供 sqlmock GORM DB 创建、固定时间等各测试文件共用的辅助方法
// 作者：易研智云团队
package repository

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// newMockGormDB 创建用于测试的 sqlmock + GORM DB 实例
//
// 功能描述：基于 go-sqlmock 和 MySQL driver 创建 GORM DB，使用正则匹配 SQL 语句
//
//	以便灵活匹配 GORM 生成的复杂查询（含 Begin/Commit/Rollback 事务语句）
//
// @param t *testing.T 测试实例
// @return *gorm.DB GORM 数据库实例
// @return sqlmock.Sqlmock 用于设置期望的 mock 接口
// @return func() 清理函数（关闭 sqlDB 连接）
func newMockGormDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		DSN:                       "mock:mock@tcp(127.0.0.1:3306)/testdb?charset=utf8mb4&parseTime=True",
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	if err != nil {
		sqlDB.Close()
		t.Fatalf("创建 GORM DB 失败: %v", err)
	}

	return gormDB, mock, func() { sqlDB.Close() }
}

// fixedTime 返回固定的测试用时间，保证用例可重复
//
// @return time.Time UTC 时间 2025-01-15T10:30:00Z
func fixedTime() time.Time {
	return time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
}
