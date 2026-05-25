<template>
  <div class="project-list">
    <h2>项目管理</h2>

    <!-- 搜索筛选栏 -->
    <div class="toolbar">
      <div class="toolbar__left">
        <el-input
          v-model="searchKeyword"
          placeholder="搜索项目编号/名称"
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
          <el-option label="待审批" value="pending_approval" />
          <el-option label="活跃" value="active" />
          <el-option label="暂停" value="suspended" />
          <el-option label="待验收" value="pending_acceptance" />
          <el-option label="已完成" value="completed" />
        </el-select>
        <el-select v-model="filterType" placeholder="全部类型" clearable style="width: 140px" @change="handleSearch">
          <el-option label="全部类型" value="" />
          <el-option label="自主研发" value="self_developed" />
          <el-option label="委托研发" value="commissioned" />
          <el-option label="合作研发" value="cooperative" />
        </el-select>
      </div>
      <div class="toolbar__right">
        <el-button type="primary" :icon="Plus" @click="openCreateDialog">新建项目</el-button>
      </div>
    </div>

    <!-- 加载状态 -->
    <template v-if="loading">
      <el-skeleton animated :rows="8" />
    </template>

    <!-- 错误状态 -->
    <template v-else-if="error">
      <el-result status="error" title="数据加载失败" sub-title="无法获取项目列表，请稍后重试">
        <template #extra>
          <el-button type="primary" @click="fetchProjects">重试</el-button>
        </template>
      </el-result>
    </template>

    <!-- 空数据 -->
    <template v-else-if="tableData.length === 0">
      <el-empty description="暂无项目数据" />
    </template>

    <!-- 项目表格 -->
    <template v-else>
      <el-table
        :data="tableData"
        stripe
        style="width: 100%"
        @row-click="handleRowClick"
      >
        <el-table-column prop="projectCode" label="项目编号" min-width="140" />
        <el-table-column prop="name" label="项目名称" min-width="180" />
        <el-table-column prop="type" label="类型" width="120">
          <template #default="{ row }">
            {{ typeLabel(row.type) }}
          </template>
        </el-table-column>
        <el-table-column prop="budgetTotal" label="预算总额" width="130">
          <template #default="{ row }">
            {{ formatMoney(row.budgetTotal) }}
          </template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="110">
          <template #default="{ row }">
            <el-tag
              :type="statusTagType(row.status)"
              size="small"
            >
              {{ statusLabel(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="startDate" label="开始日期" width="120" />
        <el-table-column prop="endDate" label="结束日期" width="120" />
        <el-table-column label="操作" width="80" fixed="right">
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

    <!-- 新建项目弹窗 -->
    <el-dialog
      v-model="createDialogVisible"
      title="新建项目"
      width="700px"
      :close-on-click-modal="false"
      @closed="resetCreateForm"
    >
      <el-form
        ref="createFormRef"
        :model="createForm"
        :rules="createRules"
        label-width="120px"
      >
        <el-form-item label="项目编号" prop="projectCode">
          <el-input v-model="createForm.projectCode" maxlength="50" placeholder="请输入项目编号" />
        </el-form-item>
        <el-form-item label="项目名称" prop="name">
          <el-input v-model="createForm.name" maxlength="200" placeholder="请输入项目名称" />
        </el-form-item>
        <el-form-item label="项目类型" prop="type">
          <el-select v-model="createForm.type" placeholder="请选择项目类型" style="width: 100%">
            <el-option label="自主研发" value="self_developed" />
            <el-option label="委托研发" value="commissioned" />
            <el-option label="合作研发" value="cooperative" />
          </el-select>
        </el-form-item>
        <el-form-item label="开始日期" prop="startDate">
          <el-date-picker
            v-model="createForm.startDate"
            type="date"
            placeholder="选择开始日期"
            style="width: 100%"
            value-format="YYYY-MM-DD"
          />
        </el-form-item>
        <el-form-item label="结束日期" prop="endDate">
          <el-date-picker
            v-model="createForm.endDate"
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
          v-for="item in createForm.budgetItems"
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
        <el-button @click="createDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="createSubmitting" @click="handleCreateSubmit">确认创建</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
/**
 * 项目管理 — 列表页
 *
 * 功能描述：按条件分页查询项目列表，支持关键词搜索、状态下拉筛选、类型下拉筛选；
 *          提供"新建项目"弹窗，填写项目信息与预算科目后创建新项目
 * 作者：易研智云团队
 * 使用场景：租户用户浏览、搜索、创建项目
 */
import { ref, reactive, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { Plus, Search } from '@element-plus/icons-vue'
import {
  GetProjects,
  CreateProject,
  type ProjectListItem,
} from '@/api/project'
import { BUDGET_CATEGORY_MAP, BUDGET_CATEGORY_ORDER } from '@/constants/project'

const router = useRouter()

// ========== 列表数据 ==========

/** 表格数据源 */
const tableData = ref<ProjectListItem[]>([])
/** 加载状态 */
const loading = ref(true)
/** 错误状态 */
const error = ref(false)

// ========== 搜索筛选 ==========

/** 搜索关键词 */
const searchKeyword = ref('')
/** 状态下拉值 */
const filterStatus = ref('')
/** 类型下拉值 */
const filterType = ref('')

/** 分页参数 */
const pagination = reactive({
  page: 1,
  pageSize: 20,
  total: 0,
})

// ========== 创建弹窗 ==========

/** 弹窗是否可见 */
const createDialogVisible = ref(false)
/** 提交中 */
const createSubmitting = ref(false)
/** 表单引用 */
const createFormRef = ref<FormInstance>()

/** 创建预算项（带中文标签，用于表单展示） */
interface CreateBudgetItem {
  category: string
  categoryLabel: string
  amount: number
  basis: string
}

/** 创建表单数据 */
const createForm = reactive({
  projectCode: '',
  name: '',
  type: '',
  startDate: '',
  endDate: '',
  budgetItems: BUDGET_CATEGORY_ORDER.map((cat): CreateBudgetItem => ({
    category: cat,
    categoryLabel: BUDGET_CATEGORY_MAP[cat],
    amount: 0,
    basis: '',
  })),
})

/**
 * endDate 必须 > startDate 的自定义校验器
 * @param _rule - 校验规则
 * @param value - 当前 endDate 值
 * @param callback - 回调函数，通过时无参数调用，失败时传入 Error
 */
const validateEndDate = (_rule: unknown, value: string, callback: (error?: Error) => void) => {
  if (!value || !createForm.startDate) {
    callback()
    return
  }
  if (value <= createForm.startDate) {
    callback(new Error('结束日期必须晚于开始日期'))
  } else {
    callback()
  }
}

/** 创建表单校验规则 */
const createRules: FormRules = {
  projectCode: [{ required: true, message: '请输入项目编号', trigger: 'blur' }],
  name: [{ required: true, message: '请输入项目名称', trigger: 'blur' }],
  type: [{ required: true, message: '请选择项目类型', trigger: 'change' }],
  startDate: [{ required: true, message: '请选择开始日期', trigger: 'change' }],
  endDate: [
    { required: true, message: '请选择结束日期', trigger: 'change' },
    { validator: validateEndDate, trigger: 'change' },
  ],
}

// ========== 辅助函数 ==========

/** 金额格式化（千分位 + 两位小数 + ￥符号） */
function formatMoney(value: number | undefined): string {
  if (value === undefined || value === null) return '—'
  return '￥' + value.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

/** 状态 → el-tag type 映射 */
function statusTagType(status: string): 'success' | 'warning' | 'info' | '' {
  const map: Record<string, 'success' | 'warning' | 'info' | ''> = {
    pending_approval: 'warning',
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

// ========== 列表操作 ==========

/** 获取项目列表 */
async function fetchProjects(): Promise<void> {
  loading.value = true
  error.value = false
  try {
    const res = await GetProjects({
      page: pagination.page,
      pageSize: pagination.pageSize,
      status: filterStatus.value || undefined,
      type: filterType.value || undefined,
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

/** 搜索（重置到第一页） */
function handleSearch(): void {
  pagination.page = 1
  fetchProjects()
}

/** 页码变更 */
function handlePageChange(page: number): void {
  pagination.page = page
  fetchProjects()
}

/** 每页条数变更 */
function handlePageSizeChange(size: number): void {
  pagination.pageSize = size
  pagination.page = 1
  fetchProjects()
}

/** 行点击 → 跳转详情 */
function handleRowClick(row: ProjectListItem): void {
  router.push({ name: 'ProjectDetail', params: { project_id: row.projectId } })
}

/** 详情按钮点击 */
function goToDetail(row: ProjectListItem): void {
  router.push({ name: 'ProjectDetail', params: { project_id: row.projectId } })
}

// ========== 创建弹窗操作 ==========

/** 打开创建弹窗 */
function openCreateDialog(): void {
  createDialogVisible.value = true
}

/** 重置创建表单（弹窗关闭时调用） */
function resetCreateForm(): void {
  createForm.projectCode = ''
  createForm.name = ''
  createForm.type = ''
  createForm.startDate = ''
  createForm.endDate = ''
  createForm.budgetItems = BUDGET_CATEGORY_ORDER.map((cat) => ({
    category: cat,
    categoryLabel: BUDGET_CATEGORY_MAP[cat],
    amount: 0,
    basis: '',
  }))
  createFormRef.value?.resetFields()
}

/** 提交创建 */
async function handleCreateSubmit(): Promise<void> {
  if (!createFormRef.value || createSubmitting.value) return
  const valid = await createFormRef.value.validate().catch(() => false)
  if (!valid) return

  // 过滤只提交金额 > 0 的预算项
  const activeBudgetItems = createForm.budgetItems
    .filter((item) => item.amount > 0)
    .map((item) => ({
      category: item.category,
      amount: item.amount,
      basis: item.basis,
    }))

  if (activeBudgetItems.length === 0) {
    ElMessage.warning('请至少填写一个科目的预算金额')
    return
  }

  createSubmitting.value = true
  try {
    await CreateProject({
      projectCode: createForm.projectCode,
      name: createForm.name,
      type: createForm.type,
      startDate: createForm.startDate,
      endDate: createForm.endDate,
      budgetItems: activeBudgetItems,
    })
    ElMessage.success('项目创建成功')
    createDialogVisible.value = false
    pagination.page = 1
    fetchProjects()
  } catch {
    // 错误已在拦截器中统一提示
  } finally {
    createSubmitting.value = false
  }
}

onMounted(() => {
  fetchProjects()
})
</script>

<style scoped>
.project-list {
  padding: 20px;
}

.project-list h2 {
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
</style>
