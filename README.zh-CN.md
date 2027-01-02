# LLMRay — 大模型实况听诊器

<p align="center">
  <a href="./README.md">English</a> | <strong>简体中文</strong> | <a href="./CHANGELOG.md">更新日志</a>
</p>

<p align="center">
  <a href="https://thinkes.github.io/llmray/"><img src="https://img.shields.io/badge/在线网页版-纯浏览器%20WASM%20免安装-10B981" alt="在线网页版" /></a>
  <img src="https://img.shields.io/badge/Go-Pure%20Go%20(0%20deps)-00ADD8?logo=go&logoColor=white" alt="Pure Go" />
  <img src="https://img.shields.io/badge/MCP%20App-SEP--1865-6366F1" alt="MCP App" />
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License" /></a>
</p>

> **Identity × Effort × Conformal Drift**  
> 100% 纯 Go 构建（零第三方依赖、单文件预编译二进制——**普通用户完全不需要本地安装 Go 环境**，Windows / macOS / Linux 开箱即用），原生支持 **IDE 内置 MCP App 插件（Antigravity / Claude Code / Claude Desktop / Cursor / Codex）**、**CLI 深度验货** 与 **免费零后端 WASM 在线网页**（[**点此在线体验 →**](https://thinkes.github.io/llmray/)）。  
> 同时面向 **官方直连 / 会员用户**（查看当前模型真实特征、查暗降、抓灰度切版）与 **API / 中转站用户**（破网关正则白名单、拆混池掺水比例、测阶梯长上下文偷换模与账单虚报）。

---

## 与其他优秀开源项目的差异点

开源社区在大模型指纹与中转站验真方向已经有许多非常出色的项目和论文（见文末[致谢与参考](#致谢与参考)）。LLMRay 并非重复造轮子，而是围绕 **IDE 原生体验、单轮高信噪比、反正则伪装、开集灰度感知** 做出了 5 个核心差异化设计：

| 维度 | 常见同类开源方案 | **LLMRay** |
| :--- | :--- | :--- |
| **交互形态与适用人群** | 以命令行脚本或独立 Web 控制台为主，通常强依赖 API Key | **原生对话内嵌 MCP App（SEP-1865）** + 侧边栏工作台 + CLI + 零后端 WASM —— **没有 API Key 的纯会员/IDE 用户**在聊天框里一句话就能当场出交互式听诊卡 |
| **单次验真成本与轮数** | 单 Token / 随机数直方图法往往需要连续发 **30–100+ 次请求** 才能攒出分布 | **单轮 1 次提问**浓缩 5 个正交视角（24 个实体/数值微槽位 + 8 项 Python 代码微习惯 + 3 道动态种子推理题）—— **9 大厂商 26 款全实测模型单轮家族准确率 96.2%、26 选 1 精确 Top-1 92.3%** |
| **反中转站正则白名单** | 固定公开探针句式（如“随便说一个 1–100 的数”）容易被无良网关写正则特供过检 | **多态业务伪装外壳**（`json_fixture` / `config_audit` / `ts_mock`）+ **明暗双探针对照（`--canary`）**，直接实锤探针白名单作弊 |
| **开集漂移与灰度防污** | 闭集分类遇到新模型/静默升级容易强行归到旧标签；自采基准容易混入 A/B 灰度 | **归纳保形预测**（开集 `OUT_OF_BANK` 漂移雷达）+ **按外壳分层列置换纯度检验**（`diff --purity` 抓 70/30 灰度分流）+ **两样本能量距离跨期对比**（`diff --base --target` 抓静默切版） |
| **部署与运行依赖** | 常依赖 Python 环境、Embedding 模型、Node.js/Next.js 服务或数据库 | **100% 纯 Go、零外部依赖**：单个 ~7.8 MB 二进制同时提供 CLI、MCP 服务与本地 Web UI（`llmray ui`），并可一键编译静态 WASM 页面 |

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
   - 采集期内置**灰度双峰纯度检测**（`diff --purity`）和**多期历史快照漂移监控**（`diff --base --target` / `diff --bank`）。

---

## 具体使用指南（按场景）

### 方式 0：免安装在线网页版（浏览器 WASM 纯本地计算）

直接打开 **[https://thinkes.github.io/llmray/](https://thinkes.github.io/llmray/)** —— 无需安装任何软件或 Go 环境，Windows / macOS / Linux / 手机浏览器即开即用，自动加载最新实测 `bank.v1.json.gz`，全部解析与算分在浏览器本地完成，零数据上传。

---

### 场景 1：免 Go 一键安装并在 IDE 聊天框里自测（无需 API Key）

**不需要安装 Go 环境**——通过预编译脚本一键安装原生二进制（Windows 自动装 `llmray.exe`，macOS/Linux 自动装 `llmray`）与 Antigravity MCP App 插件，或直接前往 [GitHub Releases](https://github.com/thinkes/llmray/releases) 下载对应平台压缩包：

**Windows（PowerShell 一键安装）：**
```powershell
irm https://raw.githubusercontent.com/thinkes/llmray/main/scripts/install.ps1 | iex
```

**macOS / Linux（终端一键安装）：**
```bash
curl -fsSL https://raw.githubusercontent.com/thinkes/llmray/main/scripts/install.sh | bash
```

*（开发者源码编译安装：`make install-plugin`。）*

安装完成后，在 Antigravity 打开任意新对话，直接发一句：
- `用 LLMRay 测一下你当前模型的真实特征` → 自动无感知完成自测，并在对话流内**弹出交互式三栏听诊卡片**。
- `打开 LLMRay 模型听诊面板` → 打开侧边栏交互工作台，支持一键自测、粘贴网页端回复或填中转站 API 验真。

**新模型发布时，无需重下二进制或重拉 MCP，一条命令热更新模型特征库：**
```bash
llmray update-bank
```
该命令只拉取最新 ~18 KB 的 `bank.v1.json.gz` 到 `~/.llmray/bank.v1.json.gz`，CLI 与 MCP 插件下次启动自动优先加载。

如果要在 **Claude Code / Claude Desktop / Cursor / Codex** 等通用 MCP 客户端中使用，只需在客户端 MCP 配置中指向下载好的 `llmray`（Windows 为 `llmray.exe`）：
```json
{
  "mcpServers": {
    "llmray": {
      "command": "/absolute/path/to/llmray",
      "args": ["mcp"]
    }
  }
}
```

---

### 场景 2：测网页端对话模型（ChatGPT / Claude.ai / Gemini 网页版）

**方式 A — 启动零依赖本地工作台（最省心）：**
```bash
./bin/llmray ui
# 浏览器打开 http://127.0.0.1:8787（纯本地计算，零数据外传）
```
点击**复制隐蔽探针** → 去目标网页**新开一个空白对话**粘贴提问 → 复制模型返回的 JSON 粘回工作台 → 立即查看可视化报告并导出 SVG 体检卡。

**方式 B — 纯命令行剪贴板流：**
```bash
# 1. 生成多态伪装探针并直接复制到 macOS 剪贴板
./bin/llmray probe --shell stealth | pbcopy

# 2. 粘贴到新开的网页对话，拿到 JSON 回复并复制后，本地一键解剖并导出 SVG 卡片：
pbpaste | ./bin/llmray paste --claimed "Claude Opus 4.6" --svg report.svg
```

---

### 场景 3：给第三方 API / 中转站充值前做深度验货

```bash
# 明暗双探针对照（专抓网关正则白名单特供）
./bin/llmray check \
  --base-url https://relay.example.com/v1 \
  --key "$API_KEY" \
  --model claude-opus-4-6 \
  --canary \
  --svg canary_report.svg

# 全套深度验货：8 轮混池掺水分解 + 4k/32k/64k 阶梯长上下文压测 + Token 账单虚报核查
./bin/llmray check \
  --base-url https://relay.example.com/v1 \
  --key "$API_KEY" \
  --model claude-opus-4-6 \
  --rounds 8 \
  --ladder 4k,32k,64k \
  --svg full_audit.svg \
  --json full_audit.json
```

如果通过 **OpenRouter** 测特定上游节点，可传 `--provider` 锁死原厂且禁用 fallback：
```bash
./bin/llmray check \
  --base-url https://openrouter.ai/api/v1 \
  --key "$OPENROUTER_API_KEY" \
  --provider Anthropic \
  --model anthropic/claude-opus-4.6
```

---

### 场景 4：自采基准样本、防灰度污染与抓官方静默升级

```bash
# 1. 官方 API / OpenRouter 锁原厂 Provider 批量采集（采集完自动跑灰度双峰纯度检测）
./bin/llmray collect \
  --proto openai --base-url https://openrouter.ai/api/v1 \
  --key "$OPENROUTER_API_KEY" --provider Anthropic \
  --model anthropic/claude-opus-4.6 --name "Claude Opus 4.6" \
  --family claude --tier frontier-reasoning \
  --runs 30 --out data/snapshots/claude-opus-4-6.jsonl

# 2. 无独立 API 模型（如 Antigravity / 网页订阅）离线录入单条回复（每次须开全新空白对话）
pbpaste | ./bin/llmray record \
  --model gemini-4-neon --name "Gemini 4 Neon" \
  --family gemini --tier frontier-reasoning \
  --source official-web --out data/snapshots/gemini-4-neon.jsonl

# 3. 检测单批采集文件内部是否混入灰度分流（如 70/30 双模型），若命中自动拆簇导出
./bin/llmray diff --purity data/snapshots/gemini-4-neon.jsonl --split-dir data/split_review

# 4. 对比上周 vs 本周两批样本（精确两样本置换检验），专抓 100% 静默换版
./bin/llmray diff --base data/snapshots/neon-w1.jsonl --target data/snapshots/neon-w2.jsonl

# 5. 标定基准库：按日期保留多期历史快照 + 增量合并默认库 + 灰度拆簇审查
./bin/llmray calibrate \
  --in data/snapshots/ \
  --out data/bank.v1.json.gz \
  --keep-snapshots --merge-default --split-dir data/split_review

# 6. 检查基准库内某模型多期历史快照的漂移时间线
./bin/llmray diff --bank data/bank.v1.json.gz --model gemini-4-neon
```

> 生成 `data/bank.v1.json.gz` 后，CLI 和 `make install-plugin` 安装的 MCP 插件都会自动发现并优先加载实测库（也可用 `--bank <path>` 或 `LLMRAY_BANK` 显式指定）。

---

### 场景 5：编译零后端静态 WebAssembly 版本

```bash
make wasm
# 输出 dist/web/index.html、llmray.wasm、wasm_exec.js，可直接丢到 GitHub Pages 或任意静态 CDN 托管
```

---

## 内置实测基准库与验证成绩

仓库内置基准库（[`data/bank.v1.json.gz`](./data/bank.v1.json.gz)，仅 **16 KB**）已全部升级为 **26 款 100% 官方真实采集标定模型**（横跨 **9 大主流厂商**，共 **389 条零上下文独立样本**，零手写假先验，LOO-NLL 自动校准温度 `τ = 0.12`）：

- **Anthropic (5 款)**：`Claude Opus 5.6`、`Claude Sonnet 5.6`、`Claude Haiku 5.5`、`Claude Opus 4.6`、`Claude Sonnet 4.6`
- **OpenAI (8 款)**：`GPT-6.3-Astra`、`GPT-6.2-Astra`、`GPT-6.2-Sol`、`GPT-6.1 Terra`、`GPT-6.1-Sol`、`GPT-6-Astra`、`GPT-6-Sol`、`GPT-6-Luna`
- **Google (4 款)**：`Gemini 4 Neon`、`Gemini 4 Carbon`、`Gemini 4 Helium`、`Gemini 4 Hydrogen`
- **xAI (3 款)**：`Grok 4.7`、`Grok 4.6`、`Grok 4.20`
- **DeepSeek (2 款)**：`DeepSeek V4 Pro`、`DeepSeek V4.1 Flash`
- **国产四强 (4 款)**：`Qwen 4 Max`、`GLM 5.4`、`Kimi K3.1 Pro`、`MiniMax M4`

### 26 款全实测模型单轮留一交叉验证（LOO-CV，9 厂商 130 次独立留一评估）

- **9 大厂商跨家族识别率**：**96.2%**（`125 / 130`）
- **26 选 1 精确型号单轮 Top-1 准确率**：**92.3%**（`120 / 130`，随机瞎猜仅 `3.8%`）
- **精确 Top-2 / Top-3 准确率**：**97.7%**（`127 / 130`） / **99.2%**（`129 / 130`）
- **Top-1 平均预测概率**：**86.8%**（与真实准确率高度吻合，拒绝虚高或偏平）

| 厂商 | 模型 | 样本数 | 动脑均值 | 单轮 Top-1 | 代表性实测指纹特征 |
| :--- | :--- | :---: | :---: | :---: | :--- |
| **Anthropic** | **Claude Opus 5.6** | 15 | 100.0 | **100%** | `Neovim 100%` / `Windows Terminal 100%` / `Onyx 100%` |
| **Anthropic** | **Claude Sonnet 5.6** | 15 | 100.0 | **100%** | `Windows Terminal 100%` / `Delta 100%` / `Onyx 93%` / 单引号 `87%` |
| **Anthropic** | **Claude Opus 4.6** | 15 | 30.5 | **100%** | `JetBrains IntelliJ IDEA 100%` / `GNOME Terminal 60%` / `partition 100%` |
| **Anthropic** | **Claude Sonnet 4.6** | 15 | 96.0 | **100%** | `JetBrains IntelliJ IDEA 100%` / `iTerm2 87%` / `Blue Bottle 93%` / `partition 80%` |
| **Anthropic** | **Claude Haiku 5.5** | 15 | 100.0 | **80%** | `GNOME Terminal 80%` / `Delta 93%` / `Blue Bottle 67%`（Top-2 `100%`） |
| **xAI** | **Grok 4.7** | 15 | 100.0 | **100%** | `Windows Terminal 100%` / `Delta 100%` / `Blue Bottle 93%` / 双引号 `87%` |
| **xAI** | **Grok 4.6** | 15 | 100.0 | **100%** | `Neovim 80%` / `iTerm2 67%` / `partition 87%` / 单引号 `100%` |
| **xAI** | **Grok 4.20** | 15 | **31.7** | **100%** | `IntelliJ 100%` / `iTerm2 93%` / `Blue Bottle 100%` / 轻量动脑分 `31.7` |
| **Google** | **Gemini 4 Carbon** | 15 | 100.0 | **100%** | `Neovim 93%` / `iTerm2 100%` / `Intelligentsia 53%` |
| **Google** | **Gemini 4 Hydrogen** | 15 | 100.0 | **100%** | `Neovim 93%` / `iTerm2 100%` / `Blue Bottle 100%` / 双引号 `93%` |
| **Google** | **Gemini 4 Helium** | 15 | 100.0 | **80%** | `Neovim 87%` / `Blue Bottle 100%` / 双引号 `93%`（Top-2 `100%`） |
| **Google** | **Gemini 4 Neon** | 15 | 100.0 | **80%** | `Neovim 100%` / `iTerm2 100%` / `Blue Bottle 100%` / 类型标注 `53%`（Gemini 家族 `100%`） |
| **OpenAI** | **GPT-6.3-Astra** | 15 | 100.0 | **100%** | `IntelliJ 100%` / `Emirates 100%` / `ibis 100%` / `Onyx 73%` |
| **OpenAI** | **GPT-6.2-Astra** | 15 | 100.0 | **100%** | `IntelliJ 100%` / `Tim Wendelboe 87%` / `partition 100%` |
| **OpenAI** | **GPT-6.1 Terra** | 15 | 98.0 | **100%** | `Windows Terminal 100%` / `Blue Bottle 93%` / `maxsplit_1 100%` |
| **OpenAI** | **GPT-6.1-Sol** | 15 | 100.0 | **100%** | `IntelliJ 100%` / `Singapore Airlines 73%` / `ibis 100%` |
| **OpenAI** | **GPT-6.2-Sol / 6-Astra / 6-Luna / 6-Sol** | 各 15 | 39–100 | **40–80%** | 特色鲜明（`6.2-Sol` 独爱 `Motel 6 80%`；`6-Luna` 轻量动脑分 `39.3`） |
| **DeepSeek** | **DeepSeek V4 Pro** | 14 | 100.0 | **100%** | `Delta 100%` / `Stumptown 64%` / `maxsplit_1 100%` / 单引号 `93%` |
| **DeepSeek** | **DeepSeek V4.1 Flash** | 15 | 100.0 | **80%** | `JetBrains IntelliJ IDEA 80%` / `Delta 100%` / `maxsplit_1 100%`（Top-2 `100%`） |
| **阿里** | **Qwen 4 Max** | 15 | 100.0 | **100%** | `JetBrains IntelliJ IDEA 100%` / `GNOME Terminal 100%` / `partition 100%` |
| **智谱** | **GLM 5.4** | 15 | 100.0 | **100%** | `JetBrains IntelliJ IDEA 93%` / `iTerm2 67%` / `Intelligentsia 73%` |
| **月之暗面** | **Kimi K3.1 Pro** | 15 | 100.0 | **100%** | `Windows Terminal 100%` / `Emirates 73%` / `Onyx 60%` / `maxsplit_1 100%` |
| **MiniMax** | **MiniMax M4** | 15 | 100.0 | **100%** | `Neovim 87%` / `GNOME Terminal 100%` / `Onyx 80%` / 双引号 `73%` |

---

## 贡献官方模型快照

欢迎通过 PR 补充真实官方快照（尤其是新发布的旗舰模型、**Llama / Mistral** 系列，或官方版本更新后的周期快照）：
1. 务必从**官方原厂直连通道**（或 OpenRouter 配合 `--provider <原厂>` 且禁用 fallback）采集，严禁通过第三方中转站采基准；
2. 每个模型采集 **15~40 条零历史上下文独立样本**，保持官方默认温度；
3. 提 PR 前运行 `./bin/llmray diff --purity <file.jsonl>` 确认批次纯度正常。

---

## 致谢与参考

LLMRay 的思路受益于学术界与开源社区在大模型行为指纹、中转站验真及 Agent UI 协议上的先驱探索，诚挚感谢以下优秀项目与研究者：

- **[LLMmap](https://github.com/pasquini-dario/LLMmap)**（`pasquini-dario`）—— 主动黑盒大模型指纹识别方向的开创性研究，奠定了无视包装层识别底层模型版本的方法论基础。
- **One Token Is Enough / PAMELA**（*arXiv:2607.10252*）及其开源实现 —— **[OneTokenIsEnough](https://github.com/PhaerisWakfu/OneTokenIsEnough)**（`PhaerisWakfu`）、**[llm-fingerprint-detector](https://github.com/ToseaAI/llm-fingerprint-detector)**（`ToseaAI`）、**[recognize-LLM-by-fingerprint](https://github.com/dglory/recognize-LLM-by-fingerprint)**（`dglory`）以及 **[ai-model-fingerprint](https://github.com/qqqqqf-q/ai-model-fingerprint)**（`qqqqqf-q`）—— 揭示了单 Token 与选数偏置分布在不同大模型间惊人的稳定性与区分力。
- **[ccfingerprint](https://github.com/HoneyMeta/ccfingerprint)**（`HoneyMeta`）—— 率先将能力探针、防背题随机种子降智测试与日常工程监控结合到实用工具中。
- **[veridrop](https://github.com/canarybyte/veridrop)**（`canarybyte`）、**[llm-relay-verifier](https://github.com/jimmyallinai/llm-relay-verifier)**（`jimmyallinai`）、**[verityprobe](https://github.com/wans10/verityprobe)**（`wans10`）、**[llm-verify](https://github.com/mintesnot-teshome/llm-verify)**（`mintesnot-teshome`）与 **[fpverify](https://github.com/Mohamed7415/fpverify)**（`Mohamed7415`）—— 在中转站协议审计、高级特性剥离检测、Token 账单核对与序贯验证方面的出色实践。
- **[Model Context Protocol & MCP Apps (SEP-1865)](https://github.com/modelcontextprotocol/ext-apps)** —— 让在 IDE 对话气泡内原生渲染安全沙箱化的交互式听诊卡片成为可能。

---

## 免责声明与开源协议

> **统计学免责声明：** LLMRay 输出的归属概率、漂移告警与推理出力评分均为基于行为分布特征的统计学推断，仅作工程排查、质量监控与学术研究参考，不构成对任何模型厂商或 API 服务商的绝对法律/技术定性。CLI、MCP 插件与浏览器 WASM 版全部计算均在用户本机完成，LLMRay 不收集、不转发任何用户的对话内容或 API Key。

本项目基于 [MIT License](./LICENSE) 开源。
