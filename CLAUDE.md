# 项目规则

**请仔细阅读项目规则，并在后续的任务中严格执行**

## 先想后写

> 不要假设，不要隐藏困惑。明确呈现权衡；实现前：
> - 明确陈述你的假设。如果不确定就提问；
> - 如果存在多种理解，呈现它们不要无声的选择；
> - 如果存在更简单的方法，说出来，必要时拒绝；
> - 如果有不清楚的地方，停下来。指出困惑所在，提问。

## 目录结构

```
/
├── deploy/          # 构建产物 & 部署配置
│                     #   - 后端二进制文件（Go build 输出）
│                     #   - docker-compose.yml / Dockerfile
│                     #   - nginx.conf / init.sql
│                     #   （此目录内容不提交 Git，由 CI 生成）
├── docs/            # 系统文档
│                     #   - 需求规格说明书 (SRS)
│                     #   - 架构设计文档
│                     #   - 接口文档 (API Spec)
│                     #   - 数据库设计文档
│                     #   - 评审报告
│                     #   - 其他设计/规划文档
├── src/             # 项目源代码
│   ├── frontend/    #   Vue 3 前端（SPA）
│   └── backend/     #   Go + Gin 后端
├── scripts/         # 运维 & 工具脚本
│                     #   - 数据库备份脚本
│                     #   - 构建/部署脚本
│                     #   - 数据迁移脚本
│                     #   - 开发辅助脚本
└── CLAUDE.md        # 本文件 — 项目规则 & AI 协作指南
```

## 版本管理 (Git)

**分支策略**：Trunk-Based Development。

| 分支 | 用途 | 命名规则 |
|------|------|----------|
| `master` | 生产就绪分支，只通过 PR 合入，禁止直接推送 | — |
| `feat/<功能名>` | 功能开发分支，从 `master` 拉出 | `feat/project-crud`、`feat/timesheet-approval` |
| `test/<功能名>` | 测试分支，从对应 `feat/<功能名>` 拉出，专门编写单元测试和集成测试 | `test/project-crud`、`test/timesheet-approval` |
| `fix/<问题描述>` | Bug 修复分支，从 `master` 拉出 | `fix/expense-lock-bug`、`fix/token-expire` |
< `review/<功能名>` | 评审分支,从`feat/<功能名>` 拉出，专门用于代码评审 |  `review/project-crud`、`review/timesheet-approval` |
| `release/<版本号>` | 发布分支，从 `master` 拉出，合入 `master` 后打 Tag | `release/v1.0.0` |


**Commit 规范**：
- 遵循 Conventional Commits。
- Commit 信息请保持为中文
- 格式：`<type>(<scope>): <description>`，description 使用中文。

| 类型 | 说明 |
|------|------|
| `feat` | 新功能 |
| `review` | 评审 |
| `fix` | Bug 修复 |
| `refactor` | 重构（不改变功能） |
| `docs` | 文档变更 |
| `style` | 格式调整（空格、格式化等） |
| `test` | 测试相关 |
| `chore` | 构建/工具变更 |

Scope: auth / project / timesheet / expense / ledger / material / dashboard / admin / hosted

**Tag 规范**：每次发布在 `master` 上打 Tag，格式 `v<major>.<minor>.<patch>`（如 `v1.0.0`），遵循语义化版本。

## AI协作流程

- 禁止擅自提交代码和分支合并，必须由用户确认后方可执行
- 编码、评审、测试均由子智能体执行，主 Agent 只做编排调度

## 子智能体编排工作流

> **主 Agent = 编排者**：你作为主 Agent，负责接收开发任务、制定计划、调度子智能体、串联产出物。你不直接编写代码、不做评审、不写测试——这些由对应的子智能体完成。

### 可调度的子智能体

| 子智能体 | 职责 | 触发阶段 |
|----------|------|---------|
| `coder` | Go 编码、重构、Bug 修复 | 编码阶段（后端） |
| `frontend-coder` | Vue 3/TypeScript/HTML/CSS 编码、重构、Bug 修复 | 编码阶段（前端） |
| `reviewer` | 代码评审（正确性/安全性/性能/可维护性） | 评审阶段 |
| `tester` | 设计测试用例 + 编写单元测试/集成测试 | 测试阶段 |

### 标准工作流

收到开发任务后，按以下 4 个阶段顺序执行：

```
用户需求
  │
  ▼
阶段 1 — Plan（主 Agent 自己完成）
  │ 使用 EnterPlanMode 进入 Plan Mode
  │ 分析需求、探索代码、设计实现方案
  │ 输出：plan.md（实现步骤拆分）
  │ ExitPlanMode → 等待用户批准
  │
  ▼
阶段 2 — Code（按任务类型调度对应子智能体）
  │ 根据任务类型选择编码子智能体：
  │   后端任务 → Agent(subagent_type="coder", prompt="实现 XXX 功能...")
  │   前端任务 → Agent(subagent_type="frontend-coder", prompt="实现 XXX 功能...")
  │ 每个任务完成后检查产出
  │ 所有编码任务完成后进入评审阶段
  │
  ▼
阶段 3 — Review（调度 reviewer 子智能体）
  │ 调用 reviewer 评审全部变更：
  │   Agent(subagent_type="reviewer", prompt="评审当前 diff...")
  │ 若 reviewer 发现问题：
  │   → 将问题反馈给对应 coder 修复 → 再评审（最多 2 轮）
  │ 评审通过后进入测试阶段
  │
  ▼
阶段 4 — Test（调度 tester 子智能体）
  │ 调用 tester 设计测试用例并编写测试：
  │   Agent(subagent_type="tester", prompt="为 XXX 设计测试用例并编写测试...")
  │ 运行测试验证（后端：go test -race ./... / 前端：npx vitest run --coverage）
  │ 全部通过后输出最终报告
  │
  ▼
完成，通知用户验收
```

### 子智能体调度协议

调用子智能体时，prompt 必须包含以下信息：

```
任务描述：[具体要做什么]
关联文件：[涉及的文件路径]
上下文：[从 plan 或上一阶段产出的关键信息]
期望产出：[该子智能体应输出什么]
```

### 阶段间检查点

| 阶段 | 检查项 |
|------|--------|
| Code → Review | 编译通过（后端: go build / 前端: vue-tsc --noEmit）、无明显的遗留 TODO |
| Review → Test | 严重问题（必须修复）已清零，一般问题已处理或记录 |
| Test → 完成 | 测试全部通过，覆盖率 ≥ 90%（后端: go test -cover / 前端: vitest --coverage） |

### 异常处理

- **coder/frontend-coder 产出不符合 plan**：补充 prompt 让对应子智能体修正，仍不匹配则由你手动调整
- **reviewer 发现严重问题**：必须回到编码阶段修复，不得跳过
- **tester 发现编码 Bug**：回到编码阶段修复，修复后重新走 Review → Test
- **子智能体返回不完整**：直接告诉子智能体哪里不完整，要求补充

### 单阶段快速模式

如果用户明确只要求某个阶段（如"只评审这段代码"），可以跳过 workflow 直接调度对应子智能体，无需走完整流水线。

---

## 技术栈

| 层 | 技术 |
|----|------|
| 前端 | Vue 3 + Vite + Element Plus + ECharts + Axios |
| 后端 | Go 1.21+ + Gin + GORM + JWT + Casbin |
| 数据库 | MySQL 8.0 |
| 部署 | Docker Compose（Nginx + Backend + MySQL） |
| 版本管理 | Git（Trunk-Based Development） |
