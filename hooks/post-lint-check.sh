#!/usr/bin/env bash
# PostToolUse Hook — Go 代码质量检查
# 在 .go 文件写入后自动运行 gofmt / go vet，发现问题反馈给 Claude 自行修正
set -euo pipefail

INPUT=$(cat)
TOOL_INPUT=$(echo "$INPUT" | jq -r '.tool_input // {}')
FILE_PATH=$(echo "$TOOL_INPUT" | jq -r '.file_path // ""')

# 只检查 Go 源文件
if ! echo "$FILE_PATH" | grep -qE '\.go$'; then
    echo '{}'
    exit 0
fi

# 文件不存在则跳过
if [ ! -f "$FILE_PATH" ]; then
    echo '{}'
    exit 0
fi

ISSUES=""

# 1. gofmt 格式检查
if command -v gofmt &>/dev/null; then
    FMT_DIFF=$(gofmt -d "$FILE_PATH" 2>&1 || true)
    if [ -n "$FMT_DIFF" ]; then
        ISSUES="${ISSUES}\n📐 gofmt 格式问题:\n\`\`\`diff\n${FMT_DIFF}\n\`\`\`"
    fi
fi

# 2. go vet 静态分析（只对所在包运行）
if command -v go &>/dev/null; then
    PKG_DIR=$(dirname "$FILE_PATH")
    VET_OUT=$(cd "$PKG_DIR" && go vet . 2>&1 || true)
    if [ -n "$VET_OUT" ]; then
        ISSUES="${ISSUES}\n🔍 go vet 静态分析:\n\`\`\`\n${VET_OUT}\n\`\`\`"
    fi
fi

# 如果有问题，反馈给 Claude
if [ -n "$ISSUES" ]; then
    echo "{\"hookSpecificOutput\": {\"hookEventName\": \"PostToolUse\", \"additionalContext\": \"⚠️ 代码质量检查发现问题:\n${ISSUES}\n请修复以上问题后继续。\"}}"
else
    echo '{}'
fi
exit 0
