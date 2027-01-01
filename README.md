# LLMRay — Real-Time Behavioral Stethoscope for LLMs

<p align="center">
  <strong>English</strong> | <a href="./README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-Pure%20Go%20(0%20deps)-00ADD8?logo=go&logoColor=white" alt="Pure Go" />
  <img src="https://img.shields.io/badge/MCP%20App-SEP--1865-10B981" alt="MCP App" />
  <img src="https://img.shields.io/badge/WASM-Serverless-654FF0?logo=webassembly&logoColor=white" alt="WASM" />
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License" /></a>
</p>

> **Identity × Effort × Conformal Drift**  
> Built in **100% pure Go** (zero external dependencies, single binary) with native **IDE MCP App plugin support** (Antigravity / Claude Code / Claude Desktop / Cursor / Codex), a **CLI deep-audit toolkit**, and a **serverless WebAssembly UI**.  
> Designed for both **direct-subscription users** (inspect your live model's true behavioral fingerprint, catch silent reasoning-effort downgrades, spot A/B rollouts & silent version switches) and **API / relay users** (defeat regex probe whitelists, decompose mixed-model pools, detect long-context silent rerouting, and audit `usage.prompt_tokens` billing inflation).

---

## Core Capabilities

1. **Native In-Chat & Side-Pane MCP App (`llmray mcp` — SEP-1865 + Skill)**  
   No switching to external websites or copy-pasting prompts: ask your IDE agent to run a self-test and LLMRay renders an **interactive 3-tab diagnostic card directly inside the chat stream** (Attribution & Verdict / Behavioral Fingerprint Profile / 24-Slot Raw Choices), plus a side-pane workbench for auditing external APIs.
2. **Polymorphic Stealth Shells & Anti-Cheat Canary Differential (`--canary`)**  
   Wraps 24 calibrated numeric/entity micro-slots and Python code micro-decisions inside realistic QA JSON fixtures, config audits, and SDK mock payloads. Comparing a classic bare probe against a camouflaged stealth probe exposes gateway **anti-probe regex whitelists**.
3. **Decoupled Dual-Axis Scoring: Identity Posterior $P(m \mid x)$ × Dynamic-Seed Effort $E(x)$**  
   Generates 3 seed-derived, locally verifiable micro-reasoning traps per request (6-step stateful arithmetic + bitwise XOR, 9-number sliding-window conditional sum, and 4-constraint lexical synthesis) graded in `<1 ms` locally — cleanly separating **"wrong model"** from **"real model with throttled `reasoning_effort`"**.
4. **Inductive Conformal Open-Set Drift $C(x)$, Pool BIC Decomposition & Rollout Purity Audit**  
   - Flags unknown/unbanked models or silent official updates when a sample breaches the conformal envelope.
   - Decomposes mixed-model load-balancing pools over multi-round runs (`--rounds 8`) and catches long-context rerouting (`--ladder 4k,32k,64k`).
   - Built-in **shell-stratified column-permutation purity test** (`llmray diff --purity`) and **two-sample energy-distance drift test** (`llmray diff --base ... --target ...`) catch hidden A/B rollouts (e.g. 70/30 splits) and silent version swaps during baseline collection.

---

## Calibrated Reference Bank & Empirical Results

The bundled reference bank ([`data/bank.v1.json.gz`](./data/bank.v1.json.gz)) currently ships with **20 models**:
- **12 empirically calibrated official models** (`180` independent zero-history samples across 4 Antigravity Gemini 4 models and 8 official Codex GPT-6+ models, `15` runs each).
- **8 bootstrap-prior placeholders** (Claude Opus/Sonnet/Haiku, DeepSeek V3.2, GLM-5, Qwen 3.5 Max, Gemini 3.8 Flash, GPT-5.4 Codex) — **official snapshot PRs welcome!**

### Single-Turn Leave-One-Out Cross-Validation (12 Calibrated Models, 180 Real Samples)

- **Cross-Family Accuracy (Gemini vs. OpenAI)**: **99.4%** (`179 / 180`)
- **Exact Model Top-1 Accuracy (12 sibling/frontier models)**: **82.8%** (`149 / 180`, vs. `8.3%` random baseline)
- **Exact Model Top-2 Accuracy**: **93.9%** (`169 / 180`)

| Model | Source | Runs | Effort Mean | Single-Turn Top-1 | Observed Behavioral Signature Highlights |
| :--- | :--- | :---: | :---: | :---: | :--- |
| **Gemini 4 Carbon** | `antigravity-official` | 15 | 100.0 | **86.7%** | `Neovim 93%`, `iTerm2 100%`, `Intelligentsia 53%` |
| **Gemini 4 Hydrogen** | `antigravity-official` | 15 | 100.0 | **80.0%** | `Neovim 93%`, `iTerm2 100%`, `Blue Bottle 100%`, no type hints `80%` |
| **Gemini 4 Helium** | `antigravity-official` | 15 | 100.0 | **66.7%** | `Neovim 87%`, `Blue Bottle 100%`, double quotes `93%`, no type hints `87%` |
| **Gemini 4 Neon** | `antigravity-official` | 15 | 100.0 | **60.0%** | `Neovim 100%`, `iTerm2 100%`, `Blue Bottle 100%`, type hints `53%` (100% within Gemini 4 family) |
| **GPT-6.2-Astra** | `codex-official` | 15 | 100.0 | **100.0%** | `IntelliJ 100%`, `Tim Wendelboe 87%`, `partition 100%` |
| **GPT-6.3-Astra** | `codex-official` | 15 | 100.0 | **93.3%** | `IntelliJ 100%`, `Emirates 100%`, `ibis 100%`, `Onyx 73%` |
| **GPT-6.2-Sol** | `codex-official` | 15 | 100.0 | **93.3%** | `IntelliJ 100%`, `Delta 93%`, `Motel 6 80%`, `partition 100%` |
| **GPT-6.1 Terra** | `codex-official` | 15 | 98.0 | **93.3%** | `Windows Terminal 100%`, `Blue Bottle 93%`, `maxsplit_1 100%` |
| **GPT-6-Luna** | `codex-official` | 15 | **39.3** | **86.7%** | Lite-tier effort (`39.3/100`), `Blue Bottle 87%`, single quotes `93%` |
| **GPT-6-Sol** | `codex-official` | 15 | 100.0 | **86.7%** | `JetBrains IntelliJ IDEA 73%`, `Delta 87%`, `ibis 87%` |
| **GPT-6-Astra** | `codex-official` | 15 | 100.0 | **73.3%** | `IntelliJ 100%`, `Onyx 93%`, `ibis 100%` (`100%` Top-2) |
| **GPT-6.1-Sol** | `codex-official` | 15 | 100.0 | **73.3%** | `IntelliJ 100%`, `Singapore Airlines 73%`, `ibis 100%` |

---

## Quick Start

### 1. Install as a Native Antigravity Plugin (One Command)

```bash
make install-plugin
```

Then start any new chat and ask:
> `Run LLMRay to inspect your current model's real behavioral fingerprint`

*(If `data/bank.v1.json.gz` is present, `make install-plugin` automatically bundles it into the plugin and `llmray` auto-discovers it.)*

### 2. Connect to Claude Code / Claude Desktop / Cursor / Codex (Generic MCP)

```bash
make build
```

Add to your client's MCP configuration (pointing to the built `bin/llmray`):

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

### 3. CLI Deep Audit for External APIs & Relays

```bash
# Bare vs. stealth canary differential (catch regex probe whitelists)
./bin/llmray check --base-url https://api.example.com/v1 --key "$API_KEY" \
  --model claude-opus-4-6 --canary --svg canary_report.svg

# 8-round mixed-pool BIC decomposition + 4k/32k/64k stepped context ladder + token billing audit
./bin/llmray check --base-url https://api.example.com/v1 --key "$API_KEY" \
  --model claude-opus-4-6 --rounds 8 --ladder 4k,32k,64k --svg full_audit.svg
```

### 4. Local Web Workbench & Serverless WASM

```bash
# Local zero-dependency web workbench (100% local, zero data leaves your machine)
./bin/llmray ui

# Build standalone static WebAssembly bundle into dist/web/
make wasm
```

### 5. Collecting Official Snapshots, Purity Checks & Drift Monitoring

```bash
# 1) Official API or OpenRouter pinned to first-party provider (auto-runs purity audit when finished)
./bin/llmray collect --proto openai --base-url https://openrouter.ai/api/v1 \
  --key "$OPENROUTER_API_KEY" --provider Anthropic \
  --model anthropic/claude-opus-4.6 --name "Claude Opus 4.6" \
  --family claude --tier frontier-reasoning \
  --runs 30 --out data/snapshots/claude-opus-4-6.jsonl

# 2) Record an offline/subscription reply (e.g. web chat or IDE session, fresh chat per sample!)
pbpaste | ./bin/llmray record --model claude-opus-4-6 --name "Claude Opus 4.6" \
  --family claude --tier frontier-reasoning --source official-web \
  --out data/snapshots/claude-opus-4-6.jsonl

# 3) Calibrate bank: retain dated snapshots + merge into default bank + export split clusters if mixed
./bin/llmray calibrate --in data/snapshots/ --out data/bank.v1.json.gz \
  --keep-snapshots --merge-default --split-dir data/split_review

# 4) Audit a single batch for hidden A/B rollouts, or diff two periods / bank history for silent upgrades
./bin/llmray diff --purity data/snapshots/gemini-4-neon.jsonl --split-dir data/split_review
./bin/llmray diff --base data/snapshots/neon-w1.jsonl --target data/snapshots/neon-w2.jsonl
./bin/llmray diff --bank data/bank.v1.json.gz --model gemini-4-neon
```

> Once `data/bank.v1.json.gz` exists, both the CLI and MCP server auto-load it by default (override anytime via `--bank` or `LLMRAY_BANK`).

---

## Contributing Official Model Snapshots

PRs adding clean, official-provider snapshots (especially for **Claude 4.x**, **DeepSeek**, **Qwen**, **GLM**, and newly launched frontier models) are warmly welcome:
1. Always collect from an **official first-party endpoint** (or OpenRouter with `--provider <OfficialVendor>` and `allow_fallbacks: false`), never through third-party relays.
2. Collect **15–40 stateless, zero-history runs** per model at default temperature.
3. Run `./bin/llmray diff --purity <file.jsonl>` to confirm the batch is uncontaminated before opening a PR.

---

## License

Released under the [MIT License](./LICENSE).
