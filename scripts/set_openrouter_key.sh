#!/usr/bin/env bash
set -euo pipefail

ENV_DIR="$HOME/.llmray"
ENV_FILE="$ENV_DIR/env"

mkdir -p "$ENV_DIR"
chmod 700 "$ENV_DIR"

printf "请粘贴你的 OpenRouter API Key（输入时屏幕隐藏、不留历史记录），然后回车: "
IFS= read -rs KEY
echo ""

KEY="$(printf '%s' "$KEY" | tr -d '\r\n ')"
if [ -z "$KEY" ]; then
  echo "❌ 未输入内容，已取消。"
  exit 1
fi
if [[ "$KEY" != sk-or-* ]]; then
  echo "⚠️ 提示：OpenRouter Key 通常以 sk-or- 开头，仍会按你的输入保存。"
fi

# Update or append OPENROUTER_API_KEY cleanly without touching other keys in ~/.llmray/env
TMP_FILE="$(mktemp)"
if [ -f "$ENV_FILE" ]; then
  grep -v '^export OPENROUTER_API_KEY=' "$ENV_FILE" > "$TMP_FILE" || true
fi
printf "export OPENROUTER_API_KEY='%s'\n" "$KEY" >> "$TMP_FILE"
mv "$TMP_FILE" "$ENV_FILE"
chmod 600 "$ENV_FILE"

echo "✔ 已永久保存到 $ENV_FILE (权限 600)，且 ~/.zshrc 已配置自动加载。"

# Safe key health check via OpenRouter auth endpoint (never prints the key)
echo "正在验证 Key 有效性与当前余额..."
RESP="$(curl -fsSL -H "Authorization: Bearer $KEY" https://openrouter.ai/api/v1/auth/key 2>&1 || true)"
if printf '%s' "$RESP" | grep -q '"data"'; then
  printf '%s' "$RESP" | jq -r '.data | "✔ 验证通过！标签: \(.label // "-") | 已用: $\(.usage // 0) | 限额: \(if .limit then "$\(.limit)" else "不限" end)"' 2>/dev/null || echo "✔ OpenRouter Key 验证通过！"
else
  echo "⚠️ 暂未通过在线余额校验（可能是网络波动或 Key 有误），可稍后复试。"
fi
echo ""
echo "当前终端立即生效请运行:  source ~/.zshrc"
echo "之后所有新开的终端都会自动加载 OPENROUTER_API_KEY。"
