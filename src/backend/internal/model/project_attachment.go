// 项目附件数据模型
//
// 功能描述：记录项目关联的附件信息，包括文件名、存储路径、大小、MIME 类型等。
// 表名 "project_attachment"，通过 TenantMiddleware 切换到租户 Schema。
//
// 作者：易研智云团队
// 使用场景：W5-5 项目附件上传
package model

import "time"

// ProjectAttachment 项目附件
type ProjectAttachment struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	ProjectID    uint64    `gorm:"index" json:"projectId"`
	Filename     string    `gorm:"size:255" json:"filename"`
	OriginalName string    `gorm:"size:255" json:"originalName"`
	FilePath     string    `gorm:"size:500" json:"-"`
	FileSize     int64     `json:"fileSize"`
	MimeType     string    `gorm:"size:100" json:"mimeType"`
	UploadedBy   string    `gorm:"size:100" json:"uploadedBy"`
	CreatedAt    time.Time `gorm:"autoCreateTime" json:"createdAt"`
}

// TableName 返回项目附件表名（运行时通过 TenantMiddleware 切换到租户 Schema）
func (ProjectAttachment) TableName() string {
	return "project_attachment"
}
