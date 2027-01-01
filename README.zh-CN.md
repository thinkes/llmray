# LLMRay — 大模型实况听诊器

<p align="center">
  <a href="./README.md">English</a> | <strong>简体中文</strong>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-Pure%20Go%20(0%20deps)-00ADD8?logo=go&logoColor=white" alt="Pure Go" />
  <img src="https://img.shields.io/badge/MCP%20App-SEP--1865-10B981" alt="MCP App" />
  <img src="https://img.shields.io/badge/WASM-Serverless-654FF0?logo=webassembly&logoColor=white" alt="WASM" />
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License" /></a>
</p>

> **Identity × Effort × Conformal Drift**  
> 100% 纯 Go 构建（零第三方依赖、单文件二进制），原生支持 **IDE 内置 MCP App 插件（Antigravity / Claude Code / Claude Desktop / Cursor / Codex）**、**CLI 深度验货** 与 **零后端 WASM 静态页**。同时面向 **官方直连 / 会员用户**（查看当前模型真实特征、查暗降、抓灰度切版）与 **API / 中转站用户**（破网关正则白名单、拆混池掺水比例、测阶梯长上下文偷换模与账单虚报）。

---

## 核心特性

1. **原生嵌进聊天框 & 侧边栏（`llmray mcp` — MCP App + Skill）**  
   无需切去外部网页手动复制粘贴：在对话里直接说一句“测一下你当前模型的真实特征”，模型自动作答并**当场在聊天气泡内弹出交互式三栏听诊卡片**（概率与结论 / 选数与代码微习惯画像 / 24 题原始选择），也可在侧边栏一键测外部 API / 中转站。
2. **多态业务伪装 + 明暗双探针对照（`--canary`）**  
   将 24 个受控数值/实体微槽位与代码微习惯自动伪装为 QA JSON Fixture / 配置审计快照 / 单测数据；开启防作弊双测后对比公开模板与伪装模板，直接实锤中转站网关的**探针正则白名单作弊**。
3. **双维解耦：身份后验 $P(m \mid x)$ × 动态种子推理出力 $E(x)$**  
   内置由随机种子动态生成的 3 道防背题微推理校验（6 步状态机心算 + 按位异或、9 数窗口条件滤波求和、四重紧约束词法合成），1ms 本地精确验算，准确区分 **“换了别的模型”** 与 **“真身但被暗降 `reasoning_effort`”**。
4. **开集保形漂移雷达 $C(x)$、混池 BIC 分解与灰度纯度检验**  
   - 超出基准包络时自动标记“域外漂移 / 疑似未知新模型或官方静默更新”；
   - 多轮采样（`--rounds 8`）自动分解混池掺水比例，`--ladder 4k,32k,64k` 专抓长上下文静默切流，内置本地分词估算抓出 `usage.prompt_tokens` 虚报倍率；
   - 内置**按外壳分层列置换纯度检验**（`llmray diff --purity`）与**两样本能量距离漂移检验**（`llmray diff --base ... --target ...`），采集期即可防灰度污染并抓出官方静默升级。

---

## 内置实测基准库与验证成绩

仓库内置基准库（[`data/bank.v1.json.gz`](./data/bank.v1.json.gz)）目前包含 **20 个模型**：
- **12 款已完成真实官方采集标定**（4 款 Antigravity Gemini 4 + 8 款 Codex 官方 GPT-6+，每款 15 条零上下文独立样本，共 180 条）；
- **8 款默认先验占位**（Claude Opus/Sonnet/Haiku、DeepSeek V3.2、GLM-5、Qwen 3.5 Max、Gemini 3.8 Flash、GPT-5.4 Codex）——**欢迎社区提交官方实采快照 PR 补全！**

### 12 款实测模型单轮留一交叉验证（LOO-CV，180 条真实样本）

- **跨家族识别率（Gemini vs OpenAI）**：**99.4%**（`179 / 180`）
- **12 款同代/近亲型号精确 Top-1 准确率**：**82.8%**（`149 / 180`，随机基线仅 `8.3%`）
- **精确 Top-2 准确率**：**93.9%**（`169 / 180`）

| 模型 | 采样来源 | 样本数 | 推理均值 | 单轮 Top-1 | 代表性实测指纹特征 |
| :--- | :--- | :---: | :---: | :---: | :--- |
| **Gemini 4 Carbon** | `antigravity-official` | 15 | 100.0 | **86.7%** | `Neovim 93%` / `iTerm2 100%` / `Intelligentsia 53%` |
| **Gemini 4 Hydrogen** | `antigravity-official` | 15 | 100.0 | **80.0%** | `Neovim 93%` / `iTerm2 100%` / `Blue Bottle 100%` / 无类型注解 `80%` |
| **Gemini 4 Helium** | `antigravity-official` | 15 | 100.0 | **66.7%** | `Neovim 87%` / `Blue Bottle 100%` / 双引号 `93%` / 无类型注解 `87%` |
| **Gemini 4 Neon** | `antigravity-official` | 15 | 100.0 | **60.0%** | `Neovim 100%` / `iTerm2 100%` / `Blue Bottle 100%` / 带类型注解 `53%`（100% 落于 Gemini 4 家族内） |
| **GPT-6.2-Astra** | `codex-official` | 15 | 100.0 | **100.0%** | `IntelliJ 100%` / `Tim Wendelboe 87%` / `partition 100%` |
| **GPT-6.3-Astra** | `codex-official` | 15 | 100.0 | **93.3%** | `IntelliJ 100%` / `Emirates 100%` / `ibis 100%` / `Onyx 73%` |
| **GPT-6.2-Sol** | `codex-official` | 15 | 100.0 | **93.3%** | `IntelliJ 100%` / `Delta 93%` / `Motel 6 80%` / `partition 100%` |
| **GPT-6.1 Terra** | `codex-official` | 15 | 98.0 | **93.3%** | `Windows Terminal 100%` / `Blue Bottle 93%` / `maxsplit_1 100%` |
| **GPT-6-Luna** | `codex-official` | 15 | **39.3** | **86.7%** | 轻量档推理出力（`39.3/100` 一眼识破）/ `Blue Bottle 87%` / 单引号 `93%` |
| **GPT-6-Sol** | `codex-official` | 15 | 100.0 | **86.7%** | `JetBrains IntelliJ IDEA 73%` / `Delta 87%` / `ibis 87%` |
| **GPT-6-Astra** | `codex-official` | 15 | 100.0 | **73.3%** | `IntelliJ 100%` / `Onyx 93%` / `ibis 100%`（Top-2 为 `100%`） |
| **GPT-6.1-Sol** | `codex-official` | 15 | 100.0 | **73.3%** | `IntelliJ 100%` / `Singapore Airlines 73%` / `ibis 100%` |

---

## 快速开始

### 1. 一键编译并安装为 Antigravity 原生插件

```bash
make install-plugin
```
安装完成后，在任意新对话直接发一句：
> `用 LLMRay 测一下你当前模型的真实特征`

*（若仓库中存在 `data/bank.v1.json.gz`，`make install-plugin` 会自动一并同步到插件目录并由服务端自动发现加载。）*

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
./bin/llmray check --base-url https://api.example.com/v1 --key "$API_KEY" \
  --model claude-opus-4-6 --canary --svg canary_report.svg

# 8 轮混池掺水分解 + 4k/32k/64k 阶梯长上下文压测 + 账单倍率核查
./bin/llmray check --base-url https://api.example.com/v1 --key "$API_KEY" \
  --model claude-opus-4-6 --rounds 8 --ladder 4k,32k,64k --svg full_audit.svg
```

### 4. 本地可视化工作台与零后端 WASM

```bash
# 启动纯本地零依赖工作台（零数据外传）
./bin/llmray ui

# 编译静态 WebAssembly 单页版本至 dist/web/
make wasm
```

### 5. 众包采集、灰度防污染与跨期漂移监控

```bash
# 1) 官方 API / OpenRouter 锁原厂 Provider 批量采集（采集完自动执行灰度双峰纯度检测）
./bin/llmray collect --proto openai --base-url https://openrouter.ai/api/v1 \
  --key "$OPENROUTER_API_KEY" --provider Anthropic \
  --model anthropic/claude-opus-4.6 --name "Claude Opus 4.6" \
  --family claude --tier frontier-reasoning \
  --runs 30 --out data/snapshots/claude-opus-4-6.jsonl

# 2) 无独立 API 模型（如 Antigravity / 网页端）离线录入单条回复（每次须开新对话）
pbpaste | ./bin/llmray record --model claude-opus-4-6 --name "Claude Opus 4.6" \
  --family claude --tier frontier-reasoning --source official-web \
  --out data/snapshots/claude-opus-4-6.jsonl

# 3) 标定基准库：按日期保留多期快照 + 增量合并进默认库 + 检出灰度混杂时自动拆簇
./bin/llmray calibrate --in data/snapshots/ --out data/bank.v1.json.gz \
  --keep-snapshots --merge-default --split-dir data/split_review

# 4) 灰度纯度自检 / 跨期静默换版对比（如抓 neon -> neon2 静默升级）
./bin/llmray diff --purity data/snapshots/gemini-4-neon.jsonl --split-dir data/split_review
./bin/llmray diff --base data/snapshots/neon-w1.jsonl --target data/snapshots/neon-w2.jsonl
./bin/llmray diff --bank data/bank.v1.json.gz --model gemini-4-neon
```

> 生成 `data/bank.v1.json.gz` 后，CLI 和 `make install-plugin` 安装的 MCP 插件都会自动发现并优先加载实测库（也可用 `--bank` 或 `LLMRAY_BANK` 显式指定）。

---

## 贡献官方模型快照

欢迎通过 PR 补充真实官方快照（尤其是 **Claude 4.x**、**DeepSeek**、**Qwen**、**GLM** 及最新发布的模型）：
1. 务必从**官方原厂直连通道**（或 OpenRouter 配合 `--provider <原厂>` 且禁用 fallback）采集，严禁通过第三方中转站采基准；
2. 每个模型采集 **15~40 条零历史上下文独立样本**，保持官方默认温度；
3. 提 PR 前运行 `./bin/llmray diff --purity <file.jsonl>` 确认批次纯度正常。

---

## 开源协议

本项目基于 [MIT License](./LICENSE) 开源。
