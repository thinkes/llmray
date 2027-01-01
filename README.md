# LLMRay — Real-Time Behavioral Stethoscope for LLMs

<p align="center">
  <strong>English</strong> | <a href="./README.zh-CN.md">简体中文</a> | <a href="./CHANGELOG.md">Changelog</a>
</p>

<p align="center">
  <a href="https://thinkes.github.io/llmray/"><img src="https://img.shields.io/badge/Live%20Web%20App-Zero--Backend%20WASM-10B981" alt="Live Web App" /></a>
  <img src="https://img.shields.io/badge/Go-Pure%20Go%20(0%20deps)-00ADD8?logo=go&logoColor=white" alt="Pure Go" />
  <img src="https://img.shields.io/badge/MCP%20App-SEP--1865-6366F1" alt="MCP App" />
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT License" /></a>
</p>

> **Identity × Effort × Conformal Drift**  
> Built in **100% pure Go** (zero external dependencies, single binary — **end users do NOT need Go installed**) with native **IDE MCP App plugin support** (Antigravity / Claude Code / Claude Desktop / Cursor / Codex), a **CLI deep-audit toolkit**, and a **free zero-backend WebAssembly web app** ([**Try Online →**](https://thinkes.github.io/llmray/)).  
> Designed for both **direct-subscription users** (inspect your live model's true behavioral fingerprint, catch silent reasoning-effort downgrades, spot A/B rollouts & silent version switches) and **API / relay users** (defeat regex probe whitelists, decompose mixed-model pools, detect long-context silent rerouting, and audit `usage.prompt_tokens` billing inflation).

---

## What Makes LLMRay Different?

The LLM verification community has produced many inspiring open-source tools and papers (see [Acknowledgments](#acknowledgments--prior-art)). LLMRay is built to complement them with five distinct architectural choices:

| Dimension | Typical Existing Tools | **LLMRay** |
| :--- | :--- | :--- |
| **Workflow & Surface** | Standalone CLI scripts or external web dashboards; usually require an API key | **Native In-Chat MCP App (SEP-1865)** + side-pane workbench + CLI + serverless WASM — works directly inside IDE chats even for **subscription-only users with no API key** |
| **Turns Needed per Check** | Single-token / random-number histogram tools often need **30–100+ API calls** per audit | **1 single turn** packs 5 orthogonal views (24 calibrated entity/numeric slots + 8 Python code micro-decisions + 3 dynamic-seed reasoning traps) — **99.4% family / 82.8% exact Top-1 across 12 real models** |
| **Anti-Probe Regex Evasion** | Fixed public prompts (`"pick a random number 1-100"`) can be regex-whitelisted by dishonest relays | **Polymorphic stealth shells** (`json_fixture` / `config_audit` / `ts_mock`) + **Canary differential (`--canary`)** catch regex-whitelisting gateways red-handed |
| **Open-Set & Rollout Awareness** | Closed-set matching forces unknown/upgraded models onto the closest old label; manual baselines risk A/B contamination | **Inductive Conformal Prediction** (`OUT_OF_BANK` drift) + **shell-stratified permutation purity test** (`diff --purity`) + **two-sample energy-distance snapshot diff** (`diff --base --target`) |
| **Deployment Footprint** | Python / Node.js / Next.js runtimes, embedding models, or databases | **100% pure Go, 0 dependencies** — one ~7.8 MB static binary powers CLI, MCP server, and local web UI (`llmray ui`), plus a static WASM build |

---

## Core Capabilities

1. **Native In-Chat & Side-Pane MCP App (`llmray mcp` — SEP-1865 + Skill)**  
   No switching tabs or copy-pasting prompts: ask your IDE agent to inspect itself and LLMRay renders an **interactive 3-tab diagnostic card right inside the chat stream** (Attribution & Verdict / Behavioral Fingerprint Profile / 24-Slot Raw Choices), plus a side-pane workbench for auditing external APIs.
2. **Polymorphic Stealth Shells & Anti-Cheat Canary Differential (`--canary`)**  
   Disguises 24 controlled numeric/entity micro-slots and Python code habits inside realistic QA JSON fixtures, config audits, and SDK mocks. Comparing bare vs. stealth replies catches **anti-probe regex whitelists**.
3. **Decoupled Dual-Axis Scoring: Identity Posterior $P(m \mid x)$ × Dynamic-Seed Effort $E(x)$**  
   Generates 3 seed-derived, locally verifiable micro-reasoning traps per request (6-step stateful arithmetic + bitwise XOR, 9-number sliding-window conditional sum, and 4-constraint lexical synthesis) graded locally in `<1 ms` — separating **"wrong model"** from **"real model with throttled `reasoning_effort`"**.
4. **Inductive Conformal Drift $C(x)$, Pool BIC Decomposition & Rollout Purity Audit**  
   - Flags unbanked models or silent official updates when a sample breaches the conformal envelope.
   - Decomposes mixed-model load-balancing pools (`--rounds 8`), catches long-context rerouting (`--ladder 4k,32k,64k`), and audits `usage.prompt_tokens` billing inflation.
   - Guards baseline data collection against hidden A/B rollouts (`diff --purity`) and tracks silent week-over-week model swaps (`diff --base --target` / `diff --bank`).

---

## Concrete Usage Guide

### Option 0: Zero-Install Online Web App (Browser WASM, 100% Client-Side)

Just open **[https://thinkes.github.io/llmray/](https://thinkes.github.io/llmray/)** — nothing to install, works on Windows / macOS / Linux / mobile, automatically loads the latest calibrated `bank.v1.json.gz`, and runs 100% locally in your browser (zero data leaves your device).

---

### Scenario 1: Zero-Go Install & Self-Check Inside IDE Chat (No API Key Needed)

**No Go toolchain required** — install precompiled native binaries (`llmray.exe` on Windows, `llmray` on macOS/Linux) plus the Antigravity MCP App plugin in one command, or grab an archive directly from [GitHub Releases](https://github.com/thinkes/llmray/releases):

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/thinkes/llmray/main/scripts/install.ps1 | iex
```

**macOS / Linux:**
```bash
curl -fsSL https://raw.githubusercontent.com/thinkes/llmray/main/scripts/install.sh | bash
```

*(Building from source with Go: `make install-plugin`.)*

Once installed, open any new conversation in Antigravity and say:
- `"Run LLMRay to inspect your current model's real behavioral fingerprint"` → auto-runs a stealth self-test and renders the **inline interactive 3-tab card**.
- `"Open the LLMRay workbench panel"` → opens the side-pane UI where you can trigger self-tests, paste external web replies, or audit third-party APIs.

**Keep model signatures fresh without reinstalling the binary / MCP server:**
```bash
llmray update-bank
```
This pulls only the latest ~18 KB `bank.v1.json.gz` into `~/.llmray/bank.v1.json.gz`, which both the CLI and MCP plugin automatically prioritize on next startup.

For **Claude Code / Claude Desktop / Cursor / Codex** (generic MCP clients), point your MCP config at the downloaded `llmray` / `llmray.exe`:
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

### Scenario 2: Inspect Any Web Chat (ChatGPT / Claude.ai / Gemini Web)

**Option A — Zero-Dependency Local Web UI (Easiest):**
```bash
./bin/llmray ui
# Open http://127.0.0.1:8787 (100% local, zero data sent anywhere)
```
Click **Copy Stealth Probe** → paste into a **brand-new blank web chat** → copy the model's JSON reply back into the UI → view the interactive diagnosis & export an SVG card.

**Option B — Pure CLI Copy-Paste:**
```bash
# 1. Generate a stealth probe and copy it to macOS clipboard
./bin/llmray probe --shell stealth | pbcopy

# 2. Paste into a fresh web chat, copy the model's JSON reply, then evaluate locally:
pbpaste | ./bin/llmray paste --claimed "Claude Opus 4.6" --svg report.svg
```

---

### Scenario 3: Audit a Third-Party API / Relay Before Topping Up

```bash
# Quick anti-cheat check (bare probe vs. camouflaged business probe)
./bin/llmray check \
  --base-url https://relay.example.com/v1 \
  --key "$API_KEY" \
  --model claude-opus-4-6 \
  --canary \
  --svg canary_report.svg

# Full deep audit: 8-round mixed-pool BIC decomposition + 4k/32k/64k long-context ladder + billing inflation check
./bin/llmray check \
  --base-url https://relay.example.com/v1 \
  --key "$API_KEY" \
  --model claude-opus-4-6 \
  --rounds 8 \
  --ladder 4k,32k,64k \
  --svg full_audit.svg \
  --json full_audit.json
```

If auditing through **OpenRouter**, you can pin a specific upstream provider to verify its behavior directly:
```bash
./bin/llmray check \
  --base-url https://openrouter.ai/api/v1 \
  --key "$OPENROUTER_API_KEY" \
  --provider Anthropic \
  --model anthropic/claude-opus-4.6
```

---

### Scenario 4: Track Silent Official Upgrades & Catch A/B Rollouts

```bash
# 1. Collect official baseline samples (auto-runs A/B rollout purity test at the end)
./bin/llmray collect \
  --proto openai --base-url https://openrouter.ai/api/v1 \
  --key "$OPENROUTER_API_KEY" --provider Anthropic \
  --model anthropic/claude-opus-4.6 --name "Claude Opus 4.6" \
  --family claude --tier frontier-reasoning \
  --runs 30 --out data/snapshots/claude-opus-4-6.jsonl

# 2. Or record replies from a subscription/web model without an API key (always use a fresh chat per run!)
pbpaste | ./bin/llmray record \
  --model gemini-4-neon --name "Gemini 4 Neon" \
  --family gemini --tier frontier-reasoning \
  --source official-web --out data/snapshots/gemini-4-neon.jsonl

# 3. Check whether a single batch is contaminated by an A/B rollout (e.g. 70/30 split) and split clusters if detected
./bin/llmray diff --purity data/snapshots/gemini-4-neon.jsonl --split-dir data/split_review

# 4. Compare Week 1 vs. Week 2 batches (exact two-sample permutation test) to catch silent backend swaps
./bin/llmray diff --base data/snapshots/neon-w1.jsonl --target data/snapshots/neon-w2.jsonl

# 5. Calibrate a portable bank (keeps chronological snapshots + merges with default placeholders)
./bin/llmray calibrate \
  --in data/snapshots/ \
  --out data/bank.v1.json.gz \
  --keep-snapshots --merge-default --split-dir data/split_review

# 6. Inspect drift across historical snapshots stored inside a bank
./bin/llmray diff --bank data/bank.v1.json.gz --model gemini-4-neon
```

> Once `data/bank.v1.json.gz` exists, both the CLI and MCP server auto-discover and load it by default (override anytime with `--bank <path>` or `LLMRAY_BANK`).

---

### Scenario 5: Build the Serverless Static WebAssembly Page

```bash
make wasm
# Outputs dist/web/index.html, dist/web/llmray.wasm, dist/web/wasm_exec.js — host on any static CDN / GitHub Pages
```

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

## Contributing Official Model Snapshots

PRs adding clean, official-provider snapshots (especially for **Claude 4.x**, **DeepSeek**, **Qwen**, **GLM**, and newly launched frontier models) are warmly welcome:
1. Always collect from an **official first-party endpoint** (or OpenRouter with `--provider <OfficialVendor>` and `allow_fallbacks: false`), never through third-party relays.
2. Collect **15–40 stateless, zero-history runs** per model at default temperature.
3. Run `./bin/llmray diff --purity <file.jsonl>` to confirm the batch is uncontaminated before opening a PR.

---

## Acknowledgments & Prior Art

LLMRay stands on the shoulders of awesome academic research and open-source work in LLM behavioral fingerprinting, relay verification, and agent UI protocols. Huge thanks to the authors and maintainers of:

- **[LLMmap](https://github.com/pasquini-dario/LLMmap)** (`pasquini-dario`) — foundational research on active black-box LLM fingerprinting across unknown prompts and wrappers.
- **One Token Is Enough / PAMELA** (*arXiv:2607.10252*) and its open-source implementations — **[OneTokenIsEnough](https://github.com/PhaerisWakfu/OneTokenIsEnough)** (`PhaerisWakfu`), **[llm-fingerprint-detector](https://github.com/ToseaAI/llm-fingerprint-detector)** (`ToseaAI`), **[recognize-LLM-by-fingerprint](https://github.com/dglory/recognize-LLM-by-fingerprint)** (`dglory`), and **[ai-model-fingerprint](https://github.com/qqqqqf-q/ai-model-fingerprint)** (`qqqqqf-q`) — for proving how remarkably stable and discriminative single-token & numeric-bias distributions are across LLMs.
- **[ccfingerprint](https://github.com/HoneyMeta/ccfingerprint)** (`HoneyMeta`) — for pioneering practical capability probes, seeded anti-memorization IQ downgrade checks, and developer-friendly verification workflows.
- **[veridrop](https://github.com/canarybyte/veridrop)** (`canarybyte`), **[llm-relay-verifier](https://github.com/jimmyallinai/llm-relay-verifier)** (`jimmyallinai`), **[verityprobe](https://github.com/wans10/verityprobe)** (`wans10`), **[llm-verify](https://github.com/mintesnot-teshome/llm-verify)** (`mintesnot-teshome`), and **[fpverify](https://github.com/Mohamed7415/fpverify)** (`Mohamed7415`) — for advancing relay protocol auditing, token-billing reconciliation, and behavioral verification across the community.
- **[Model Context Protocol & MCP Apps (SEP-1865)](https://github.com/modelcontextprotocol/ext-apps)** — for making rich, sandboxed interactive diagnostic cards natively possible inside IDE chats.

---

## Disclaimer & License

> **Statistical Disclaimer:** LLMRay's attributions, drift alerts, and effort scores are probabilistic inferences based on observed behavioral distributions. They are intended solely for engineering diagnostics, quality monitoring, and research—not as definitive legal or forensic proof against any model provider or API vendor. All local CLI, MCP, and browser WASM computations run strictly on your own device without transmitting your prompts or API keys to any LLMRay backend.

Released under the [MIT License](./LICENSE).
