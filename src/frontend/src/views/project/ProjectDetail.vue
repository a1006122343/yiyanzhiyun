<template>
  <div class="project-detail">
    <!-- 顶部导航 -->
    <div class="detail-header">
      <el-button :icon="ArrowLeft" @click="goBack">返回项目列表</el-button>
      <h2>项目详情</h2>
      <div class="detail-header__actions">
        <el-button
          v-if="project?.status === 'active'"
          type="primary"
          :icon="Edit"
          @click="openEditDialog"
        >
          编辑项目
        </el-button>
      </div>
    </div>

    <!-- 加载状态 -->
    <template v-if="loading">
      <el-skeleton animated :rows="12" />
    </template>

    <!-- 404 状态：项目不存在 -->
    <template v-else-if="notFound">
      <el-result status="404" title="项目不存在" sub-title="该项目可能已被删除或项目 ID 无效">
        <template #extra>
          <el-button type="primary" @click="goBack">返回项目列表</el-button>
        </template>
      </el-result>
    </template>

    <!-- 其他错误状态 -->
    <template v-else-if="error">
      <el-result status="error" title="数据加载失败" sub-title="无法获取项目详情，请稍后重试">
        <template #extra>
          <el-button @click="goBack">返回列表</el-button>
          <el-button type="primary" @click="fetchProject">重试</el-button>
        </template>
      </el-result>
    </template>

    <!-- 正常状态 -->
    <template v-else-if="project">
      <!-- 基本信息卡片 -->
      <el-card class="info-card" shadow="never">
        <template #header>
          <span class="card-title">基本信息</span>
        </template>
        <el-descriptions :column="2" border>
          <el-descriptions-item label="项目编号">{{ project.projectCode }}</el-descriptions-item>
          <el-descriptions-item label="项目名称">{{ project.name }}</el-descriptions-item>
          <el-descriptions-item label="项目类型">{{ typeLabel(project.type) }}</el-descriptions-item>
          <el-descriptions-item label="项目状态">
            <el-tag :type="statusTagType(project.status)" size="small">
              {{ statusLabel(project.status) }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="开始日期">{{ project.startDate || '—' }}</el-descriptions-item>
          <el-descriptions-item label="结束日期">{{ project.endDate || '—' }}</el-descriptions-item>
          <el-descriptions-item label="预算总额">{{ formatMoney(project.totalBudget) }}</el-descriptions-item>
          <el-descriptions-item label="已用预算">{{ formatMoney(project.usedBudget) }}</el-descriptions-item>
          <el-descriptions-item label="创建时间" :span="2">{{ project.createdAt || '—' }}</el-descriptions-item>
        </el-descriptions>
      </el-card>

      <!-- 预算明细卡片 -->
      <el-card class="info-card" shadow="never">
        <template #header>
          <span class="card-title">预算明细</span>
        </template>
        <el-table :data="project.budgetItems" stripe style="width: 100%">
          <el-table-column prop="category" label="科目名称" min-width="140">
            <template #default="{ row }">
              {{ budgetCategoryLabel(row.category) }}
            </template>
          </el-table-column>
          <el-table-column prop="amount" label="金额" width="160">
            <template #default="{ row }">
              {{ formatMoney(row.amount) }}
            </template>
          </el-table-column>
          <el-table-column prop="basis" label="测算依据" min-width="200">
            <template #default="{ row }">
              {{ row.basis || '—' }}
            </template>
          </el-table-column>
        </el-table>
        <div class="budget-total-row">
          <span class="budget-total-row__label">合计：</span>
          <span class="budget-total-row__value">{{ formatMoney(project.budgetItems.reduce((sum, item) => sum + item.amount, 0)) }}</span>
        </div>
      </el-card>

      <!-- 状态管理卡片 -->
      <el-card class="info-card" shadow="never">
        <template #header>
          <span class="card-title">状态操作</span>
        </template>
        <div class="status-manage">
          <div class="status-manage__current">
            <span class="status-manage__label">当前状态：</span>
            <el-tag :type="statusTagType(project.status)" size="default">
              {{ statusLabel(project.status) }}
            </el-tag>
          </div>

          <div class="status-manage__actions">
            <!-- pending_approval：等待审批 -->
            <template v-if="project.status === 'pending_approval'">
              <el-text type="info" size="small">等待审批</el-text>
            </template>

            <!-- active：可暂停 / 申请结项 -->
            <template v-else-if="project.status === 'active'">
              <el-button type="warning" :loading="statusChanging" @click="handleSuspend">暂停项目</el-button>
              <el-button type="primary" :loading="statusChanging" @click="handleComplete">申请结项</el-button>
            </template>

            <!-- suspended：可恢复 -->
            <template v-else-if="project.status === 'suspended'">
              <el-button type="success" :loading="statusChanging" @click="handleResume">恢复项目</el-button>
            </template>

            <!-- pending_acceptance：可验收通过 -->
            <template v-else-if="project.status === 'pending_acceptance'">
              <el-button type="success" :loading="statusChanging" @click="handleAccept">验收通过</el-button>
            </template>

            <!-- completed：终态 -->
            <template v-else-if="project.status === 'completed'">
              <el-text type="success" size="small">项目已完成</el-text>
            </template>
          </div>
        </div>
      </el-card>

      <!-- 附件卡片 -->
      <el-card class="info-card" shadow="never">
        <template #header>
          <span class="card-title">项目附件</span>
        </template>
        <div class="attachment-section">
          <!-- 附件列表 -->
          <div v-if="project.attachments && project.attachments.length > 0" class="attachment-list">
            <div
              v-for="att in project.attachments"
              :key="att.id"
              class="attachment-item"
            >
              <el-icon class="attachment-item__icon"><Document /></el-icon>
              <span class="attachment-item__name">{{ att.originalName }}</span>
              <span class="attachment-item__size">{{ formatFileSize(att.fileSize) }}</span>
              <span class="attachment-item__time">{{ att.createdAt }}</span>
              <el-button
                v-if="isPreviewable(att.mimeType)"
                type="primary"
                link
                size="small"
                @click="previewAttachment(att)"
              >
                预览
              </el-button>
            </div>
          </div>
          <el-empty v-else description="暂无附件" :image-size="60" />

          <!-- 上传区域（仅活跃状态可上传） -->
          <div v-if="project.status === 'active'" class="attachment-upload">
            <FileUpload
              :project-id="project.projectId"
              :disabled="false"
              @uploaded="onAttachmentUploaded"
            />
          </div>
        </div>
      </el-card>
    </template>

    <!-- 编辑项目弹窗 -->
    <el-dialog
      v-model="editDialogVisible"
      title="编辑项目"
      width="700px"
      :close-on-click-modal="false"
      @closed="resetEditForm"
    >
      <el-form
        ref="editFormRef"
        :model="editForm"
        :rules="editRules"
        label-width="120px"
      >
        <el-form-item label="项目编号">
          <el-input v-model="editForm.projectCode" disabled />
        </el-form-item>
        <el-form-item label="项目名称" prop="name">
          <el-input v-model="editForm.name" maxlength="200" placeholder="请输入项目名称" />
        </el-form-item>
        <el-form-item label="项目类型" prop="type">
          <el-select v-model="editForm.type" placeholder="请选择项目类型" style="width: 100%">
            <el-option label="自主研发" value="self_developed" />
            <el-option label="委托研发" value="commissioned" />
            <el-option label="合作研发" value="cooperative" />
          </el-select>
        </el-form-item>
        <el-form-item label="开始日期" prop="startDate">
          <el-date-picker
            v-model="editForm.startDate"
            type="date"
            placeholder="选择开始日期"
            style="width: 100%"
            value-format="YYYY-MM-DD"
          />
        </el-form-item>
        <el-form-item label="结束日期" prop="endDate">
          <el-date-picker
            v-model="editForm.endDate"
            type="date"
            placeholder="选择结束日期"
            style="width: 100%"
            value-format="YYYY-MM-DD"
          />
        </el-form-item>
        <el-divider content-position="left">预算科目</el-divider>
        <div class="budget-form-header">
          <span class="budget-form-header__name">科目名称</span>
          <span class="budget-form-header__amount">金额（元）</span>
          <span class="budget-form-header__basis">测算依据</span>
        </div>
        <div
          v-for="item in editForm.budgetItems"
          :key="item.category"
          class="budget-form-row"
        >
          <span class="budget-item-name">{{ item.categoryLabel }}</span>
          <el-input-number
            v-model="item.amount"
            :min="0"
            :precision="2"
            :controls="true"
            style="width: 160px"
          />
          <el-input
            v-model="item.basis"
            placeholder="测算依据（可选）"
            maxlength="500"
            style="flex: 1"
          />
        </div>
      </el-form>
      <template #footer>
        <el-button @click="editDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="editSubmitting" @click="handleEditSubmit">保存修改</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
/**
 * 项目详情页
 *
 * 功能描述：展示项目基本信息（编号、名称、类型、状态、日期、预算）、预算科目明细表、状态操作区
 *          （暂停/恢复/结项/验收），以及附件上传与管理；提供"编辑项目"入口
 * 作者：易研智云团队
 * 使用场景：租户用户从项目列表点击"详情"进入
 */
import { ref, reactive, onMounted, computed } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { ArrowLeft, Edit, Document } from '@element-plus/icons-vue'
import {
  GetProject,
  SuspendProject,
  ResumeProject,
  CompleteProject,
  AcceptProject,
  UpdateProject,
  type ProjectDetail,
  type BudgetItem,
  type ProjectAttachment,
} from '@/api/project'
import { BUDGET_CATEGORY_MAP, BUDGET_CATEGORY_ORDER } from '@/constants/project'
import FileUpload from '@/components/common/FileUpload.vue'

// ========== 常量 ==========

const router = useRouter()
const route = useRoute()

/** 项目详情数据 */
const project = ref<ProjectDetail | null>(null)
/** 加载状态 */
const loading = ref(true)
/** 错误状态 */
const error = ref(false)
/** 404 状态 */
const notFound = ref(false)
/** 状态变更提交中 */
const statusChanging = ref(false)

/** 项目 ID（从路由参数获取） */
const projectId = computed(() => Number(route.params.project_id))

// ========== 编辑弹窗 ==========

/** 弹窗是否可见 */
const editDialogVisible = ref(false)
/** 提交中 */
const editSubmitting = ref(false)
/** 表单引用 */
const editFormRef = ref<FormInstance>()

/** 编辑预算项（带中文标签，用于表单展示） */
interface EditBudgetItem {
  category: string
  categoryLabel: string
  amount: number
  basis: string
}

/** 编辑表单数据 */
const editForm = reactive({
  projectCode: '',
  name: '',
  type: '',
  startDate: '',
  endDate: '',
  budgetItems: [] as EditBudgetItem[],
})

/**
 * endDate 必须 > startDate 的自定义校验器
 * @param _rule - 校验规则
 * @param value - 当前 endDate 值
 * @param callback - 回调函数
 */
const validateEditEndDate = (_rule: unknown, value: string, callback: (error?: Error) => void) => {
  if (!value || !editForm.startDate) {
    callback()
    return
  }
  if (value <= editForm.startDate) {
    callback(new Error('结束日期必须晚于开始日期'))
  } else {
    callback()
  }
}

/** 编辑表单校验规则 */
const editRules: FormRules = {
  name: [{ required: true, message: '请输入项目名称', trigger: 'blur' }],
  type: [{ required: true, message: '请选择项目类型', trigger: 'change' }],
  startDate: [{ required: true, message: '请选择开始日期', trigger: 'change' }],
  endDate: [
    { required: true, message: '请选择结束日期', trigger: 'change' },
    { validator: validateEditEndDate, trigger: 'change' },
  ],
}

// ========== 辅助函数 ==========

/** 金额格式化（千分位 + 两位小数 + ￥符号） */
function formatMoney(value: number): string {
  return '￥' + value.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

/** 文件大小格式化 */
function formatFileSize(bytes: number): string {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
}

/** 判断文件 MIME 类型是否可预览（PDF / 图片） */
function isPreviewable(mimeType: string): boolean {
  return mimeType === 'application/pdf' || mimeType.startsWith('image/')
}

/** 预算科目编码 → 中文名称 */
function budgetCategoryLabel(category: string): string {
  return BUDGET_CATEGORY_MAP[category] || category
}

/** 状态 → el-tag type 映射 */
function statusTagType(status: string): 'success' | 'warning' | 'info' | '' {
  const map: Record<string, 'success' | 'warning' | 'info' | ''> = {
    pending_approval: '',
    active: 'success',
    suspended: 'warning',
    pending_acceptance: 'info',
    completed: 'info',
  }
  return map[status] || ''
}

/** 状态 → 中文标签 */
function statusLabel(status: string): string {
  const map: Record<string, string> = {
    pending_approval: '待审批',
    active: '活跃',
    suspended: '暂停',
    pending_acceptance: '待验收',
    completed: '已完成',
  }
  return map[status] || status
}

/** 类型 → 中文标签 */
function typeLabel(type: string): string {
  const map: Record<string, string> = {
    self_developed: '自主研发',
    commissioned: '委托研发',
    cooperative: '合作研发',
  }
  return map[type] || type
}

// ========== 数据获取 ==========

/** 获取项目详情 */
async function fetchProject(): Promise<void> {
  const id = projectId.value
  if (!id) {
    notFound.value = true
    loading.value = false
    return
  }

  loading.value = true
  error.value = false
  notFound.value = false
  try {
    project.value = await GetProject(id)
  } catch (err: unknown) {
    const apiErr = err as { code?: number }
    if (apiErr.code === 404) {
      notFound.value = true
    } else {
      error.value = true
    }
  } finally {
    loading.value = false
  }
}

// ========== 导航 ==========

/** 返回项目列表 */
function goBack(): void {
  router.push({ name: 'ProjectList' })
}

// ========== 状态操作 ==========

/** 暂停项目 */
async function handleSuspend(): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `确定要暂停项目「${project.value?.name}」吗？`,
      '暂停确认',
      { confirmButtonText: '确认暂停', cancelButtonText: '取消', type: 'warning' }
    )
  } catch {
    return
  }

  statusChanging.value = true
  try {
    await SuspendProject(projectId.value)
    ElMessage.success('项目已暂停')
    await fetchProject()
  } catch {
    // 错误已在拦截器中统一提示
  } finally {
    statusChanging.value = false
  }
}

/** 恢复项目 */
async function handleResume(): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `确定要恢复项目「${project.value?.name}」吗？`,
      '恢复确认',
      { confirmButtonText: '确认恢复', cancelButtonText: '取消', type: 'warning' }
    )
  } catch {
    return
  }

  statusChanging.value = true
  try {
    await ResumeProject(projectId.value)
    ElMessage.success('项目已恢复')
    await fetchProject()
  } catch {
    // 错误已在拦截器中统一提示
  } finally {
    statusChanging.value = false
  }
}

/** 申请结项 */
async function handleComplete(): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `确定要申请项目「${project.value?.name}」结项吗？提交后将等待验收。`,
      '结项确认',
      { confirmButtonText: '确认申请', cancelButtonText: '取消', type: 'warning' }
    )
  } catch {
    return
  }

  statusChanging.value = true
  try {
    await CompleteProject(projectId.value)
    ElMessage.success('已申请结项，等待验收')
    await fetchProject()
  } catch {
    // 错误已在拦截器中统一提示
  } finally {
    statusChanging.value = false
  }
}

/** 验收通过 */
async function handleAccept(): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `确定对项目「${project.value?.name}」验收通过吗？验收后项目将标记为已完成。`,
      '验收确认',
      { confirmButtonText: '确认验收', cancelButtonText: '取消', type: 'warning' }
    )
  } catch {
    return
  }

  statusChanging.value = true
  try {
    await AcceptProject(projectId.value)
    ElMessage.success('项目已验收通过')
    await fetchProject()
  } catch {
    // 错误已在拦截器中统一提示
  } finally {
    statusChanging.value = false
  }
}

// ========== 编辑弹窗操作 ==========

/**
 * 根据项目详情构建编辑表单数据
 *
 * 将项目已存在的预算科目与固定 8 科目顺序合并，确保所有科目在编辑表单中展示
 * @param p - 项目详情对象
 */
function buildEditForm(p: ProjectDetail): void {
  // 为已有预算项建立 category → 明细的映射
  const existingMap = new Map<string, BudgetItem>()
  for (const item of p.budgetItems) {
    existingMap.set(item.category, item)
  }

  editForm.projectCode = p.projectCode
  editForm.name = p.name
  editForm.type = p.type
  editForm.startDate = p.startDate
  editForm.endDate = p.endDate
  editForm.budgetItems = BUDGET_CATEGORY_ORDER.map((cat) => {
    const existing = existingMap.get(cat)
    return {
      category: cat,
      categoryLabel: BUDGET_CATEGORY_MAP[cat],
      amount: existing ? existing.amount : 0,
      basis: existing ? existing.basis : '',
    }
  })
}

/** 打开编辑弹窗 */
function openEditDialog(): void {
  if (!project.value) return
  buildEditForm(project.value)
  editDialogVisible.value = true
}

/** 重置编辑表单 */
function resetEditForm(): void {
  editFormRef.value?.resetFields()
}

/** 提交编辑 */
async function handleEditSubmit(): Promise<void> {
  if (!editFormRef.value || editSubmitting.value) return
  const valid = await editFormRef.value.validate().catch(() => false)
  if (!valid) return

  // 构建只包含变更字段的请求体
  const original = project.value
  if (!original) return

  const data: Record<string, unknown> = {}

  if (editForm.name !== original.name) {
    data.name = editForm.name
  }
  if (editForm.type !== original.type) {
    data.type = editForm.type
  }
  if (editForm.startDate !== original.startDate) {
    data.startDate = editForm.startDate
  }
  if (editForm.endDate !== original.endDate) {
    data.endDate = editForm.endDate
  }

  // 检查预算科目是否有变更
  const originalBudgetMap = new Map<string, BudgetItem>()
  for (const item of original.budgetItems) {
    originalBudgetMap.set(item.category, item)
  }

  const newBudgetItems = editForm.budgetItems
    .filter((item) => item.amount > 0)
    .map((item) => ({
      category: item.category,
      amount: item.amount,
      basis: item.basis,
    }))

  // 判断 budgetItems 是否发生变化
  const originalActive = original.budgetItems.map((i) => ({ category: i.category, amount: i.amount, basis: i.basis }))
  const hasBudgetChange = JSON.stringify(originalActive) !== JSON.stringify(newBudgetItems)
  if (hasBudgetChange) {
    data.budgetItems = newBudgetItems
  }

  if (Object.keys(data).length === 0) {
    ElMessage.info('未检测到任何变更')
    editDialogVisible.value = false
    return
  }

  editSubmitting.value = true
  try {
    await UpdateProject(projectId.value, data)
    ElMessage.success('项目修改成功')
    editDialogVisible.value = false
    await fetchProject()
  } catch {
    // 错误已在拦截器中统一提示
  } finally {
    editSubmitting.value = false
  }
}

// ========== 附件操作 ==========

/** 附件上传成功回调 — 刷新项目详情以获取最新附件列表 */
function onAttachmentUploaded(_attachment: Record<string, unknown>): void {
  fetchProject()
}

/** 预览附件（通过下载 API 获取 Blob 后在新窗口打开） */
async function previewAttachment(att: ProjectAttachment): Promise<void> {
  try {
    const response = await fetch(`/api/v1/projects/${projectId.value}/attachments/${att.id}/download`, {
      headers: { 'Authorization': `Bearer ${localStorage.getItem('token')}` }
    })
    if (!response.ok) {
      ElMessage.error('预览失败')
      return
    }
    const blob = await response.blob()
    const url = URL.createObjectURL(blob)
    window.open(url, '_blank')
  } catch {
    ElMessage.error('预览失败')
  }
}

onMounted(() => {
  fetchProject()
})
</script>

<style scoped>
.project-detail {
  padding: 20px;
}

.detail-header {
  display: flex;
  align-items: center;
  gap: 16px;
  margin-bottom: 20px;
}

.detail-header h2 {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
  color: var(--el-text-color-primary);
  flex: 1;
}

.info-card {
  margin-bottom: 16px;
}

.card-title {
  font-size: 16px;
  font-weight: 600;
}

/* 预算明细合计行 */
.budget-total-row {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  padding: 12px 16px 0;
  font-size: 14px;
}

.budget-total-row__label {
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.budget-total-row__value {
  font-weight: 700;
  color: var(--el-color-primary);
  margin-left: 8px;
}

/* 状态管理 */
.status-manage__current {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 16px;
}

.status-manage__label {
  font-size: 14px;
  color: var(--el-text-color-regular);
}

.status-manage__actions {
  display: flex;
  gap: 12px;
}

/* 附件区域 */
.attachment-section {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.attachment-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.attachment-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 12px;
  background-color: var(--el-fill-color-light);
  border-radius: 4px;
}

.attachment-item__icon {
  font-size: 20px;
  color: var(--el-color-primary);
}

.attachment-item__name {
  flex: 1;
  font-size: 14px;
  color: var(--el-text-color-primary);
}

.attachment-item__size {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  min-width: 60px;
}

.attachment-item__time {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  min-width: 140px;
}

/* 预算科目表单样式 */
.budget-form-header {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 8px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}

.budget-form-header__name {
  width: 120px;
}

.budget-form-header__amount {
  width: 160px;
  text-align: left;
}

.budget-form-header__basis {
  flex: 1;
}

.budget-form-row {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 10px;
}

.budget-item-name {
  width: 120px;
  font-size: 14px;
  color: var(--el-text-color-regular);
}

/* 头部操作按钮区 */
.detail-header__actions {
  display: flex;
  gap: 8px;
}
</style>
