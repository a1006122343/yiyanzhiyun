// 基础仓储，提供多 Schema 数据访问能力
//
// 功能描述：封装 GORM *gorm.DB，提供平台库和租户库的统一访问接口
//          通过 Tn 方法自动拼接 Schema 前缀，实现多租户隔离
// 作者：易研智云团队
// 使用场景：所有 Repository 嵌入此结构体
package repository

import (
	"fmt"

	"gorm.io/gorm"
)

// BaseRepo 基础仓储
type BaseRepo struct {
	db *gorm.DB // GORM 数据库实例（连接池）
}

// NewBaseRepo 创建基础仓储
//
// @param db *gorm.DB GORM 数据库实例
// @return *BaseRepo
func NewBaseRepo(db *gorm.DB) *BaseRepo {
	return &BaseRepo{db: db}
}

// DB 返回原始 GORM 实例（用于平台层查询）
//
// 功能描述：返回未做 Schema 限定的 *gorm.DB，用于平台表（如 enterprise、role）的查询
// @return *gorm.DB
func (r *BaseRepo) DB() *gorm.DB {
	return r.db
}

// Tn 返回带 Schema 前缀的表名
//
// 功能描述：拼接 schema.tableName，用于租户级查询实现 schema 隔离
//          每次调用返回新字符串，不修改 gorm.DB 内部状态，连接池安全
// @param schema string Schema 名称（如 "tenant_xxx"）
// @param tableName string 表名称
// @return string 完整表名（schema.tableName）
func (r *BaseRepo) Tn(schema, tableName string) string {
	return fmt.Sprintf("%s.%s", schema, tableName)
}
