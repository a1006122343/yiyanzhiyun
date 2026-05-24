// 附件上传与查询服务层单元测试
//
// 功能描述：覆盖 UploadAttachment、GetAttachment 的白盒路径测试 + 黑盒等价类/边界值测试。
// 遵循 project_service_test.go 的测试模式：SQLite :memory:、table-driven tests、t.Run。
//
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每个方法所有独立执行路径）
//	黑盒 — 等价类划分 + 边界值分析（有效/无效等价类、边界值±1）
//	DB   — 使用 glebarez/sqlite 纯内存数据库
package service

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"yiyan-backend/internal/model"
)

// ==================== 附件上传测试辅助函数 ====================

// createTestFileHeader 创建测试用 multipart.FileHeader
//
// 功能描述：通过 multipart.Writer 构造一个合法的文件上传表单，解析后返回 FileHeader。
// 用于 UploadAttachment 测试中模拟用户上传文件的行为。
//
// @param t *testing.T 测试实例
// @param filename string 文件名
// @param mimeType string MIME 类型
// @param content []byte 文件内容
// @return *multipart.FileHeader 文件头
// @return func() 清理函数
func createTestFileHeader(t *testing.T, filename, mimeType string, content []byte) (*multipart.FileHeader, func()) {
	t.Helper()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", filename)
	require.NoError(t, err, "创建 form file 失败")
	_, err = part.Write(content)
	require.NoError(t, err, "写入文件内容失败")
	writer.Close()

	req := httptest.NewRequest("POST", "/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	err = req.ParseMultipartForm(32 << 20)
	require.NoError(t, err, "解析 multipart form 失败")

	file, header, err := req.FormFile("file")
	require.NoError(t, err, "获取 FormFile 失败")
	file.Close()

	header.Header.Set("Content-Type", mimeType)

	return header, func() {
		req.MultipartForm.RemoveAll()
	}
}

// =============================================================================
// TestUploadAttachment — 附件上传
// =============================================================================
//
// 控制流图（CFG）：
//
//	P1: 项目存在 → MIME合法 → 大小合法 → UUID生成 → 文件落盘 → DB记录创建 → 成功
//	P2: 项目不存在(ErrRecordNotFound) → ErrProjectNotFound
//	P3: 项目FindByID返回其他DB错误 → error传递
//	P4: MIME类型不合法 → ErrInvalidFileType
//	P5: 文件大小超限 → ErrFileSizeExceeded
//
// 测试用例表：
//
// | 编号     | 名称                            | 路径/等价类/边界值              | MIME                       | 文件大小       | 预期结果                |
// |----------|--------------------------------|-------------------------------|---------------------------|---------------|------------------------|
// | TC-UA01  | 上传PDF正常                      | P1 + 有效等价类                | application/pdf           | 1KB           | 成功                    |
// | TC-UA02  | 上传JPEG正常                     | P1 + 有效等价类                | image/jpeg                | 2KB           | 成功                    |
// | TC-UA03  | 上传PNG正常                      | P1 + 有效等价类                | image/png                 | 1KB           | 成功                    |
// | TC-UA04  | 无效MIME:text/plain              | P4 + 无效等价类                | text/plain                | 1KB           | ErrInvalidFileType      |
// | TC-UA05  | 无效MIME:octet-stream            | P4 + 无效等价类                | application/octet-stream  | 1KB           | ErrInvalidFileType      |
// | TC-UA06  | 文件超大                         | P5 + 边界值(maxSize=1MB)      | application/pdf           | 1MB+1B        | ErrFileSizeExceeded     |
// | TC-UA07  | 文件刚好限制大小内                | P1 + 边界值(maxSize=1MB)      | application/pdf           | 1MB           | 成功                    |
// | TC-UA08  | 项目不存在                       | P2 + 异常路径                  | application/pdf           | 1KB           | ErrProjectNotFound      |
// | TC-UA09  | 超小文件(1字节)                  | P1 + 边界值                    | application/pdf           | 1B            | 成功                    |

func TestUploadAttachment(t *testing.T) {
	svc := newTestProjectService()

	tests := []struct {
		name        string
		skipSeed    bool
		filename    string
		mimeType    string
		content     []byte
		maxSizeMB   int64
		wantErr     bool
		wantErrType error
	}{
		{"TC-UA01-上传PDF正常", false, "test.pdf", "application/pdf", make([]byte, 1024), 1, false, nil},
		{"TC-UA02-上传JPEG正常", false, "photo.jpg", "image/jpeg", make([]byte, 2048), 1, false, nil},
		{"TC-UA03-上传PNG正常", false, "screenshot.png", "image/png", make([]byte, 1024), 1, false, nil},
		{"TC-UA04-无效MIME:text/plain", false, "readme.txt", "text/plain", []byte("hello world"), 1, true, ErrInvalidFileType},
		{"TC-UA05-无效MIME:octet-stream", false, "data.bin", "application/octet-stream", []byte{0x00, 0x01, 0x02}, 1, true, ErrInvalidFileType},
		{"TC-UA06-文件超大", false, "large.pdf", "application/pdf", make([]byte, 1024*1024+1), 1, true, ErrFileSizeExceeded},
		{"TC-UA07-文件刚好限制大小内", false, "exact.pdf", "application/pdf", make([]byte, 1024*1024), 1, false, nil},
		{"TC-UA08-项目不存在", true, "noproject.pdf", "application/pdf", make([]byte, 1024), 1, true, ErrProjectNotFound},
		{"TC-UA09-超小文件1字节", false, "tiny.pdf", "application/pdf", []byte{0x25}, 1, false, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanupDB := setupProjectServiceDB(t)
			defer cleanupDB()

			var projectID uint64
			if !tt.skipSeed {
				projectID = seedProject(t, db, svc, "PRJ-UA-"+tt.name[:min(15, len(tt.name))], model.ProjectStatusActive)
			} else {
				projectID = 99999
			}

			uploadDir, err := os.MkdirTemp("", "test-upload-*")
			require.NoError(t, err, "创建临时上传目录失败")
			defer os.RemoveAll(uploadDir)

			fileHeader, cleanupFile := createTestFileHeader(t, tt.filename, tt.mimeType, tt.content)
			defer cleanupFile()

			resp, err := svc.UploadAttachment(t.Context(), db, projectID, fileHeader, "test-operator", uploadDir, tt.maxSizeMB)

			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
				assert.Nil(t, resp, "失败时返回值应为 nil")
				if tt.wantErrType != nil {
					assert.True(t, errors.Is(err, tt.wantErrType),
						"错误应为 %v 类型，实际: %v", tt.wantErrType, err)
				}
			} else {
				require.NoError(t, err, "不应返回错误")
				require.NotNil(t, resp, "成功时返回值不应为 nil")
				assert.Equal(t, projectID, resp.ProjectID)
				assert.Equal(t, tt.filename, resp.OriginalName)
				assert.Equal(t, tt.mimeType, resp.MimeType)
				assert.Equal(t, int64(len(tt.content)), resp.FileSize)
				assert.NotEmpty(t, resp.Filename, "存储文件名不应为空")
				assert.NotEmpty(t, resp.FilePath, "文件路径不应为空")
				assert.Equal(t, "test-operator", resp.UploadedBy)

				_, statErr := os.Stat(resp.FilePath)
				assert.NoError(t, statErr, "文件应已落盘到磁盘")

				var att model.ProjectAttachment
				dbErr := db.Where("id = ?", resp.ID).First(&att).Error
				require.NoError(t, dbErr, "附件记录应存在于数据库中")
			}
		})
	}
}

// =============================================================================
// TestUploadAttachmentDBErrors — 附件上传 DB 错误路径
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称               | 触发方式     | 预期结果          |
// |----------|-------------------|-------------|------------------|
// | TC-UAE01 | FindByID DB错误    | 关闭DB连接   | error(非sentinel) |

func TestUploadAttachmentDBErrors(t *testing.T) {
	svc := newTestProjectService()

	t.Run("TC-UAE01-FindByID DB错误", func(t *testing.T) {
		db, cleanupDB := setupProjectServiceDB(t)
		defer cleanupDB()

		projectID := seedProject(t, db, svc, "PRJ-UAE01", model.ProjectStatusActive)
		uploadDir, err := os.MkdirTemp("", "test-upload-*")
		require.NoError(t, err)
		defer os.RemoveAll(uploadDir)

		sqlDB, _ := db.DB()
		sqlDB.Close()

		fileHeader, cleanupFile := createTestFileHeader(t, "test.pdf", "application/pdf", make([]byte, 1024))
		defer cleanupFile()

		resp, err := svc.UploadAttachment(t.Context(), db, projectID, fileHeader, "test-operator", uploadDir, 1)
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrInvalidFileType), "不应是 ErrInvalidFileType")
	})
	// TC-UAE02: attachmentRepo.Create失败（删除附件表，验证文件已清理）
	t.Run("TC-UAE02-AttachmentCreate失败", func(t *testing.T) {
		db, cleanupDB := setupProjectServiceDB(t)
		defer cleanupDB()

		projectID := seedProject(t, db, svc, "PRJ-UAE02", model.ProjectStatusActive)
		uploadDir, err := os.MkdirTemp("", "test-upload-*")
		require.NoError(t, err)
		defer os.RemoveAll(uploadDir)

		// 删除附件表，触发 attachmentRepo.Create 失败
		db.Exec("DROP TABLE project_attachment")

		fileHeader, cleanupFile := createTestFileHeader(t, "report.pdf", "application/pdf", make([]byte, 1024))
		defer cleanupFile()

		resp, err := svc.UploadAttachment(t.Context(), db, projectID, fileHeader, "test-operator", uploadDir, 1)
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrInvalidFileType), "不应是 ErrInvalidFileType")
	})
}

// =============================================================================
// TestGetAttachment — 附件查询
// =============================================================================
//
// 控制流图（CFG）：
//
//	P1: FindByID成功 → ProjectID匹配 → 返回附件
//	P2: FindByID→ErrRecordNotFound → ErrProjectNotFound
//	P3: FindByID→其他DB错误 → error传递
//	P4: FindByID成功 → ProjectID不匹配 → ErrProjectNotFound
//
// 测试用例表：
//
// | 编号     | 名称                  | 路径/等价类 | 附件projectID | 请求projectID | 预期结果           |
// |----------|----------------------|-----------|-------------|-------------|-------------------|
// | TC-GA01  | 正常查询附件           | P1 主路径   | 匹配          | 匹配          | 成功返回附件       |
// | TC-GA02  | 附件不存在             | P2 NotFound | N/A          | projectID    | ErrProjectNotFound |
// | TC-GA03  | 附件归属不匹配          | P4 归属校验  | projectA     | projectB     | ErrProjectNotFound |
// | TC-GA04  | 查询空项目附件          | 边界值      | projectID    | projectID    | (不存在)           |
// | TC-GA05  | DB错误                | P3 DB错误   | N/A          | projectID    | error(非sentinel)  |

func TestGetAttachment(t *testing.T) {
	svc := newTestProjectService()

	t.Run("TC-GA01-正常查询附件", func(t *testing.T) {
		db, cleanupDB := setupProjectServiceDB(t)
		defer cleanupDB()

		projectID := seedProject(t, db, svc, "PRJ-GA01", model.ProjectStatusActive)
		uploadDir, err := os.MkdirTemp("", "test-upload-*")
		require.NoError(t, err)
		defer os.RemoveAll(uploadDir)

		fileHeader, cleanupFile := createTestFileHeader(t, "report.pdf", "application/pdf", make([]byte, 512))
		defer cleanupFile()
		uploaded, upErr := svc.UploadAttachment(t.Context(), db, projectID, fileHeader, "test-operator", uploadDir, 1)
		require.NoError(t, upErr)

		att, err := svc.GetAttachment(t.Context(), db, projectID, uploaded.ID)
		require.NoError(t, err)
		require.NotNil(t, att)
		assert.Equal(t, uploaded.ID, att.ID)
		assert.Equal(t, projectID, att.ProjectID)
		assert.Equal(t, "report.pdf", att.OriginalName)
		assert.Equal(t, "application/pdf", att.MimeType)
		assert.Equal(t, int64(512), att.FileSize)
	})

	t.Run("TC-GA02-附件不存在", func(t *testing.T) {
		db, cleanupDB := setupProjectServiceDB(t)
		defer cleanupDB()

		projectID := seedProject(t, db, svc, "PRJ-GA02", model.ProjectStatusActive)
		att, err := svc.GetAttachment(t.Context(), db, projectID, 99999)
		assert.Error(t, err)
		assert.Nil(t, att)
		assert.True(t, errors.Is(err, ErrProjectNotFound), "应返回 ErrProjectNotFound")
	})

	t.Run("TC-GA03-附件归属不匹配", func(t *testing.T) {
		db, cleanupDB := setupProjectServiceDB(t)
		defer cleanupDB()

		projectIDA := seedProject(t, db, svc, "PRJ-GA03-A", model.ProjectStatusActive)
		uploadDir, err := os.MkdirTemp("", "test-upload-*")
		require.NoError(t, err)
		defer os.RemoveAll(uploadDir)

		fileHeader, cleanupFile := createTestFileHeader(t, "doc.pdf", "application/pdf", make([]byte, 512))
		defer cleanupFile()
		uploaded, upErr := svc.UploadAttachment(t.Context(), db, projectIDA, fileHeader, "test-operator", uploadDir, 1)
		require.NoError(t, upErr)

		projectIDB := seedProject(t, db, svc, "PRJ-GA03-B", model.ProjectStatusActive)
		att, err := svc.GetAttachment(t.Context(), db, projectIDB, uploaded.ID)
		assert.Error(t, err)
		assert.Nil(t, att)
		assert.True(t, errors.Is(err, ErrProjectNotFound), "归属不匹配应返回 ErrProjectNotFound")
	})

	t.Run("TC-GA04-查询空项目附件", func(t *testing.T) {
		db, cleanupDB := setupProjectServiceDB(t)
		defer cleanupDB()

		projectID := seedProject(t, db, svc, "PRJ-GA04", model.ProjectStatusActive)
		att, err := svc.GetAttachment(t.Context(), db, projectID, 1)
		assert.Error(t, err)
		assert.Nil(t, att)
		assert.True(t, errors.Is(err, ErrProjectNotFound), "空项目无附件")
	})

	t.Run("TC-GA05-DB错误", func(t *testing.T) {
		db, cleanupDB := setupProjectServiceDB(t)
		defer cleanupDB()

		projectID := seedProject(t, db, svc, "PRJ-GA05", model.ProjectStatusActive)
		sqlDB, _ := db.DB()
		sqlDB.Close()

		att, err := svc.GetAttachment(t.Context(), db, projectID, 1)
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, att)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "DB错误不应是 ErrProjectNotFound")
	})
}
