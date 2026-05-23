// 平台配置仓储单元测试
//
// 功能描述：覆盖 PlatformConfigRepo 全部数据访问方法的白盒路径测试 + 黑盒等价类/边界值测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每个方法两条或三条路径：成功/未找到/数据库错误）
//	黑盒 — 等价类划分（存在/不存在、有数据/无数据、插入/更新）
//	Mock  — 使用 go-sqlmock 模拟 MySQL 数据库交互
package repository

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"

	"yiyan-backend/internal/model"
)

// platformConfigColumns 返回 PlatformConfig 表全部 gorm 列名
func platformConfigColumns() []string {
	return []string{"config_key", "config_value", "description", "updated_at"}
}

// =============================================================================
// TestPlatformConfigRepo_Get — 根据配置键查询单条配置
// =============================================================================

// TestPlatformConfigRepo_Get 覆盖 Get 方法的三条路径
//
// 白盒路径：
//
//	P1 — WHERE config_key = ? 命中 → 返回 *PlatformConfig + nil error
//	P2 — 未命中 → gorm.ErrRecordNotFound
//	P3 — 数据库错误 → 返回 error
//
// 注意：First() 额外附加 ORDER BY platform_config.config_key 和 LIMIT 1
func TestPlatformConfigRepo_Get(t *testing.T) {
	now := fixedTime()
	desc := "系统名称配置"

	tests := []struct {
		name      string // 测试用例名称
		key       string // 查询的配置键
		mockSetup func(mock sqlmock.Sqlmock)
		wantCfg   *model.PlatformConfig
		wantErr   bool
	}{
		{
			name: "配置存在-P1正常路径",
			key:  "system_name",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(platformConfigColumns()).
					AddRow("system_name", "易研智云", &desc, now)
				// GORM Where("config_key = ?", key).First() 生成:
				//   SELECT * FROM `platform_config` WHERE config_key = ?
				//   ORDER BY `platform_config`.`config_key` LIMIT ?
				// 参数：[key, 1]
				mock.ExpectQuery("config_key").
					WithArgs("system_name", sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantCfg: &model.PlatformConfig{
				ConfigKey: "system_name", ConfigValue: "易研智云",
				Description: &desc, UpdatedAt: now,
			},
			wantErr: false,
		},
		{
			name: "配置不存在-P2异常路径",
			key:  "nonexistent_key",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(platformConfigColumns())
				mock.ExpectQuery("config_key").
					WithArgs("nonexistent_key", sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantCfg: nil,
			wantErr: true,
		},
		{
			name: "数据库错误-P3异常路径",
			key:  "error_key",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("config_key").
					WithArgs("error_key", sqlmock.AnyArg()).
					WillReturnError(errors.New("database connection lost"))
			},
			wantCfg: nil,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()

			tt.mockSetup(mock)
			repo := NewPlatformConfigRepo(gormDB)
			got, err := repo.Get(tt.key)

			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
				assert.Nil(t, got, "配置对象应为 nil")
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, got)
				assert.Equal(t, tt.wantCfg.ConfigKey, got.ConfigKey)
				assert.Equal(t, tt.wantCfg.ConfigValue, got.ConfigValue)
				if tt.wantCfg.Description != nil {
					assert.NotNil(t, got.Description)
					assert.Equal(t, *tt.wantCfg.Description, *got.Description)
				}
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestPlatformConfigRepo_Upsert — 插入或更新平台配置
// =============================================================================

// TestPlatformConfigRepo_Upsert 覆盖 Upsert 方法的三条路径
//
// 白盒路径：
//
//	P1 — 插入新配置，Exec 成功（RowsAffected=1） → 返回 nil
//	P2 — 更新已存在配置，ON DUPLICATE KEY UPDATE 生效（RowsAffected=2） → 返回 nil
//	P3 — 数据库错误，Exec 失败 → 返回 error
func TestPlatformConfigRepo_Upsert(t *testing.T) {
	tests := []struct {
		name      string // 测试用例名称
		key       string // 配置键
		value     string // 配置值
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name:  "插入新配置-P1正常路径",
			key:   "system_name",
			value: "易研智云",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// GORM Exec() 不包裹事务，直接执行原始 SQL
				mock.ExpectExec("INSERT INTO .*platform_config.*ON DUPLICATE KEY UPDATE").
					WithArgs("system_name", "易研智云").
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
			wantErr: false,
		},
		{
			name:  "更新已存在配置-P2正常路径",
			key:   "system_name",
			value: "新名称",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// ON DUPLICATE KEY UPDATE 时 RowsAffected 返回 2
				mock.ExpectExec("INSERT INTO .*platform_config.*ON DUPLICATE KEY UPDATE").
					WithArgs("system_name", "新名称").
					WillReturnResult(sqlmock.NewResult(0, 2))
			},
			wantErr: false,
		},
		{
			name:  "数据库错误-P3异常路径",
			key:   "system_name",
			value: "易研智云",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec("INSERT INTO .*platform_config.*ON DUPLICATE KEY UPDATE").
					WithArgs("system_name", "易研智云").
					WillReturnError(errors.New("database connection lost"))
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()

			tt.mockSetup(mock)
			repo := NewPlatformConfigRepo(gormDB)
			err := repo.Upsert(tt.key, tt.value)

			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestPlatformConfigRepo_GetAll — 获取全部平台配置
// =============================================================================

// TestPlatformConfigRepo_GetAll 覆盖 GetAll 方法的两条路径
//
// 白盒路径：
//
//	P1 — Find 返回记录 → 返回配置列表
//	P2 — Find 返回空 → 返回空列表
//
// 循环覆盖：0 次迭代（空结果）、多次迭代（2 条记录）
func TestPlatformConfigRepo_GetAll(t *testing.T) {
	now := fixedTime()
	desc1 := "系统名称"
	desc2 := "Logo URL"

	tests := []struct {
		name      string // 测试用例名称
		mockSetup func(mock sqlmock.Sqlmock)
		wantLen   int // 期望结果数量
		wantErr   bool
	}{
		{
			name: "有配置-P1有数据",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(platformConfigColumns()).
					AddRow("system_name", "易研智云", &desc1, now).
					AddRow("logo_url", "https://example.com/logo.png", &desc2, now)
				// GORM Find() 生成: SELECT * FROM `platform_config`
				mock.ExpectQuery("SELECT \\* FROM .*platform_config").
					WillReturnRows(rows)
			},
			wantLen: 2,
			wantErr: false,
		},
		{
			name: "无配置-P2空列表",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(platformConfigColumns())
				mock.ExpectQuery("SELECT \\* FROM .*platform_config").
					WillReturnRows(rows)
			},
			wantLen: 0,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()

			tt.mockSetup(mock)
			repo := NewPlatformConfigRepo(gormDB)
			got, err := repo.GetAll()

			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
			} else {
				assert.NoError(t, err)
				assert.Len(t, got, tt.wantLen)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
