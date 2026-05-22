// 基础仓储单元测试
//
// 功能描述：覆盖 BaseRepo 结构体的 DB() 和 Tn() 方法
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每个方法仅一条路径，覆盖率 100%）
//	黑盒 — 等价类划分（正常输入、空输入）+ 边界值分析
package repository

import (
	"testing"

	"gorm.io/gorm"
)

// =============================================================================
// TestBaseRepo_DB — DB() 返回底层 *gorm.DB 实例
// =============================================================================

// TestBaseRepo_DB 验证 DB() 方法返回构造时传入的同一 *gorm.DB 实例
//
// 白盒路径：P1 — 无分支单路径（简单 getter）
// 等价类：有效 — 传入非空 *gorm.DB，应返回相同指针
func TestBaseRepo_DB(t *testing.T) {
	db := &gorm.DB{}
	repo := NewBaseRepo(db)
	got := repo.DB()
	if got != db {
		t.Errorf("DB() = %v, 期望 %v — 应返回构造器传入的同一 *gorm.DB 实例", got, db)
	}
}

// =============================================================================
// TestBaseRepo_Tn — Tn() 拼接 schema.tableName
// =============================================================================

// TestBaseRepo_Tn 验证 Tn() 将 schema 和 tableName 以点号拼接
//
// 功能描述：覆盖正常输入、空 schema、空 tableName、两者均空的等价类
//
//	白盒路径：P1 — 无分支单路径（Sprintf 拼接）
//	黑盒 — 等价类划分 + 边界值分析
func TestBaseRepo_Tn(t *testing.T) {
	repo := NewBaseRepo(nil)

	tests := []struct {
		name      string // 测试用例名称
		schema    string // schema 输入
		tableName string // tableName 输入
		want      string // 预期拼接结果
	}{
		{
			name:      "正常schema和表名",
			schema:    "tenant_001",
			tableName: "user",
			want:      "tenant_001.user",
		},
		{
			name:      "空schema-有效等价类",
			schema:    "",
			tableName: "user",
			want:      ".user",
		},
		{
			name:      "空表名-有效等价类",
			schema:    "tenant_001",
			tableName: "",
			want:      "tenant_001.",
		},
		{
			name:      "两者都为空-边界值",
			schema:    "",
			tableName: "",
			want:      ".",
		},
		{
			name:      "schema含特殊字符-边界值",
			schema:    "schema_test",
			tableName: "my-table",
			want:      "schema_test.my-table",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := repo.Tn(tt.schema, tt.tableName)
			if got != tt.want {
				t.Errorf("Tn(%q, %q) = %q, 期望 %q", tt.schema, tt.tableName, got, tt.want)
			}
		})
	}
}
