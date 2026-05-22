#!/usr/bin/env bash
# PreToolUse Hook — Bash 命令安全检查
# 拦截危险命令，防止误操作导致数据丢失或环境破坏
set -euo pipefail

INPUT=$(cat)
TOOL_INPUT=$(echo "$INPUT" | jq -r '.tool_input // {}')
COMMAND=$(echo "$TOOL_INPUT" | jq -r '.command // ""')

# 危险命令模式（正则）
DANGEROUS_PATTERNS=(
    'rm\s+-rf\s+/'               # 递归删除根目录
    'rm\s+-rf\s+~'               # 删除用户目录
    'rm\s+-rf\s+\$HOME'          # 删除 HOME
    'git\s+push\s+--force.*main' # 强制推送 main
    'git\s+push\s+--force.*master' # 强制推送 master
    'git\s+reset\s+--hard'       # 硬重置（需确认）
    'DROP\s+DATABASE'            # 删除数据库
    'DROP\s+TABLE'               # 删除表
    '>.*\.env'                    # 覆盖 .env 文件
    'chmod\s+777'                # 危险权限设置
    ':(){ :|:& };:'              # Fork 炸弹
    'mkfs\.'                     # 格式化文件系统
    'dd\s+if=.*of=/dev/'         # 覆写设备
)

for pattern in "${DANGEROUS_PATTERNS[@]}"; do
    if echo "$COMMAND" | grep -qE "$pattern"; then
        echo "❌ [PreToolUse 拦截] 检测到危险命令模式: $pattern"
        echo "   命令: $COMMAND"
        echo '{"decision": "deny", "reason": "危险命令已被 PreToolUse hook 拦截。如需执行，请手动在终端运行。"}'
        exit 0
    fi
done

# 对 git push --force 非 main/master 分支给出警告但不拦截
if echo "$COMMAND" | grep -qE 'git\s+push\s+--force'; then
    echo "⚠️  [PreToolUse 警告] 检测到强制推送，请确认目标分支不是 main/master"
fi

# 允许执行
echo '{"decision": "allow"}'
exit 0
