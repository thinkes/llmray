#!/usr/bin/env bash
set -euo pipefail

# Load persistent local env if not already exported in current shell
if [ -z "${OPENROUTER_API_KEY:-}" ] && [ -f "$HOME/.llmray/env" ]; then
  # shellcheck disable=SC1091
  source "$HOME/.llmray/env"
fi

if [ -z "${OPENROUTER_API_KEY:-}" ]; then
  echo "❌ 未检测到 OPENROUTER_API_KEY，请先运行: ./scripts/set_openrouter_key.sh"
  exit 1
fi

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$REPO_ROOT/bin/llmray"
SNAP_DIR="$REPO_ROOT/data/snapshots"
GROUP="${1:-all}"      # claude | grok | cn | all
TARGET_RUNS="${2:-15}" # runs per model (resumable)

if [ ! -x "$BIN" ]; then
  (cd "$REPO_ROOT" && make build)
fi
mkdir -p "$SNAP_DIR"

collect_one() {
  local id="$1"
  local or_model="$2"
  local provider="$3"
  local name="$4"
  local family="$5"
  local tier="$6"
  local out="$SNAP_DIR/${id}.jsonl"

  local existing=0
  if [ -f "$out" ]; then
    existing="$(grep -c '.' "$out" 2>/dev/null || echo 0)"
  fi
  local todo=$((TARGET_RUNS - existing))
  if [ "$todo" -le 0 ]; then
    echo "⏭  [$id] 已有 ${existing}/${TARGET_RUNS} 条样本，跳过。"
    return 0
  fi

  echo ""
  echo "========== 采集 [$name] ($or_model · 锁原厂: $provider · 需补 ${todo} 轮) =========="
  "$BIN" collect \
    --proto openai \
    --base-url https://openrouter.ai/api/v1 \
    --key "$OPENROUTER_API_KEY" \
    --provider "$provider" \
    --model "$or_model" \
    --id "$id" \
    --name "$name" \
    --family "$family" \
    --tier "$tier" \
    --source "openrouter-official" \
    --runs "$todo" \
    --out "$out"
}

run_claude() {
  collect_one "claude-opus-5-6"   "anthropic/claude-opus-5.6"   "Anthropic" "Claude Opus 5.6"   "claude" "frontier-reasoning"
  collect_one "claude-sonnet-5-6" "anthropic/claude-sonnet-5.6" "Anthropic" "Claude Sonnet 5.6" "claude" "balanced-pro"
  collect_one "claude-haiku-5-5"  "anthropic/claude-haiku-5.5"  "Anthropic" "Claude Haiku 5.5"  "claude" "fast-lite"
  collect_one "claude-opus-4-6"   "anthropic/claude-opus-4.6"   "Anthropic" "Claude Opus 4.6"   "claude" "frontier-reasoning"
  collect_one "claude-sonnet-4-6" "anthropic/claude-sonnet-4.6" "Anthropic" "Claude Sonnet 4.6" "claude" "balanced-pro"
}

run_grok() {
  collect_one "grok-4-7"  "x-ai/grok-4.7"  "xAI" "Grok 4.7"  "xai" "frontier-reasoning"
  collect_one "grok-4-6"  "x-ai/grok-4.6"  "xAI" "Grok 4.6"  "xai" "frontier-reasoning"
  collect_one "grok-4-20" "x-ai/grok-4.20" "xAI" "Grok 4.20" "xai" "balanced-pro"
}

run_cn() {
  collect_one "deepseek-v4-pro"    "deepseek/deepseek-v4-pro-0813"    "DeepSeek"    "DeepSeek V4 Pro"    "deepseek" "frontier-reasoning"
  collect_one "deepseek-v4-1-flash" "deepseek/deepseek-v4.1-flash-1214" "DeepSeek"  "DeepSeek V4.1 Flash" "deepseek" "fast-lite"
  collect_one "qwen-4-max"         "qwen/qwen4-max"                   "Alibaba"     "Qwen 4 Max"         "qwen"     "frontier-reasoning"
  collect_one "glm-5-4"            "z-ai/glm-5.4"                     "Z.AI"        "GLM 5.4"            "glm"      "frontier-reasoning"
  collect_one "kimi-k3-1-pro"      "moonshotai/kimi-k3.1-pro"         "Moonshot AI" "Kimi K3.1 Pro"      "kimi"     "frontier-reasoning"
  collect_one "minimax-m4"         "minimax/minimax-m4"               "Minimax"     "MiniMax M4"         "minimax"  "balanced-pro"
}

case "$GROUP" in
  claude) run_claude ;;
  grok)   run_grok ;;
  cn)     run_cn ;;
  all)    run_claude; run_grok; run_cn ;;
  *)
    echo "用法: $0 [claude|grok|cn|all] [每模型轮数，默认15]"
    exit 1
    ;;
esac

if [ "${SKIP_CALIBRATE:-0}" = "1" ]; then
  echo "✔ 分组 [${GROUP}] 采集完成（跳过单组标定）。"
  exit 0
fi

echo ""
echo "========== 重新标定实测基准库并同步本地缓存 =========="
CAL_FLAGS=(--in "$SNAP_DIR" --out "$REPO_ROOT/data/bank.v1.json.gz" --keep-snapshots)
if [ "${MERGE_DEFAULT:-0}" = "1" ]; then
  CAL_FLAGS+=(--merge-default)
fi
"$BIN" calibrate "${CAL_FLAGS[@]}"
mkdir -p "$HOME/.llmray"
cp "$REPO_ROOT/data/bank.v1.json.gz" "$HOME/.llmray/bank.v1.json.gz"
if [ -d "$HOME/.gemini/config/plugins/llmray/data" ]; then
  cp "$REPO_ROOT/data/bank.v1.json.gz" "$HOME/.gemini/config/plugins/llmray/data/bank.v1.json.gz"
fi
echo "✔ 全部采集与标定完成！"
