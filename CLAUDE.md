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

- 不要擅自提交代码
- 禁止擅自执行分支合并（包括 `test` → `feat` 和 `feat` → `master`），必须由用户确认后方可执行
- **协作流程**：
1. 从 `master` 拉出 `feat/<功能名>` 分支
2. 在 `feat/<功能名>` 分支上开发，小步提交
3. 功能开发完成后，从 `feat/<功能名>` 拉出 `review/<功能名>` 分支
4. 在`review/<功能名>`,分支上进行代码评审,若有修改意见的，在`review/<功能名>`分支上进行修改，修改通过，经用户同意后，合并到`feat/<功能名>`,然后删除`review/<功能名>` 分支
5. 在`feat/<功能名>` 拉出 `test/<功能名>` 分支
6. 在 `test/<功能名>` 分支上编写单元测试和集成测试
7. 测试编写完成后，等待用户运行门禁（gates），门禁通过后由用户确认是否合并
8. 用户确认后，将 `test/<功能名>` 合并到 `feat/<功能名>`,然后删除`test/<功能名>`分支
9. 将 `feat/<功能名>` 提交给用户审阅，由用户决定是否合并到 `master`
10. 用户同意后，将 `feat/<功能名>` 合并到 `master`

## 编码规范与测试规则

### 编码规范

编写任何语言的代码时，必须遵守以下规范：

#### 注释规范
- 所有公开类、接口、方法、字段必须添加 **JavaDoc 风格**的文档注释
- 注释内容统一使用**中文**
- 类注释包含：功能描述、作者、使用场景
- 方法注释包含：功能描述、`@param`、`@return`、`@throws`（如适用）
- 关键代码块添加行内注释说明 WHY，而非 WHAT

##### 函数级注释详细规则

**适用范围：**
- 所有 exported 函数/方法必须添加注释
- 所有非 trivial 的 unexported 函数必须添加注释（简单 getter/setter/一行代理除外）

**格式要求（Go 语言用 `//` 行注释，其他语言用对应 JavaDoc 语法）：**

```
// 功能描述：一句话说明该函数做什么（动词开头，如"创建项目"、"校验 JWT Token"）
//
// @param 参数名 类型 参数说明
// @param 参数名 类型 参数说明
// @return 类型 返回值说明（无返回值时省略）
// @throws 错误条件说明（不抛异常时省略）
func CreateProject(ctx *CreateProjectRequest) (*Project, error)
```

**各层函数注释侧重点：**

| 层 | 功能描述侧重点 | @param 要求 | @return 要求 |
|----|-------------|------------|-------------|
| Handler | HTTP 端点 + 参数绑定来源（路径/查询/请求体） | 绑定的参数及校验规则 | HTTP 状态码及响应体结构 |
| Service | 业务逻辑 + 事务边界 + 关键规则 | 业务参数及约束 | 业务返回值及错误码 |
| Repository | 数据访问操作 + 查询条件 + 事务要求 | 查询条件参数 | 返回的实体/聚合 |

**不允许的注释（反例）：**
- ❌ "这是一个函数" —— 废话
- ❌ "LoadConfig loads config" —— 英文且重复签名
- ❌ 函数体每行都加注释 —— 只给复杂逻辑加 WHY
- ❌ 注释描述 WHAT 而非 WHY —— 代码本身已表达 WHAT

**允许省略注释的场景：**
- 标准接口实现（如 `String() string`）
- 简单的一行代理函数
- 测试辅助函数（但复杂测试辅助仍需注释）

#### 命名规范
- **变量**：小驼峰（`camelCase`），如 `userName`、`orderList`
- **函数/方法**：大驼峰（`PascalCase`），如 `GetUserById`、`CalculateTotalPrice`
- **类/接口**：大驼峰，如 `UserService`、`OrderRepository`
- **常量**：全大写下划线分隔，如 `MAX_RETRY_COUNT`
- 命名应自解释，避免缩写（行业通用缩写除外，如 `Id`、`Url`、`Xml`）

---

## 单元测试规则

编写单元测试时，必须同时应用以下方法：

### 白盒：路径覆盖
- 分析被测函数的控制流图（CFG），识别所有独立执行路径
- 每条路径至少一个测试用例，路径覆盖率 ≥ 90%
- 循环覆盖：0 次迭代、1 次迭代、多次迭代
- 条件分支覆盖：每个分支的 true/false 两个方向

### 黑盒：等价类划分 + 边界值分析
- 等价类划分：有效/无效等价类各至少一个用例
- 边界值：边界值本身、边界值±1
- 数值型关注：最小值、最大值、0、负数
- 字符串关注：空串、单字符、最大长度、特殊字符
- 集合型关注：空集合、单元素、满集合、null

### 流程
先识别路径和输入域 → 列出测试用例表格（标注路径/等价类/边界值）→ 再编写测试代码

---

## 集成测试规则

编写集成测试时，必须采用**三明治集成测试方法**：

- **顶层模块**：驱动模块（Driver）自顶向下调用
- **底层模块**：桩模块（Stub）自底向上模拟
- **中间层**：目标模块使用真实代码，上下向中间收敛
- 驱动模块：构造输入、调用接口、收集结果、断言验证
- 桩模块：模拟底层行为，返回预设数据，不含业务逻辑

### 流程
画模块层次图 → 确定目标层 → 上层用驱动替代 → 下层用桩替代 → 中间层汇合完成测试

## Skills 使用规则

执行任务前，必须优先搜索并加载与任务领域匹配的 Skill，确保产出符合该领域最佳实践：

**使用方式**：任务开始时调用 `load_skill("<skill-id>")` 加载对应 Skill 的 SKILL.md 全文，按其指导执行。

**优先级**：
1. 任务领域明确时，直接加载匹配的 Skill
2. 跨领域任务（如同时涉及架构+编码），加载最影响决策的那个 Skill
3. 找不到匹配 Skill 时，按本文件通用规则执行

## 技术栈

| 层 | 技术 |
|----|------|
| 前端 | Vue 3 + Vite + Element Plus + ECharts + Axios |
| 后端 | Go 1.21+ + Gin + GORM + JWT + Casbin |
| 数据库 | MySQL 8.0 |
| 部署 | Docker Compose（Nginx + Backend + MySQL） |
| 版本管理 | Git（Trunk-Based Development） |
