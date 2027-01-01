# LLMRay — 大模型实况听诊器

> **Identity × Effort × Conformal Drift**  
> 100% 纯 Go 构建（单文件二进制），原生支持 **IDE 内置 MCP App 插件（Antigravity / Claude Code / Claude Desktop / Cursor / Codex）**、**CLI 深度验货** 与 **零后端 WASM 静态页**。同时面向 **官方直连用户**（看当前模型真实特征、查暗降、抓灰度新模型）与 **API / 中转站用户**（破网关正则白名单、拆混池掺水比例、测阶梯长上下文偷换模与账单虚报）。

---

## 核心特性

1. **原生嵌进聊天框 & 侧边栏（`llmray mcp` — MCP App + Skill）**  
   无需切去外部网页手动复制粘贴：在对话里直接说一句“测一下你当前模型的真实特征”，模型自动作答并**当场在聊天气泡内弹出交互式三栏听诊卡片**（概率与结论 / 选数与代码微习惯画像 / 24 题原始选择），也可在侧边栏一键测外部 API / 中转站。
2. **多态业务伪装 + 明暗双探针对照（`--canary`）**  
   将 24 个受控数值/实体微槽位与代码微习惯自动伪装为 QA JSON Fixture / 配置快照 / 单测数据；开启防作弊双测后对比公开模板与伪装模板，直接实锤中转站网关的**探针正则白名单作弊**。
3. **双维解耦：身份后验 $P(m \mid x)$ × 动态种子推理出力 $E(x)$**  
   内置由随机种子动态生成的 3 道防背题微推理校验（6 步状态机心算、9 数窗口滤波求和、四重紧约束词法合成），1ms 本地精确验算，准确区分 **“换了别的模型”** 与 **“真身但被暗降 `reasoning_effort`”**。
4. **基于归纳保形预测的开集漂移雷达 $C(x)$ & 混池 BIC 分解**  
   超出基准包络时自动标记“域外漂移 / 疑似未知新模型或官方静默更新”；多轮采样（`--rounds 8`）自动分解混池掺水比例；`--ladder 4k,32k,64k` 专抓长上下文静默切流；内置本地分词估算抓出 `usage.prompt_tokens` 虚报倍率。

---

## 快速开始

### 1. 一键编译并安装为 Antigravity 原生插件

```bash
make install-plugin
```
安装完成后，在任意新对话直接发一句：
> `用 LLMRay 测一下你当前模型的真实特征`

### 2. 接入 Claude Code / Claude Desktop / Cursor / Codex（通用 MCP）

```bash
make build
```
在客户端 MCP 配置中添加（指向编译好的 `bin/llmray`）：
```json
{
  "mcpServers": {
    "llmray": {
      "command": "/path/to/llmray",
      "args": ["mcp"]
    }
  }
}
```

### 3. CLI 深度体检（API / 中转站验货）

```bash
# 明暗双探针对照 (抓网关正则白名单特供)
./bin/llmray check --base-url https://api.example.com/v1 --key $API_KEY \
  --model claude-opus-4-6 --canary --svg canary_report.svg

# 8 轮混池掺水分解 + 4k/32k/64k 阶梯长上下文压测 + 账单倍率核查
./bin/llmray check --base-url https://api.example.com/v1 --key $API_KEY \
  --model claude-opus-4-6 --rounds 8 --ladder 4k,32k,64k --svg full_audit.svg
```

### 4. 众包采集、灰度防污染与跨期漂移监控

```bash
# 1) 官方 API / OpenRouter 锁原厂 Provider 批量采集（采集完自动执行灰度双峰纯度检测）
./bin/llmray collect --proto openai --base-url https://openrouter.ai/api/v1 \
  --key "$OPENROUTER_API_KEY" --provider Anthropic \
  --model anthropic/claude-opus-4.6 --name "Claude Opus 4.6" \
  --family claude --tier frontier-reasoning \
  --runs 30 --out data/snapshots/claude-opus-4-6.jsonl

# 2) 无独立 API 模型（如 Antigravity / 网页端）离线录入单条回复
pbpaste | ./bin/llmray record --model gemini-4-neon --name "Gemini 4 Neon" \
  --family gemini --tier frontier-reasoning --source antigravity-session \
  --out data/snapshots/gemini-4-neon.jsonl

# 3) 标定基准库：按日期保留多期快照 + 增量合并进默认库 + 检出灰度混杂时自动拆簇
./bin/llmray calibrate --in data/snapshots/ --out data/bank.v1.json.gz \
  --keep-snapshots --merge-default --split-dir data/split_review

# 4) 灰度纯度自检 / 跨期静默换版对比（如抓 neon -> neon2 静默升级）
./bin/llmray diff --purity data/snapshots/gemini-4-neon.jsonl --split-dir data/split_review
./bin/llmray diff --base data/snapshots/neon-w1.jsonl --target data/snapshots/neon-w2.jsonl
./bin/llmray diff --bank data/bank.v1.json.gz --model gemini-4-neon
```
> 生成 `data/bank.v1.json.gz` 后，CLI 和 `make install-plugin` 安装的 MCP 插件都会自动发现并优先加载实测库（也可用 `LLMRAY_BANK` 或 `--bank` 显式指定）。
