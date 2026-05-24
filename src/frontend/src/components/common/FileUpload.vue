<template>
  <el-upload
    ref="uploadRef"
    class="file-upload"
    drag
    :accept="ACCEPTED_EXTENSIONS"
    :limit="MAX_FILE_COUNT"
    :disabled="disabled"
    :action="uploadUrl"
    :headers="uploadHeaders"
    :before-upload="handleBeforeUpload"
    :on-success="handleSuccess"
    :on-error="handleError"
  >
    <el-icon class="file-upload__icon"><UploadFilled /></el-icon>
    <div class="file-upload__text">
      <span>将文件拖到此处或</span>
      <em>点击上传</em>
    </div>
    <template #tip>
      <div class="file-upload__tip">
        支持 PDF、JPG、JPEG、PNG 格式，单文件不超过 50MB，最多上传 {{ MAX_FILE_COUNT }} 个文件
      </div>
    </template>
  </el-upload>
</template>

<script setup lang="ts">
/**
 * FileUpload — 文件上传组件
 *
 * 功能描述：基于 Element Plus el-upload 封装的可复用文件上传组件，
 *          支持拖拽上传、文件类型/大小校验、Token 注入
 * 作者：易研智云团队
 * 使用场景：项目详情页附件上传等需要文件上传的场景
 */
import { ref, computed } from 'vue'
import { ElMessage } from 'element-plus'
import { UploadFilled } from '@element-plus/icons-vue'
import type { UploadInstance, UploadRawFile } from 'element-plus'

/** 允许上传的 MIME 类型 */
const ALLOWED_TYPES = ['application/pdf', 'image/jpeg', 'image/png']
/** 单文件最大大小（50MB） */
const MAX_FILE_SIZE = 50 * 1024 * 1024
/** 最多上传文件数 */
const MAX_FILE_COUNT = 5
/** el-upload accept 属性值 */
const ACCEPTED_EXTENSIONS = '.pdf,.jpg,.jpeg,.png'

/** Props 定义 */
interface FileUploadProps {
  /** 项目主键 ID，用于拼接上传 URL */
  projectId: number
  /** 是否禁用上传 */
  disabled?: boolean
}

const props = withDefaults(defineProps<FileUploadProps>(), {
  disabled: false,
})

/** Emits 定义 */
const emit = defineEmits<{
  /** 上传成功事件，payload 为附件元数据 */
  uploaded: [attachment: Record<string, unknown>]
}>()

/** 上传组件实例引用 */
const uploadRef = ref<UploadInstance>()

/** 动态拼接上传 URL */
const uploadUrl = computed(() => `/api/v1/projects/${props.projectId}/attachment`)

/** 请求头注入 JWT Token（el-upload 不走 Axios 拦截器，需手动注入） */
const uploadHeaders = computed(() => ({
  Authorization: `Bearer ${localStorage.getItem('token') || ''}`,
}))

/**
 * 上传前校验 — 检查文件类型和大小
 *
 * 校验不通过时显示警告并阻止上传（return false）
 * @param rawFile - el-upload 提供的原始文件对象
 * @returns true 通过校验可上传，false 阻止上传
 */
function handleBeforeUpload(rawFile: UploadRawFile): boolean {
  // 校验文件类型
  if (!ALLOWED_TYPES.includes(rawFile.type)) {
    ElMessage.warning('仅支持 PDF、JPG、JPEG、PNG 格式的文件')
    return false
  }

  // 校验文件大小
  if (rawFile.size > MAX_FILE_SIZE) {
    ElMessage.warning('文件大小不能超过 50MB')
    return false
  }

  return true
}

/**
 * 上传成功回调
 * @param response - 服务端返回的附件数据（已由 response 拦截器解包）
 */
function handleSuccess(response: unknown): void {
  const data = response as Record<string, unknown>
  ElMessage.success('文件上传成功')
  emit('uploaded', data)
}

/**
 * 上传失败回调
 * @param error - 上传错误对象
 */
function handleError(error: Error): void {
  // el-upload 的 on-error 可能由网络问题或 HTTP 错误状态码触发，
  // 响应拦截器已处理了 4xx/5xx 并弹出中文错误提示，此处兜底处理纯网络错误
  if (error.message) {
    ElMessage.error(error.message)
  } else {
    ElMessage.error('文件上传失败，请稍后重试')
  }
}
</script>

<style scoped>
.file-upload {
  width: 100%;
}

.file-upload__icon {
  font-size: 42px;
  color: var(--el-color-primary);
}

.file-upload__text {
  margin-top: 8px;
  color: var(--el-text-color-secondary);
  font-size: 14px;
}

.file-upload__text em {
  color: var(--el-color-primary);
  font-style: normal;
}

.file-upload__tip {
  margin-top: 8px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}
</style>
