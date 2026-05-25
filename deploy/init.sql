-- ============================================================================
-- 易研智云 — 数据库初始化脚本
-- 功能描述：创建 platform Schema 和 tenant_template Schema，
--          初始化 R0-R9 角色及 R5 超级管理员
-- 使用场景：Docker Compose 首次启动 / 数据库初始化
-- ============================================================================

-- ============================================================================
-- 1. 平台层 Schema（R0 服务商）
-- ============================================================================
CREATE DATABASE IF NOT EXISTS yiyanzhiyun CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE yiyanzhiyun;

-- 1.1 企业租户表
CREATE TABLE IF NOT EXISTS enterprise (
    enterprise_id   VARCHAR(32)     NOT NULL PRIMARY KEY COMMENT '企业唯一ID（系统生成）',
    name            VARCHAR(200)    NOT NULL COMMENT '企业名称',
    tax_id          VARCHAR(50)     NOT NULL COMMENT '税号',
    industry        VARCHAR(50)     NOT NULL COMMENT '所属行业',
    status          ENUM('active','suspended','archived') NOT NULL DEFAULT 'active' COMMENT '状态',
    hosted_consultant_id VARCHAR(32) NULL COMMENT '托管咨询师ID',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '入驻时间',
    expired_at      DATETIME        NULL COMMENT '服务到期时间',
    UNIQUE KEY uk_tax_id (tax_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='企业租户';

-- 1.2 平台操作日志（R0 操作审计）
CREATE TABLE IF NOT EXISTS platform_operation_log (
    id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id     VARCHAR(32)     NOT NULL COMMENT '操作人ID（R0平台用户）',
    action      VARCHAR(50)     NOT NULL COMMENT '操作类型（CREATE_ENTERPRISE/DISABLE_ENTERPRISE等）',
    target      VARCHAR(200)    NULL COMMENT '操作对象（企业ID/名称）',
    detail      TEXT            NULL COMMENT '变更内容摘要',
    ip_address  VARCHAR(45)     NULL COMMENT '操作IP',
    created_at  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '操作时间',
    INDEX idx_user_id (user_id),
    INDEX idx_action (action),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='平台操作日志';

-- 1.3 平台配置表
CREATE TABLE IF NOT EXISTS platform_config (
    config_key   VARCHAR(100) NOT NULL PRIMARY KEY COMMENT '配置键',
    config_value TEXT         NOT NULL COMMENT '配置值',
    description  VARCHAR(500) NULL COMMENT '配置说明',
    updated_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='平台配置';

-- 1.4 Casbin 策略表（平台层全局角色权限，R0-R9 策略全量在此）
CREATE TABLE IF NOT EXISTS casbin_rule (
    id      BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    ptype   VARCHAR(10)     NOT NULL DEFAULT 'p' COMMENT '策略类型',
    v0      VARCHAR(50)     NULL COMMENT 'sub (角色)',
    v1      VARCHAR(200)    NULL COMMENT 'obj (资源路径)',
    v2      VARCHAR(50)     NULL COMMENT 'act (操作)',
    v3      VARCHAR(50)     NULL,
    v4      VARCHAR(50)     NULL,
    v5      VARCHAR(50)     NULL,
    INDEX idx_ptype (ptype),
    INDEX idx_v0 (v0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='Casbin策略（平台层）';

INSERT INTO casbin_rule (ptype, v0, v1, v2) VALUES
    -- R0 服务商
    ('p', 'R0', '/api/v1/platform/*', '(GET|POST|PUT|DELETE)'),
    -- R1 项目经理
    ('p', 'R1', '/api/v1/projects', 'GET'),
    ('p', 'R1', '/api/v1/projects', 'POST'),
    ('p', 'R1', '/api/v1/projects/*', '(GET|PUT)'),
    ('p', 'R1', '/api/v1/projects/*/approve', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/suspend', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/resume', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/apply-complete', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/accept', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/change-request', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/change-request-approve', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/attachment', 'POST'),
    ('p', 'R1', '/api/v1/projects/*/attachments/*/download', 'GET'),
    ('p', 'R1', '/api/v1/timesheets/*/approve', 'PUT'),
    ('p', 'R1', '/api/v1/timesheets/*/reject', 'PUT'),
    ('p', 'R1', '/api/v1/timesheets/*', 'GET'),
    -- R2 研发人员
    ('p', 'R2', '/api/v1/timesheets', 'POST'),
    ('p', 'R2', '/api/v1/timesheets/*', '(GET|PUT)'),
    ('p', 'R2', '/api/v1/timesheets/*/submit', 'PUT'),
    ('p', 'R2', '/api/v1/timesheets/*/withdraw', 'PUT'),
    ('p', 'R2', '/api/v1/projects', 'GET'),
    ('p', 'R2', '/api/v1/materials/requisitions', 'POST'),
    ('p', 'R2', '/api/v1/materials/equipment-usage', 'POST'),
    -- R3 财务专员
    ('p', 'R3', '/api/v1/expenses/*', '(GET|POST|PUT)'),
    ('p', 'R3', '/api/v1/ledgers/*', '(GET|POST|PUT)'),
    ('p', 'R3', '/api/v1/expenses/monthly-salary', 'POST'),
    ('p', 'R3', '/api/v1/expenses/monthly-salary/*', '(GET|PUT)'),
    ('p', 'R3', '/api/v1/timesheets/import', 'POST'),
    ('p', 'R3', '/api/v1/timesheets/statistics', 'GET'),
    ('p', 'R3', '/api/v1/materials/requisitions/import', 'POST'),
    ('p', 'R3', '/api/v1/materials/equipment-usage/import', 'POST'),
    ('p', 'R3', '/api/v1/materials/intangible/*', '(GET|POST|PUT)'),
    -- R4 老板
    ('p', 'R4', '/api/v1/dashboard/*', 'GET'),
    ('p', 'R4', '/api/v1/projects', 'GET'),
    ('p', 'R4', '/api/v1/expenses/*', 'GET'),
    ('p', 'R4', '/api/v1/ledgers/*', 'GET'),
    -- R5 系统管理员
    ('p', 'R5', '/api/v1/admin/*', '(GET|POST|PUT)'),
    -- R6 仓库管理员
    ('p', 'R6', '/api/v1/materials/requisitions/*', '(GET|PUT)'),
    ('p', 'R6', '/api/v1/materials/catalog/*', '(GET|POST|PUT)'),
    ('p', 'R6', '/api/v1/materials/returns', 'POST'),
    ('p', 'R6', '/api/v1/materials/requisitions/import', 'POST'),
    -- R7 DevOps
    ('p', 'R7', '/api/v1/expenses/manual', 'POST'),
    -- R8 HR
    ('p', 'R8', '/api/v1/admin/users/*', 'GET'),
    -- R9 托管咨询师
    ('p', 'R9', '/api/v1/projects/*', '(GET|POST|PUT)'),
    ('p', 'R9', '/api/v1/timesheets/*', '(GET|POST|PUT)'),
    ('p', 'R9', '/api/v1/expenses/*', '(GET|POST|PUT)'),
    ('p', 'R9', '/api/v1/ledgers/*', '(GET|POST|PUT)'),
    ('p', 'R9', '/api/v1/materials/*', '(GET|POST|PUT)'),
    ('p', 'R9', '/api/v1/hosted/*', '(GET|POST)'),
    ('p', 'R9', '/api/v1/admin/*', 'GET'),
    -- 通知 - 所有角色可查看
    ('p', 'R1', '/api/v1/notifications', 'GET'),
    ('p', 'R2', '/api/v1/notifications', 'GET'),
    ('p', 'R3', '/api/v1/notifications', 'GET'),
    ('p', 'R4', '/api/v1/notifications', 'GET'),
    ('p', 'R5', '/api/v1/notifications', 'GET'),
    ('p', 'R6', '/api/v1/notifications', 'GET'),
    ('p', 'R7', '/api/v1/notifications', 'GET'),
    ('p', 'R8', '/api/v1/notifications', 'GET'),
    ('p', 'R9', '/api/v1/notifications', 'GET');

-- ============================================================================
-- 2. 租户模板 Schema（每个企业一个独立 Schema: tenant_{enterprise_id}）
-- ============================================================================
CREATE DATABASE IF NOT EXISTS tenant_template CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE tenant_template;

-- 2.1 用户表
CREATE TABLE IF NOT EXISTS user (
    account          VARCHAR(50)     NOT NULL PRIMARY KEY COMMENT '登录账号（工号）',
    password_hash    VARCHAR(255)    NOT NULL COMMENT '密码哈希（bcrypt）',
    name             VARCHAR(100)    NOT NULL COMMENT '姓名',
    enterprise_id    VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    department       VARCHAR(100)    NULL COMMENT '部门',
    role_id          INT             NOT NULL COMMENT '角色ID',
    wecom_openid     VARCHAR(128)    NULL COMMENT '企微OpenID',
    is_first_login   TINYINT(1)      NOT NULL DEFAULT 1 COMMENT '是否首次登录',
    is_disabled      TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否禁用',
    locked_until     DATETIME        NULL COMMENT '锁定到期时间（NULL=未锁定）',
    created_at       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_enterprise (enterprise_id),
    INDEX idx_role (role_id),
    INDEX idx_wecom (wecom_openid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户';

-- 2.2 角色表
CREATE TABLE IF NOT EXISTS role (
    role_id     INT           NOT NULL PRIMARY KEY COMMENT '角色ID',
    name        VARCHAR(50)   NOT NULL COMMENT '角色名（R0-R9）',
    level       ENUM('platform','tenant') NOT NULL DEFAULT 'tenant' COMMENT '层级：platform/tenant',
    policy_id   VARCHAR(50)   NULL COMMENT 'Casbin策略ID',
    description VARCHAR(200)  NULL COMMENT '角色描述'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='角色';

-- 2.3 登录尝试记录
CREATE TABLE IF NOT EXISTS login_attempt (
    id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_account  VARCHAR(50)     NOT NULL COMMENT '用户账号',
    success       TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否成功',
    ip_address    VARCHAR(45)     NULL COMMENT 'IP地址',
    attempt_time  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '尝试时间',
    INDEX idx_user (user_account, attempt_time),
    INDEX idx_cleanup (attempt_time)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='登录尝试记录';

-- 2.4 企微绑定表
CREATE TABLE IF NOT EXISTS wecom_binding (
    id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_account  VARCHAR(50)     NOT NULL COMMENT '用户账号',
    wecom_openid  VARCHAR(128)    NOT NULL COMMENT '企微OpenID',
    bind_time     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '绑定时间',
    UNIQUE KEY uk_openid (wecom_openid),
    INDEX idx_user (user_account)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='企微绑定';

-- 2.5 项目表
CREATE TABLE IF NOT EXISTS project (
    project_id    BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '项目ID（自增主键）',
    project_code  VARCHAR(50)     NOT NULL COMMENT '项目编号（唯一）',
    name          VARCHAR(200)    NOT NULL COMMENT '项目名称',
    type          VARCHAR(30)     NOT NULL COMMENT '研发类型（self_developed/commissioned/collaborative）',
    budget_total  DECIMAL(15,2)   NOT NULL DEFAULT 0.00 COMMENT '预算总额（预算明细自动汇总）',
    used_budget   DECIMAL(15,2)   NOT NULL DEFAULT 0.00 COMMENT '已用预算（费用归集自动更新）',
    start_date    DATE            NOT NULL COMMENT '开始日期',
    end_date      DATE            NOT NULL COMMENT '结束日期',
    status        VARCHAR(30)     NOT NULL DEFAULT 'pending_approval' COMMENT '状态（pending_approval/active/suspended/pending_acceptance/completed）',
    created_at    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    UNIQUE INDEX idx_project_code (project_code),
    INDEX idx_status (status),
    INDEX idx_dates (start_date, end_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='项目';

-- 2.6 项目预算明细表
CREATE TABLE IF NOT EXISTS project_budget (
    id                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '预算明细ID',
    project_id        BIGINT UNSIGNED NOT NULL COMMENT '关联项目ID',
    category          VARCHAR(30)     NOT NULL COMMENT '预算类别代码',
    category_name     VARCHAR(50)     NOT NULL COMMENT '预算类别中文名',
    amount            DECIMAL(15,2)   NOT NULL DEFAULT 0.00 COMMENT '科目预算金额',
    calculation_basis VARCHAR(500)    NULL COMMENT '测算依据',
    created_at        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_project (project_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='项目预算明细';

-- 2.7 项目变更记录表
CREATE TABLE IF NOT EXISTS project_change_log (
    id               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '变更日志ID',
    project_id       BIGINT UNSIGNED NOT NULL COMMENT '关联项目ID',
    change_type      VARCHAR(30)     NOT NULL COMMENT '变更类型（approve/reject/change_request/change_approve/change_approve_reject/accept/reject_acceptance）',
    field_name       VARCHAR(50)     NULL COMMENT '变更字段名（end_date/budget_items/manager）',
    old_value        VARCHAR(500)    NULL COMMENT '变更前值',
    new_value        VARCHAR(500)    NULL COMMENT '变更后值',
    operator_account VARCHAR(100)    NOT NULL COMMENT '操作人账号',
    created_at       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_project (project_id),
    INDEX idx_type (change_type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='项目变更记录';

-- 2.8 项目成员表
CREATE TABLE IF NOT EXISTS project_member (
    id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '成员记录ID',
    project_id   BIGINT UNSIGNED NOT NULL COMMENT '关联项目ID',
    user_account VARCHAR(100)    NOT NULL COMMENT '成员账号',
    role         VARCHAR(20)     NOT NULL COMMENT '项目角色（manager/member）',
    created_at   DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_project (project_id),
    INDEX idx_user (user_account)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='项目成员';

-- 2.9 项目附件表
CREATE TABLE IF NOT EXISTS project_attachment (
    id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY COMMENT '附件ID',
    project_id    BIGINT UNSIGNED NOT NULL COMMENT '关联项目ID',
    filename      VARCHAR(255)    NOT NULL COMMENT '存储文件名（UUID重命名）',
    original_name VARCHAR(255)    NOT NULL COMMENT '原始文件名',
    file_path     VARCHAR(500)    NOT NULL COMMENT '文件存储路径',
    file_size     BIGINT          NOT NULL DEFAULT 0 COMMENT '文件大小（字节）',
    mime_type     VARCHAR(100)    NOT NULL COMMENT 'MIME类型',
    uploaded_by   VARCHAR(100)    NOT NULL COMMENT '上传人账号',
    created_at    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_project (project_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='项目附件';

-- 2.10 工时表
CREATE TABLE IF NOT EXISTS timesheet (
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_account    VARCHAR(50)     NOT NULL COMMENT '填报人账号',
    project_code    VARCHAR(50)     NOT NULL COMMENT '归属项目编号',
    work_date       DATE            NOT NULL COMMENT '工作日期',
    hours           DECIMAL(5,1)    NOT NULL COMMENT '工时数',
    description     VARCHAR(500)    NULL COMMENT '工作内容',
    status          ENUM('draft','pending_approval','approved','rejected') NOT NULL DEFAULT 'draft' COMMENT '状态',
    is_supplement   TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否补录',
    is_rnd          TINYINT(1)      NOT NULL DEFAULT 1 COMMENT '是否研发工时',
    reject_reason   VARCHAR(500)    NULL COMMENT '驳回原因',
    overtime_reason VARCHAR(500)    NULL COMMENT '超限原因说明',
    enterprise_id   VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    updated_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
    INDEX idx_user (user_account),
    INDEX idx_project (project_code),
    INDEX idx_status (status),
    INDEX idx_date (work_date),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='工时记录';

-- 2.11 月度薪酬表
CREATE TABLE IF NOT EXISTS monthly_salary (
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_account    VARCHAR(50)     NOT NULL COMMENT '员工账号',
    period          VARCHAR(7)      NOT NULL COMMENT '会计期间（YYYY-MM）',
    salary          DECIMAL(12,2)   NOT NULL DEFAULT 0.00 COMMENT '工资金额',
    social_insurance DECIMAL(12,2)  NOT NULL DEFAULT 0.00 COMMENT '社保金额（单位+个人）',
    housing_fund    DECIMAL(12,2)   NOT NULL DEFAULT 0.00 COMMENT '公积金金额（单位+个人）',
    bonus           DECIMAL(12,2)   NOT NULL DEFAULT 0.00 COMMENT '奖金金额',
    total_amount    DECIMAL(12,2)   NOT NULL DEFAULT 0.00 COMMENT '薪酬总额（自动汇总）',
    enterprise_id   VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    UNIQUE KEY uk_user_period (user_account, period),
    INDEX idx_enterprise (enterprise_id),
    INDEX idx_period (period)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='月度薪酬';

-- 2.12 费用记录表
CREATE TABLE IF NOT EXISTS expense_record (
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    project_code    VARCHAR(50)     NULL COMMENT '归属项目编号（公共费用为NULL）',
    category        VARCHAR(50)     NOT NULL COMMENT '费用类别（动力费/设计费/调试试验费/委外研发/差旅/会议/图书/咨询/知产/其他）',
    amount          DECIMAL(15,2)   NOT NULL COMMENT '金额',
    period          VARCHAR(7)      NOT NULL COMMENT '会计期间（YYYY-MM）',
    source          ENUM('auto','manual') NOT NULL DEFAULT 'manual' COMMENT '来源',
    attachment      VARCHAR(500)    NULL COMMENT '发票附件路径',
    enterprise_id   VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_project (project_code),
    INDEX idx_period (period),
    INDEX idx_category (category),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='费用记录';

-- 2.13 物料明细库
CREATE TABLE IF NOT EXISTS material_catalog (
    sku               VARCHAR(50)     NOT NULL PRIMARY KEY COMMENT '物料SKU',
    name              VARCHAR(200)    NOT NULL COMMENT '物料名称',
    specification     VARCHAR(200)    NULL COMMENT '规格型号',
    unit              VARCHAR(20)     NOT NULL COMMENT '单位',
    unit_price        DECIMAL(12,2)   NOT NULL COMMENT '单价',
    stock_quantity    INT             NOT NULL DEFAULT 0 COMMENT '库存数量',
    safety_stock      INT             NOT NULL DEFAULT 0 COMMENT '安全库存阈值',
    storage_location  VARCHAR(100)    NULL COMMENT '存放位置',
    is_rnd_only       TINYINT(1)      NOT NULL DEFAULT 1 COMMENT '是否研发专用',
    enterprise_id     VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_enterprise (enterprise_id),
    INDEX idx_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='物料明细库';

-- 2.14 领料单
CREATE TABLE IF NOT EXISTS material_requisition (
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    sku             VARCHAR(50)     NOT NULL COMMENT '物料SKU',
    project_code    VARCHAR(50)     NOT NULL COMMENT '归属项目编号',
    applicant       VARCHAR(50)     NOT NULL COMMENT '申请人账号',
    quantity        INT             NOT NULL COMMENT '领用数量',
    unit_price      DECIMAL(12,2)   NOT NULL COMMENT '单价',
    total_amount    DECIMAL(15,2)   NOT NULL COMMENT '总金额',
    status          ENUM('pending_approval','approved','rejected','issued') NOT NULL DEFAULT 'pending_approval' COMMENT '状态',
    approval_level  ENUM('manager','director') NULL COMMENT '审批层级',
    enterprise_id   VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_project (project_code),
    INDEX idx_status (status),
    INDEX idx_enterprise (enterprise_id),
    INDEX idx_sku (sku)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='领料单';

-- 2.15 退料记录
CREATE TABLE IF NOT EXISTS material_return (
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    requisition_id  BIGINT UNSIGNED NOT NULL COMMENT '原领料单ID',
    sku             VARCHAR(50)     NOT NULL COMMENT '物料SKU',
    return_quantity INT             NOT NULL COMMENT '退回数量',
    return_reason   VARCHAR(500)    NULL COMMENT '退料原因',
    confirmed_by    VARCHAR(50)     NULL COMMENT '仓库确认人',
    enterprise_id   VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_requisition (requisition_id),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='退料记录';

-- 2.16 固定资产表
CREATE TABLE IF NOT EXISTS asset (
    asset_code          VARCHAR(50)     NOT NULL PRIMARY KEY COMMENT '设备编号',
    asset_name          VARCHAR(200)    NOT NULL COMMENT '设备名称',
    original_value      DECIMAL(15,2)   NOT NULL COMMENT '原值',
    residual_rate       DECIMAL(5,4)    NOT NULL DEFAULT 0.05 COMMENT '残值率',
    depreciation_years  INT             NOT NULL COMMENT '折旧年限',
    monthly_depreciation DECIMAL(15,2)  NOT NULL COMMENT '月折旧额（系统自动计算）',
    depreciation_method VARCHAR(20)     NOT NULL DEFAULT '直线法' COMMENT '折旧方法',
    is_shared           TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否生产研发共用',
    is_rnd_only         TINYINT(1)      NOT NULL DEFAULT 1 COMMENT '是否研发专用',
    project_code        VARCHAR(50)     NULL COMMENT '关联项目编号（专用设备）',
    enterprise_id       VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at          DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='固定资产';

-- 2.17 折旧记录
CREATE TABLE IF NOT EXISTS depreciation_record (
    id                   BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    asset_code           VARCHAR(50)     NOT NULL COMMENT '资产编号',
    period               VARCHAR(7)      NOT NULL COMMENT '会计期间（YYYY-MM）',
    depreciation_amount  DECIMAL(15,2)   NOT NULL COMMENT '折旧金额',
    enterprise_id        VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at           DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_asset (asset_code),
    INDEX idx_period (period),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='折旧记录';

-- 2.18 设备工时记录
CREATE TABLE IF NOT EXISTS equipment_usage_record (
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    asset_code      VARCHAR(50)     NOT NULL COMMENT '设备编号',
    project_code    VARCHAR(50)     NOT NULL COMMENT '使用项目编号',
    running_hours   DECIMAL(8,2)    NOT NULL COMMENT '运行时长（小时）',
    operator        VARCHAR(50)     NOT NULL COMMENT '操作人',
    usage_date      DATE            NOT NULL COMMENT '使用日期',
    enterprise_id   VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_asset (asset_code),
    INDEX idx_project (project_code),
    INDEX idx_date (usage_date),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='设备工时记录';

-- 2.19 无形资产表
CREATE TABLE IF NOT EXISTS intangible_asset (
    asset_code        VARCHAR(50)     NOT NULL PRIMARY KEY COMMENT '无形资产编号',
    name              VARCHAR(200)    NOT NULL COMMENT '名称',
    type              ENUM('软件','专利权','许可证') NOT NULL COMMENT '类型',
    purchase_cost     DECIMAL(15,2)   NOT NULL COMMENT '购买成本',
    amortization_months INT           NOT NULL COMMENT '摊销月数',
    project_code      VARCHAR(50)     NULL COMMENT '归属项目编号',
    enterprise_id     VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='无形资产';

-- 2.20 无形资产摊销记录
CREATE TABLE IF NOT EXISTS intangible_amortization (
    id                  BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    asset_code          VARCHAR(50)     NOT NULL COMMENT '无形资产编号',
    period              VARCHAR(7)      NOT NULL COMMENT '会计期间（YYYY-MM）',
    amortization_amount DECIMAL(15,2)   NOT NULL COMMENT '摊销金额',
    enterprise_id       VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at          DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_asset (asset_code),
    INDEX idx_period (period),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='无形资产摊销记录';

-- 2.21 人工费表
CREATE TABLE IF NOT EXISTS labor_cost (
    id                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    timesheet_id      BIGINT UNSIGNED NOT NULL COMMENT '工时记录ID',
    monthly_salary_id BIGINT UNSIGNED NOT NULL COMMENT '关联月度薪酬ID',
    employee_account  VARCHAR(50)     NOT NULL COMMENT '员工账号',
    project_code      VARCHAR(50)     NOT NULL COMMENT '项目编号',
    hours             DECIMAL(5,1)    NOT NULL COMMENT '该员工在项目的研发工时',
    total_hours       DECIMAL(5,1)    NOT NULL COMMENT '该员工当月总工时',
    salary_total      DECIMAL(12,2)   NOT NULL COMMENT '该员工月度薪酬总额',
    amount            DECIMAL(15,2)   NOT NULL COMMENT '人工费金额 = 薪酬总额 × (项目工时 ÷ 总工时)',
    period            VARCHAR(7)      NOT NULL COMMENT '会计期间（YYYY-MM）',
    enterprise_id     VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    INDEX idx_timesheet (timesheet_id),
    INDEX idx_project (project_code),
    INDEX idx_period (period),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='人工费';

-- 2.22 材料费表
CREATE TABLE IF NOT EXISTS material_cost (
    id                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    requisition_id    BIGINT UNSIGNED NOT NULL COMMENT '领料单ID',
    project_code      VARCHAR(50)     NOT NULL COMMENT '项目编号',
    total_amount      DECIMAL(15,2)   NOT NULL COMMENT '材料费金额',
    period            VARCHAR(7)      NOT NULL COMMENT '会计期间（YYYY-MM）',
    enterprise_id     VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    INDEX idx_requisition (requisition_id),
    INDEX idx_project (project_code),
    INDEX idx_period (period),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='材料费';

-- 2.23 费用归集池
CREATE TABLE IF NOT EXISTS expense_pool (
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    period          VARCHAR(7)      NOT NULL COMMENT '会计期间（YYYY-MM）',
    project_code    VARCHAR(50)     NULL COMMENT '项目编号（公共费用为NULL）',
    category        VARCHAR(50)     NOT NULL COMMENT '费用类别',
    amount          DECIMAL(15,2)   NOT NULL COMMENT '金额',
    source          VARCHAR(50)     NOT NULL COMMENT '数据来源（labor/material/depreciation/amortization/manual/cloud）',
    shared_ratio    DECIMAL(5,4)    NULL COMMENT '分摊比例',
    is_locked       TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否锁定（入账后锁定）',
    enterprise_id   VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_period (period),
    INDEX idx_project (project_code),
    INDEX idx_locked (is_locked),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='费用归集池';

-- 2.24 辅助账表
CREATE TABLE IF NOT EXISTS auxiliary_ledger (
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    year            VARCHAR(4)      NOT NULL COMMENT '年度',
    caliber         ENUM('accounting','gaoke','deduction','rd_statistics','ipo_audit') NOT NULL COMMENT '口径类型',
    template_version VARCHAR(20)    NULL COMMENT '模板版本',
    period          VARCHAR(7)      NULL COMMENT '会计期间',
    project_code    VARCHAR(50)     NULL COMMENT '项目编号',
    amount          DECIMAL(15,2)   NOT NULL DEFAULT 0.00 COMMENT '金额',
    category        VARCHAR(50)     NULL COMMENT '费用科目',
    enterprise_id   VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_year (year),
    INDEX idx_caliber (caliber),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='辅助账';

-- 2.25 导出记录表
CREATE TABLE IF NOT EXISTS export_record (
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    ledger_id       BIGINT UNSIGNED NULL COMMENT '关联辅助账ID',
    export_type     ENUM('excel','voucher','summary') NOT NULL COMMENT '导出类型',
    exported_by     VARCHAR(50)     NOT NULL COMMENT '导出人',
    enterprise_id   VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    export_time     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '导出时间',
    INDEX idx_ledger (ledger_id),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='导出记录';

-- 2.26 操作日志（租户审计）
CREATE TABLE IF NOT EXISTS audit_log (
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_account    VARCHAR(50)     NOT NULL COMMENT '操作人账号',
    action          ENUM('CREATE','UPDATE','DELETE','APPROVE','REJECT','DISABLE') NOT NULL COMMENT '操作类型',
    target          VARCHAR(200)    NOT NULL COMMENT '操作对象（表名+记录ID）',
    detail          TEXT            NULL COMMENT '变更内容摘要',
    ip_address      VARCHAR(45)     NULL COMMENT '操作IP',
    enterprise_id   VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '操作时间',
    INDEX idx_user (user_account),
    INDEX idx_action (action),
    INDEX idx_created_at (created_at),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='操作日志';

-- 2.27 消息通知表
CREATE TABLE IF NOT EXISTS notification (
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title           VARCHAR(200)    NOT NULL COMMENT '消息标题',
    content         TEXT            NULL COMMENT '消息内容',
    msg_type        ENUM('APPROVAL','ALERT','SYSTEM') NOT NULL COMMENT '消息类型',
    ref_id          VARCHAR(100)    NULL COMMENT '关联业务对象ID',
    ref_type        VARCHAR(50)     NULL COMMENT '关联业务类型',
    recipient_role  VARCHAR(10)     NULL COMMENT '接收人角色（R1-R9）',
    recipient_user  VARCHAR(50)     NULL COMMENT '接收人账号（指定用户）',
    is_read         TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否已读',
    enterprise_id   VARCHAR(32)     NOT NULL COMMENT '所属企业ID',
    created_at      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    INDEX idx_recipient (recipient_user, is_read),
    INDEX idx_role (recipient_role),
    INDEX idx_type (msg_type),
    INDEX idx_created_at (created_at),
    INDEX idx_enterprise (enterprise_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='消息通知';

-- 2.28 Casbin 策略表
CREATE TABLE IF NOT EXISTS casbin_rule (
    id      BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    ptype   VARCHAR(10)     NOT NULL DEFAULT 'p' COMMENT '策略类型',
    v0      VARCHAR(50)     NULL COMMENT 'sub (角色)',
    v1      VARCHAR(200)    NULL COMMENT 'obj (资源路径)',
    v2      VARCHAR(50)     NULL COMMENT 'act (操作)',
    v3      VARCHAR(50)     NULL,
    v4      VARCHAR(50)     NULL,
    v5      VARCHAR(50)     NULL,
    INDEX idx_ptype (ptype),
    INDEX idx_v0 (v0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='Casbin策略';

-- ============================================================================
-- 3. 角色初始化（R0-R9）
-- ============================================================================
INSERT INTO role (role_id, name, level, description) VALUES
    (0,  'R0', 'platform', '服务商'),
    (1,  'R1', 'tenant',   '研发项目经理'),
    (2,  'R2', 'tenant',   '普通研发人员'),
    (3,  'R3', 'tenant',   '研发财务专员'),
    (4,  'R4', 'tenant',   '企业决策者/老板'),
    (5,  'R5', 'tenant',   '系统管理员'),
    (6,  'R6', 'tenant',   '仓库管理员'),
    (7,  'R7', 'tenant',   'DevOps/云资源管理员'),
    (8,  'R8', 'tenant',   'HR'),
    (9,  'R9', 'tenant',   '托管咨询师');

-- ============================================================================
-- 4. Casbin 策略初始化
-- ============================================================================
INSERT INTO casbin_rule (ptype, v0, v1, v2) VALUES
    -- R0 服务商
    ('p', 'R0', '/api/v1/platform/*', '(GET|POST|PUT|DELETE)'),
    -- R1 项目经理
    ('p', 'R1', '/api/v1/projects', 'GET'),
    ('p', 'R1', '/api/v1/projects', 'POST'),
    ('p', 'R1', '/api/v1/projects/*', '(GET|PUT)'),
    ('p', 'R1', '/api/v1/projects/*/approve', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/suspend', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/resume', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/apply-complete', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/accept', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/change-request', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/change-request-approve', 'PUT'),
    ('p', 'R1', '/api/v1/projects/*/attachment', 'POST'),
    ('p', 'R1', '/api/v1/projects/*/attachments/*/download', 'GET'),
    ('p', 'R1', '/api/v1/timesheets/*/approve', 'PUT'),
    ('p', 'R1', '/api/v1/timesheets/*/reject', 'PUT'),
    ('p', 'R1', '/api/v1/timesheets/*', 'GET'),
    -- R2 研发人员
    ('p', 'R2', '/api/v1/timesheets', 'POST'),
    ('p', 'R2', '/api/v1/timesheets/*', '(GET|PUT)'),
    ('p', 'R2', '/api/v1/timesheets/*/submit', 'PUT'),
    ('p', 'R2', '/api/v1/timesheets/*/withdraw', 'PUT'),
    ('p', 'R2', '/api/v1/projects', 'GET'),
    ('p', 'R2', '/api/v1/materials/requisitions', 'POST'),
    ('p', 'R2', '/api/v1/materials/equipment-usage', 'POST'),
    -- R3 财务专员
    ('p', 'R3', '/api/v1/expenses/*', '(GET|POST|PUT)'),
    ('p', 'R3', '/api/v1/ledgers/*', '(GET|POST|PUT)'),
    ('p', 'R3', '/api/v1/expenses/monthly-salary', 'POST'),
    ('p', 'R3', '/api/v1/expenses/monthly-salary/*', '(GET|PUT)'),
    ('p', 'R3', '/api/v1/timesheets/import', 'POST'),
    ('p', 'R3', '/api/v1/timesheets/statistics', 'GET'),
    ('p', 'R3', '/api/v1/materials/requisitions/import', 'POST'),
    ('p', 'R3', '/api/v1/materials/equipment-usage/import', 'POST'),
    ('p', 'R3', '/api/v1/materials/intangible/*', '(GET|POST|PUT)'),
    -- R4 老板
    ('p', 'R4', '/api/v1/dashboard/*', 'GET'),
    ('p', 'R4', '/api/v1/projects', 'GET'),
    ('p', 'R4', '/api/v1/expenses/*', 'GET'),
    ('p', 'R4', '/api/v1/ledgers/*', 'GET'),
    -- R5 系统管理员
    ('p', 'R5', '/api/v1/admin/*', '(GET|POST|PUT)'),
    -- R6 仓库管理员
    ('p', 'R6', '/api/v1/materials/requisitions/*', '(GET|PUT)'),
    ('p', 'R6', '/api/v1/materials/catalog/*', '(GET|POST|PUT)'),
    ('p', 'R6', '/api/v1/materials/returns', 'POST'),
    ('p', 'R6', '/api/v1/materials/requisitions/import', 'POST'),
    -- R7 DevOps
    ('p', 'R7', '/api/v1/expenses/manual', 'POST'),
    -- R8 HR
    ('p', 'R8', '/api/v1/admin/users/*', 'GET'),
    -- R9 托管咨询师
    ('p', 'R9', '/api/v1/projects/*', '(GET|POST|PUT)'),
    ('p', 'R9', '/api/v1/timesheets/*', '(GET|POST|PUT)'),
    ('p', 'R9', '/api/v1/expenses/*', '(GET|POST|PUT)'),
    ('p', 'R9', '/api/v1/ledgers/*', '(GET|POST|PUT)'),
    ('p', 'R9', '/api/v1/materials/*', '(GET|POST|PUT)'),
    ('p', 'R9', '/api/v1/hosted/*', '(GET|POST)'),
    ('p', 'R9', '/api/v1/admin/*', 'GET'),
    -- 通知 - 所有角色可查看
    ('p', 'R1', '/api/v1/notifications', 'GET'),
    ('p', 'R2', '/api/v1/notifications', 'GET'),
    ('p', 'R3', '/api/v1/notifications', 'GET'),
    ('p', 'R4', '/api/v1/notifications', 'GET'),
    ('p', 'R5', '/api/v1/notifications', 'GET'),
    ('p', 'R6', '/api/v1/notifications', 'GET'),
    ('p', 'R7', '/api/v1/notifications', 'GET'),
    ('p', 'R8', '/api/v1/notifications', 'GET'),
    ('p', 'R9', '/api/v1/notifications', 'GET');

-- ============================================================================
-- 5. 授予应用用户租户模板 Schema 权限（Docker 环境变量 MYSQL_USER=yiyan）
-- ============================================================================
GRANT ALL PRIVILEGES ON tenant_template.* TO 'yiyan'@'%';
FLUSH PRIVILEGES;
