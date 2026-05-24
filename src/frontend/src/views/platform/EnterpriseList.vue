<template>
  <div class="enterprise-list">
    <h2>企业管理</h2>

    <!-- 搜索筛选栏 -->
    <div class="toolbar">
      <div class="toolbar__left">
        <el-input
          v-model="searchKeyword"
          placeholder="搜索企业名称/税号"
          clearable
          style="width: 280px"
          @keyup.enter="handleSearch"
        >
          <template #prefix>
            <el-icon><Search /></el-icon>
          </template>
        </el-input>
        <el-select v-model="filterStatus" placeholder="全部状态" clearable style="width: 140px" @change="handleSearch">
          <el-option label="全部" value="" />
          <el-option label="活跃" value="active" />
          <el-option label="暂停" value="suspended" />
          <el-option label="归档" value="archived" />
        </el-select>
      </div>
      <div class="toolbar__right">
        <el-button type="primary" :icon="Plus" @click="openOnboardDialog">入驻企业</el-button>
      </div>
    </div>

    <!-- 加载状态 -->
    <template v-if="loading">
      <el-skeleton animated :rows="8" />
    </template>

    <!-- 错误状态 -->
    <template v-else-if="error">
      <el-result status="error" title="数据加载失败" sub-title="无法获取企业列表，请稍后重试">
        <template #extra>
          <el-button type="primary" @click="fetchEnterprises">重试</el-button>
        </template>
      </el-result>
    </template>

    <!-- 空数据 -->
    <template v-else-if="tableData.length === 0">
      <el-empty description="暂无企业数据" />
    </template>

    <!-- 企业表格 -->
    <template v-else>
      <el-table
        :data="tableData"
        stripe
        style="width: 100%"
        @row-click="handleRowClick"
      >
        <el-table-column prop="name" label="企业名称" min-width="160" />
        <el-table-column prop="taxId" label="税号" min-width="150" />
        <el-table-column prop="industry" label="行业" min-width="120" />
        <el-table-column prop="status" label="状态" width="100">
          <template #default="{ row }">
            <el-tag
              :type="statusTagType(row.status)"
              size="small"
            >
              {{ statusLabel(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="createdAt" label="创建时间" width="180" />
        <el-table-column label="操作" width="100" fixed="right">
          <template #default="{ row }">
            <el-button type="primary" link @click.stop="goToDetail(row)">详情</el-button>
          </template>
        </el-table-column>
      </el-table>

      <!-- 分页 -->
      <div class="pagination-wrapper">
        <el-pagination
          v-model:current-page="pagination.page"
          v-model:page-size="pagination.pageSize"
          :page-sizes="[10, 20, 50]"
          :total="pagination.total"
          layout="total, sizes, prev, pager, next"
          @size-change="handlePageSizeChange"
          @current-change="handlePageChange"
        />
      </div>
    </template>

    <!-- 入驻企业弹窗 -->
    <el-dialog
      v-model="onboardDialogVisible"
      title="入驻企业"
      width="520px"
      :close-on-click-modal="false"
      @closed="resetOnboardForm"
    >
      <el-form
        ref="onboardFormRef"
        :model="onboardForm"
        :rules="onboardRules"
        label-width="100px"
      >
        <el-form-item label="企业名称" prop="name">
          <el-input v-model="onboardForm.name" maxlength="200" placeholder="请输入企业名称" />
        </el-form-item>
        <el-form-item label="税号" prop="taxId">
          <el-input v-model="onboardForm.taxId" maxlength="50" placeholder="请输入税号" />
        </el-form-item>
        <el-form-item label="行业" prop="industry">
          <el-input v-model="onboardForm.industry" maxlength="50" placeholder="请输入行业" />
        </el-form-item>
        <el-form-item label="到期时间">
          <el-date-picker
            v-model="onboardForm.expiredAt"
            type="datetime"
            placeholder="选择到期时间（可选）"
            style="width: 100%"
            value-format="YYYY-MM-DD HH:mm:ss"
            :disabled-date="disabledExpiredDate"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="onboardDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="onboardSubmitting" @click="handleOnboardSubmit">确认入驻</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
/**
 * 企业管理 — 列表页
 *
 * 功能描述：按条件分页查询企业列表，支持关键词搜索与状态下拉筛选；
 *          提供"入驻企业"弹窗，填写企业信息后创建新企业并展示管理员凭证
 * 作者：易研智云团队
 * 使用场景：platform 级管理员浏览、搜索、入驻企业
 */
import { ref, reactive, onMounted, h } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { Plus, Search } from '@element-plus/icons-vue'
import {
  GetEnterprises,
  CreateEnterprise,
  type Enterprise,
  type OnboardResponse,
} from '@/api/platform'

const router = useRouter()

// ========== 列表数据 ==========

/** 表格数据源 */
const tableData = ref<Enterprise[]>([])
/** 加载状态 */
const loading = ref(true)
/** 错误状态 */
const error = ref(false)

// ========== 搜索筛选 ==========

/** 搜索关键词 */
const searchKeyword = ref('')
/** 状态下拉值 */
const filterStatus = ref('')

/** 分页参数 */
const pagination = reactive({
  page: 1,
  pageSize: 20,
  total: 0,
})

// ========== 入驻弹窗 ==========

/** 弹窗是否可见 */
const onboardDialogVisible = ref(false)
/** 提交中 */
const onboardSubmitting = ref(false)
/** 表单引用 */
const onboardFormRef = ref<FormInstance>()
/** 入驻表单数据 */
const onboardForm = reactive({
  name: '',
  taxId: '',
  industry: '',
  expiredAt: '' as string | undefined,
})

/** 入驻表单校验规则 */
const onboardRules: FormRules = {
  name: [{ required: true, message: '请输入企业名称', trigger: 'blur' }],
  taxId: [{ required: true, message: '请输入税号', trigger: 'blur' }],
  industry: [{ required: true, message: '请输入行业', trigger: 'blur' }],
  expiredAt: [
    {
      /**
       * 自定义校验到期时间
       *
       * 补充 disabled-date 无法阻止的"今天已过时刻"场景，
       * 如当前 15:00 时用户选择今天 10:00，前端直接拦掉避免后端回 400
       */
      validator: (_rule, value, callback) => {
        if (value && new Date(value).getTime() < Date.now()) {
          callback(new Error('到期时间不能早于当前时间'))
        } else {
          callback()
        }
      },
      trigger: 'change',
    },
  ],
}

/**
 * 禁止选择过去日期的到期时间
 *
 * 与当天零点比较，确保今天及之后的日期可选，避免凌晨边界窗口 bug
 * @param time - DatePicker 渲染的日期对象
 * @returns true 表示禁用该日期
 */
function disabledExpiredDate(time: Date): boolean {
  const today = new Date()
  today.setHours(0, 0, 0, 0)
  return time.getTime() < today.getTime()
}

// ========== 辅助函数 ==========

/** 状态 → el-tag type 映射 */
function statusTagType(status: string): 'success' | 'warning' | 'info' | 'danger' {
  const map: Record<string, 'success' | 'warning' | 'info' | 'danger'> = {
    active: 'success',
    suspended: 'warning',
    archived: 'info',
  }
  return map[status] || 'info'
}

/** 状态 → 中文标签 */
function statusLabel(status: string): string {
  const map: Record<string, string> = {
    active: '活跃',
    suspended: '暂停',
    archived: '归档',
  }
  return map[status] || status
}

// ========== 列表操作 ==========

/** 获取企业列表 */
async function fetchEnterprises(): Promise<void> {
  loading.value = true
  error.value = false
  try {
    const res = await GetEnterprises({
      page: pagination.page,
      page_size: pagination.pageSize,
      status: filterStatus.value || undefined,
      keyword: searchKeyword.value || undefined,
    })
    tableData.value = res.list || []
    pagination.total = res.total
  } catch {
    error.value = true
  } finally {
    loading.value = false
  }
}

/** 搜索（关键词 + 状态筛选，重置到第一页） */
function handleSearch(): void {
  pagination.page = 1
  fetchEnterprises()
}

/** 页码变更 */
function handlePageChange(page: number): void {
  pagination.page = page
  fetchEnterprises()
}

/** 每页条数变更 */
function handlePageSizeChange(size: number): void {
  pagination.pageSize = size
  pagination.page = 1
  fetchEnterprises()
}

/** 行点击 → 跳转详情 */
function handleRowClick(row: Enterprise): void {
  router.push({ name: 'EnterpriseDetail', params: { id: row.enterpriseId } })
}

/** 详情按钮点击 */
function goToDetail(row: Enterprise): void {
  router.push({ name: 'EnterpriseDetail', params: { id: row.enterpriseId } })
}

// ========== 入驻弹窗操作 ==========

/** 打开入驻弹窗 */
function openOnboardDialog(): void {
  onboardDialogVisible.value = true
}

/** 重置入驻表单 */
function resetOnboardForm(): void {
  onboardForm.name = ''
  onboardForm.taxId = ''
  onboardForm.industry = ''
  onboardForm.expiredAt = undefined
  onboardFormRef.value?.resetFields()
}

/** 提交入驻 */
async function handleOnboardSubmit(): Promise<void> {
  if (!onboardFormRef.value) return
  const valid = await onboardFormRef.value.validate().catch(() => false)
  if (!valid) return

  onboardSubmitting.value = true
  try {
    const data: OnboardResponse = await CreateEnterprise({
      name: onboardForm.name,
      taxId: onboardForm.taxId,
      industry: onboardForm.industry,
      expiredAt: onboardForm.expiredAt || undefined,
    })

    // 展示管理员凭证（使用 VNode 避免 dangerouslyUseHTMLString XSS 风险）
    await ElMessageBox.alert(
      h('div', { style: 'line-height: 1.8;' }, [
        h('p', [h('strong', '企业ID：'), data.enterpriseId]),
        h('p', [h('strong', '管理员账号：'), data.adminAccount]),
        h('p', [h('strong', '管理员密码：'), data.adminPassword]),
      ]),
      '入驻成功 — 管理员凭证',
      {
        type: 'warning',
        confirmButtonText: '我已记录',
      }
    )

    onboardDialogVisible.value = false
    // 刷新列表，回到第一页查看新入驻企业
    pagination.page = 1
    fetchEnterprises()
  } catch {
    // 错误已在拦截器中统一提示
  } finally {
    onboardSubmitting.value = false
  }
}

onMounted(() => {
  fetchEnterprises()
})
</script>

<style scoped>
.enterprise-list {
  padding: 20px;
}

.enterprise-list h2 {
  margin: 0 0 20px 0;
  font-size: 20px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
  flex-wrap: wrap;
  gap: 12px;
}

.toolbar__left {
  display: flex;
  align-items: center;
  gap: 12px;
}

.pagination-wrapper {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}
</style>
