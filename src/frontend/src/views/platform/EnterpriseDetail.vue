<template>
  <div class="enterprise-detail">
    <!-- 顶部导航 -->
    <div class="detail-header">
      <el-button :icon="ArrowLeft" @click="goBack">返回企业列表</el-button>
      <h2>企业详情</h2>
    </div>

    <!-- 加载状态 -->
    <template v-if="loading">
      <el-skeleton animated :rows="12" />
    </template>

    <!-- 404 状态：企业不存在 -->
    <template v-else-if="notFound">
      <el-result status="404" title="企业不存在" sub-title="该企业可能已被删除或企业 ID 无效">
        <template #extra>
          <el-button type="primary" @click="goBack">返回企业列表</el-button>
        </template>
      </el-result>
    </template>

    <!-- 其他错误状态 -->
    <template v-else-if="error">
      <el-result status="error" title="数据加载失败" sub-title="无法获取企业详情，请稍后重试">
        <template #extra>
          <el-button @click="goBack">返回列表</el-button>
          <el-button type="primary" @click="fetchDetail">重试</el-button>
        </template>
      </el-result>
    </template>

    <!-- 正常状态 -->
    <template v-else-if="enterprise">
      <!-- 基本信息卡片 -->
      <el-card class="info-card" shadow="never">
        <template #header>
          <span class="card-title">基本信息</span>
        </template>
        <el-descriptions :column="2" border>
          <el-descriptions-item label="企业名称">{{ enterprise.name }}</el-descriptions-item>
          <el-descriptions-item label="税号">{{ enterprise.taxId }}</el-descriptions-item>
          <el-descriptions-item label="行业">{{ enterprise.industry }}</el-descriptions-item>
          <el-descriptions-item label="状态">
            <el-tag :type="statusTagType(enterprise.status)" size="small">
              {{ statusLabel(enterprise.status) }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="创建时间">{{ enterprise.createdAt }}</el-descriptions-item>
          <el-descriptions-item label="到期时间">{{ enterprise.expiredAt || '—' }}</el-descriptions-item>
        </el-descriptions>
      </el-card>

      <!-- 运营数据卡片 -->
      <el-card class="info-card" shadow="never">
        <template #header>
          <span class="card-title">运营数据</span>
        </template>
        <el-row :gutter="40">
          <el-col :span="8">
            <el-statistic title="活跃用户数" :value="enterprise.activeUsers" />
          </el-col>
          <el-col :span="8">
            <el-statistic title="数据行数" :value="enterprise.dataRows" />
          </el-col>
          <el-col :span="8">
            <el-statistic title="近30天API调用" :value="enterprise.apiCalls30d" />
          </el-col>
        </el-row>
      </el-card>

      <!-- 状态管理卡片 -->
      <el-card class="info-card" shadow="never">
        <template #header>
          <span class="card-title">状态管理</span>
        </template>
        <div class="status-manage">
          <div class="status-manage__current">
            <span class="status-manage__label">当前状态：</span>
            <el-tag :type="statusTagType(enterprise.status)" size="default">
              {{ statusLabel(enterprise.status) }}
            </el-tag>
          </div>

          <!-- 状态变更操作区 -->
          <div class="status-manage__actions">
            <!-- 终态（archived）：不可操作 -->
            <template v-if="enterprise.status === 'archived'">
              <el-text type="danger" size="small">终态不可变更</el-text>
            </template>

            <!-- active：可暂停 / 可归档 -->
            <template v-else-if="enterprise.status === 'active'">
              <el-button type="warning" :loading="statusChanging" @click="handleStatusChange('suspended')">暂停</el-button>
              <el-button type="danger" :loading="statusChanging" @click="handleStatusChange('archived')">归档</el-button>
            </template>

            <!-- suspended：可激活 / 可归档 -->
            <template v-else-if="enterprise.status === 'suspended'">
              <el-button type="success" :loading="statusChanging" @click="handleStatusChange('active')">激活</el-button>
              <el-button type="danger" :loading="statusChanging" @click="handleStatusChange('archived')">归档</el-button>
            </template>
          </div>

          <!-- 变更原因输入 -->
          <div class="status-manage__reason" v-if="enterprise.status !== 'archived'">
            <el-input
              v-model="statusReason"
              type="textarea"
              :rows="2"
              placeholder="变更原因（可选）"
              maxlength="500"
              show-word-limit
            />
          </div>
        </div>
      </el-card>
    </template>
  </div>
</template>

<script setup lang="ts">
/**
 * 企业详情页
 *
 * 功能描述：展示企业基本信息（名称、税号、行业、状态、时间）、运营数据（活跃用户、数据行数、API 调用量），
 *          并提供状态变更（暂停/激活/归档）入口，遵循 active→suspended/archived→终态的状态机规则
 * 作者：易研智云团队
 * 使用场景：platform 级管理员从企业列表点击"详情"进入
 */
import { ref, onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowLeft } from '@element-plus/icons-vue'
import {
  GetEnterprise,
  UpdateEnterpriseStatus,
  type EnterpriseDetail,
} from '@/api/platform'

const router = useRouter()
const route = useRoute()

/** 企业详情数据 */
const enterprise = ref<EnterpriseDetail | null>(null)
/** 加载状态 */
const loading = ref(true)
/** 错误状态 */
const error = ref(false)
/** 404 状态 */
const notFound = ref(false)
/** 状态变更原因 */
const statusReason = ref('')
/** 状态变更提交中 */
const statusChanging = ref(false)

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

/** 状态 → 变更操作中文动词 */
function statusActionLabel(newStatus: string): string {
  const map: Record<string, string> = {
    active: '激活',
    suspended: '暂停',
    archived: '归档',
  }
  return map[newStatus] || '变更'
}

// ========== 数据获取 ==========

/** 获取企业详情 */
async function fetchDetail(): Promise<void> {
  const id = route.params.id as string
  if (!id) {
    notFound.value = true
    loading.value = false
    return
  }

  loading.value = true
  error.value = false
  notFound.value = false
  try {
    enterprise.value = await GetEnterprise(id)
  } catch (err: unknown) {
    // 利用 ApiError.code 判断是否为 404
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

// ========== 操作 ==========

/** 返回企业列表 */
function goBack(): void {
  router.push({ name: 'EnterpriseList' })
}

/**
 * 处理状态变更
 *
 * 弹出二次确认框 → 用户确认后调用 API → 成功后刷新详情
 * @param newStatus - 目标状态（active / suspended / archived）
 */
async function handleStatusChange(newStatus: string): Promise<void> {
  const actionLabel = statusActionLabel(newStatus)
  try {
    await ElMessageBox.confirm(
      `确定要${actionLabel}企业「${enterprise.value?.name}」吗？此操作不可撤销。`,
      `${actionLabel}确认`,
      {
        confirmButtonText: `确认${actionLabel}`,
        cancelButtonText: '取消',
        type: 'warning',
      }
    )
  } catch {
    // 用户取消，不做任何操作
    return
  }

  statusChanging.value = true
  try {
    await UpdateEnterpriseStatus(route.params.id as string, {
      status: newStatus,
      reason: statusReason.value || undefined,
    })
    ElMessage.success(`企业已${actionLabel}`)
    statusReason.value = ''
    // 刷新详情数据
    await fetchDetail()
  } catch {
    // 错误已在拦截器中统一提示
  } finally {
    statusChanging.value = false
  }
}

onMounted(() => {
  fetchDetail()
})
</script>

<style scoped>
.enterprise-detail {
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
}

.info-card {
  margin-bottom: 16px;
}

.card-title {
  font-size: 16px;
  font-weight: 600;
}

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
  margin-bottom: 16px;
}

.status-manage__reason {
  max-width: 400px;
}
</style>
