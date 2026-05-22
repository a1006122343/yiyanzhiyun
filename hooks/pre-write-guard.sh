#!/usr/bin/env bash
# PreToolUse Hook — 文件写入保护
# 阻止修改敏感文件（.env、.git 内部文件、密钥文件等）
set -euo pipefail

INPUT=$(cat)
TOOL_NAME=$(echo "$INPUT" | jq -r '.tool_name // ""')
TOOL_INPUT=$(echo "$INPUT" | jq -r '.tool_input // {}')
FILE_PATH=$(echo "$TOOL_INPUT" | jq -r '.file_path // ""')

# 敏感文件/目录匹配模式
SENSITIVE_PATTERNS=(
    '\.env$'                       # .env 环境变量文件
    '\.env\.'                      # .env.local / .env.production 等
    'credentials\.json$'           # GCP/AWS 凭证文件
    'service-account.*\.json$'     # 服务账号密钥
    'id_rsa$'                      # SSH 私钥
    'id_ed25519$'                  # SSH 私钥
    '\.pem$'                       # 证书私钥
    '\.git/config$'                # Git 配置
    '\.git/index$'                 # Git 索引
    '\.git/HEAD$'                  # Git HEAD
    '\.claude/settings\.json$'     # Claude Code 设置（防止误改）
    'settings\.local\.json$'       # 本地设置（含密钥）
    'secrets\.yaml$'               # secrets 文件
    'secrets\.yml$'                # secrets 文件
)

for pattern in "${SENSITIVE_PATTERNS[@]}"; do
    if echo "$FILE_PATH" | grep -qE "$pattern"; then
        echo "❌ [PreToolUse 拦截] 禁止修改敏感文件: $FILE_PATH"
        echo "   匹配模式: $pattern"
        echo '{"decision": "deny", "reason": "禁止通过 AI 工具修改敏感文件（凭证/密钥/Git配置）。请手动编辑。"}'
        exit 0
    fi
done

# 允许写入
echo '{"decision": "allow"}'
exit 0
