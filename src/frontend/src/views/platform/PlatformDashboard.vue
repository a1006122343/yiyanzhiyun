<template>
  <div class="platform-dashboard">
    <h2>平台管理后台</h2>

    <!-- 加载状态：骨架屏 -->
    <template v-if="loading">
      <el-row :gutter="20" class="metrics-row">
        <el-col :span="6" v-for="n in 4" :key="n">
          <el-skeleton animated>
            <template #template>
              <el-skeleton-item variant="rect" style="height: 100px; width: 100%; border-radius: 8px" />
            </template>
          </el-skeleton>
        </el-col>
      </el-row>
      <el-card class="config-card">
        <el-skeleton animated :rows="2" />
      </el-card>
    </template>

    <!-- 错误状态 -->
    <template v-else-if="error">
      <el-result status="error" title="数据加载失败" sub-title="无法获取平台监控数据，请稍后重试">
        <template #extra>
          <el-button type="primary" @click="fetchMonitor">重试</el-button>
        </template>
      </el-result>
    </template>

    <!-- 正常状态 -->
    <template v-else>
      <!-- 指标卡片行 -->
      <el-row :gutter="20" class="metrics-row">
        <el-col :span="6">
          <el-card class="metric-card metric-card--blue" shadow="hover">
            <div class="metric-card__inner">
              <el-icon class="metric-card__icon" :size="36"><OfficeBuilding /></el-icon>
              <div class="metric-card__body">
                <div class="metric-card__label">企业总数</div>
                <div class="metric-card__value">{{ monitor.totalEnterprises }}</div>
              </div>
            </div>
          </el-card>
        </el-col>
        <el-col :span="6">
          <el-card class="metric-card metric-card--green" shadow="hover">
            <div class="metric-card__inner">
              <el-icon class="metric-card__icon" :size="36"><Check /></el-icon>
              <div class="metric-card__body">
                <div class="metric-card__label">活跃企业</div>
                <div class="metric-card__value">{{ monitor.activeEnterprises }}</div>
              </div>
            </div>
          </el-card>
        </el-col>
        <el-col :span="6">
          <el-card class="metric-card metric-card--orange" shadow="hover">
            <div class="metric-card__inner">
              <el-icon class="metric-card__icon" :size="36"><User /></el-icon>
              <div class="metric-card__body">
                <div class="metric-card__label">用户总数</div>
                <div class="metric-card__value">{{ monitor.totalUsers }}</div>
              </div>
            </div>
          </el-card>
        </el-col>
        <el-col :span="6">
          <el-card class="metric-card metric-card--gray" shadow="hover">
            <div class="metric-card__inner">
              <el-icon class="metric-card__icon" :size="36"><Connection /></el-icon>
              <div class="metric-card__body">
                <div class="metric-card__label">API 调用</div>
                <div class="metric-card__value">{{ monitor.apiCallsToday }}</div>
              </div>
            </div>
            <div class="metric-card__hint">暂未实现</div>
          </el-card>
        </el-col>
      </el-row>

      <!-- 平台配置卡片 -->
      <el-card class="config-card" shadow="never">
        <template #header>
          <span class="config-card__title">平台配置</span>
        </template>
        <el-form :model="configForm" label-width="100px" @submit.prevent="handleSaveConfig">
          <el-form-item label="日志级别">
            <el-select v-model="configForm.logLevel" placeholder="请选择日志级别" style="width: 200px">
              <el-option label="debug" value="debug" />
              <el-option label="info" value="info" />
              <el-option label="warn" value="warn" />
              <el-option label="error" value="error" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :loading="configSaving" @click="handleSaveConfig">保存</el-button>
          </el-form-item>
        </el-form>
      </el-card>
    </template>
  </div>
</template>

<script setup lang="ts">
/**
 * 平台管理后台 — 仪表盘
 *
 * 功能描述：展示平台核心运营指标（企业总数、活跃企业、用户总数、API 调用量），
 *          并提供平台级配置（日志级别）的查看与修改入口
 * 作者：易研智云团队
 * 使用场景：platform 级管理员登录后默认进入的首页
 */
import { ref, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { OfficeBuilding, Check, User, Connection } from '@element-plus/icons-vue'
import { GetPlatformMonitor, UpdatePlatformConfig, type PlatformMonitor } from '@/api/platform'

/** 监控数据 */
const monitor = ref<PlatformMonitor>({
  totalEnterprises: 0,
  activeEnterprises: 0,
  totalUsers: 0,
  apiCallsToday: 0,
  avgResponseMs: 0,
})

/** 加载状态 */
const loading = ref(true)
/** 错误状态 */
const error = ref(false)
/** 配置保存中 */
const configSaving = ref(false)
/** 配置表单 */
const configForm = ref({ logLevel: 'info' })

/**
 * 获取平台监控数据
 *
 * 设置 loading/error 状态，供模板按三种状态渲染
 */
async function fetchMonitor(): Promise<void> {
  loading.value = true
  error.value = false
  try {
    monitor.value = await GetPlatformMonitor()
  } catch {
    error.value = true
  } finally {
    loading.value = false
  }
}

/**
 * 保存平台配置
 *
 * 调用后端保存日志级别，成功后刷新监控数据
 */
async function handleSaveConfig(): Promise<void> {
  configSaving.value = true
  try {
    await UpdatePlatformConfig({ logLevel: configForm.value.logLevel })
    ElMessage.success('配置保存成功')
  } catch {
    // 错误已在拦截器中统一提示，无需额外处理
  } finally {
    configSaving.value = false
  }
}

onMounted(() => {
  fetchMonitor()
})
</script>

<style scoped>
.platform-dashboard {
  padding: 20px;
}

.platform-dashboard h2 {
  margin: 0 0 20px 0;
  font-size: 20px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.metrics-row {
  margin-bottom: 20px;
}

.metric-card {
  --color: var(--el-color-primary);
}

.metric-card--blue   { --color: #409eff; }
.metric-card--green  { --color: #67c23a; }
.metric-card--orange { --color: #e6a23c; }
.metric-card--gray   { --color: #909399; }

.metric-card__inner {
  display: flex;
  align-items: center;
  gap: 16px;
}

.metric-card__icon {
  color: var(--color);
  flex-shrink: 0;
}

.metric-card__body {
  flex: 1;
}

.metric-card__label {
  font-size: 14px;
  color: var(--el-text-color-secondary);
  margin-bottom: 4px;
}

.metric-card__value {
  font-size: 28px;
  font-weight: 700;
  color: var(--el-text-color-primary);
  line-height: 1.2;
}

.metric-card__hint {
  margin-top: 8px;
  font-size: 12px;
  color: var(--el-text-color-placeholder);
  text-align: right;
}

.config-card {
  max-width: 600px;
}

.config-card__title {
  font-size: 16px;
  font-weight: 600;
}
</style>
