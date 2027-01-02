# Changelog

All notable changes to **LLMRay** are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.3.0] - 2027-01-02

### Added
- **100% Empirically Calibrated 26-Model Reference Bank Across 9 Vendors** (`data/bank.v1.json.gz`, 16 KB, zero bootstrap placeholders):
  - Added 14 new first-party official models via OpenRouter provider pinning (**Anthropic**: `Claude Opus 5.6`, `Claude Sonnet 5.6`, `Claude Haiku 5.5`, `Claude Opus 4.6`, `Claude Sonnet 4.6`; **xAI**: `Grok 4.7`, `Grok 4.6`, `Grok 4.20`; **DeepSeek**: `DeepSeek V4 Pro`, `DeepSeek V4.1 Flash`; **Alibaba**: `Qwen 4 Max`; **Z.AI**: `GLM 5.4`; **Moonshot**: `Kimi K3.1 Pro`; **MiniMax**: `MiniMax M4`), joining the 12 existing **Google Gemini 4** and **OpenAI GPT-6+** models (`389` total stateless samples).
  - Single-turn Leave-One-Out Cross-Validation (26-way): **96.2%** 9-vendor family accuracy (`125/130`), **92.3%** exact model Top-1 (`120/130`, vs. `3.8%` random), **97.7%** Top-2, **99.2%** Top-3.
- **Automatic LOO-NLL Softmax Temperature Scaling & Family Posterior**:
  - `CalibrateFromSamplesWithOptions` automatically optimizes softmax temperature (`τ = 0.12`) via Leave-One-Out Negative Log-Likelihood minimization, cutting Expected Calibration Error (ECE) by nearly 10× and eliminating artificial probability dilution across large banks.
  - Added `top_family` and `top_family_posterior` fields to `scorer.Diagnosis`, surfaced on SVG cards, CLI, and MCP summaries.
- **Collection Helpers**:
  - Added `--id` canonical model ID flag to `llmray collect`.
  - Added `scripts/set_openrouter_key.sh` (silent local `chmod 600` key setup) and `scripts/collect_openrouter.sh` (first-party provider-pinned resumable OpenRouter batch collector).

### Changed
- **Plain-Language Web UI & Diagnostic Cards**: Rewrote `web/index.html`, SVG cards (`pkg/report/report.go`), and verdicts (`pkg/scorer/scorer.go`) into everyday Chinese with localized 24-topic labels and translated code habits, while keeping statistical metrics (`C(x)`, `σ`, `NLL`, `JSD`) neatly inside a collapsible technical details toggle.

### Fixed
- Fixed JSON extraction in `pkg/extract/extract.go` (`locateJSONObject`) so models that write reasoning scratchpads containing curly braces (e.g., `{a,e,i,o,u}` in `Claude Sonnet 4.6`) before the fenced JSON block are parsed cleanly with 100% reliability.

## [0.2.0] - 2027-01-01

### Added
- **Empirically Calibrated 12-Model Reference Bank** (`data/bank.v1.json.gz`):
  - Collected 180 stateless, zero-history official samples (`15` runs each) across **4 Antigravity Gemini 4 models** (`gemini-4-neon`, `gemini-4-carbon`, `gemini-4-helium`, `gemini-4-hydrogen`) and **8 official Codex GPT-6+ models** (`gpt-6.3-astra`, `gpt-6.2-astra`, `gpt-6.2-sol`, `gpt-6.1-terra`, `gpt-6.1-sol`, `gpt-6-astra`, `gpt-6-sol`, `gpt-6-luna`).
  - Single-turn Leave-One-Out Cross-Validation: **99.4%** cross-family accuracy (`179/180`), **82.8%** exact Top-1 accuracy across 12 sibling/frontier models (`149/180`), and **93.9%** Top-2 accuracy (`169/180`).
- **Rollout Purity & Cross-Period Drift Engine** (`pkg/bank/analysis.go`, `llmray diff`):
  - Shell-stratified column-permutation purity test (`llmray diff --purity`) to detect hidden A/B rollouts (e.g., 70/30 model splits) and optionally export split clusters (`--split-dir`).
  - Two-sample energy-distance permutation test (`llmray diff --base ... --target ...`) and bank snapshot timeline inspection (`llmray diff --bank ...`) to catch silent backend upgrades.
  - Multi-snapshot retention (`--keep-snapshots`) and incremental bank merging (`--merge-default`, `--base-bank`) in `llmray calibrate`.
- **Offline Recording & OpenRouter Provider Pinning**:
  - `llmray record` subcommand for recording replies from subscription/web models without an API key, with automatic shell detection and purity checks.
  - `--provider` flag on `collect` and `check` to pin OpenRouter requests to first-party providers (`provider.only` + `allow_fallbacks: false`) and log returned upstream provider/model metadata.
- **Zero-Go Distribution, Live Web App & Hot-Updatable Bank**:
  - `llmray update-bank` command to fetch the latest ~18 KB `bank.v1.json.gz` into `~/.llmray/bank.v1.json.gz` without reinstalling binaries or re-pulling MCP servers.
  - Dynamic `bank.v1.json.gz` loading in the zero-backend browser WebAssembly app (`cmd/wasm/main.go`, `web/index.html`) deployed to GitHub Pages (`https://thinkes.github.io/llmray/`).
  - Precompiled zero-dependency cross-platform Release workflow (Windows `amd64`/`arm64`, macOS `arm64`/`amd64`, Linux `amd64`/`arm64`) with OS-specific Antigravity MCP plugin packages, plus zero-Go one-line installers (`scripts/install.ps1` and `scripts/install.sh`) and CI workflow (`.github/workflows/ci.yml`).
- **Documentation**:
  - Bilingual documentation with English homepage (`README.md`) and Simplified Chinese mirror (`README.zh-CN.md`), concrete 5-scenario usage guide, differentiator matrix, statistical disclaimer, and open-source acknowledgments.

### Changed
- Expanded entity normalization in `pkg/extract/extract.go` to canonicalize laptop, smartphone, IDE, EV, hotel, coffee, and cloud sub-model variants cleanly across stealth shells.
- Lowered `go.mod` minimum toolchain directive from `1.27.5` to `1.22` for broad compatibility.
- Updated `Makefile`'s `install-plugin` and `wasm` targets to automatically bundle `data/bank.v1.json.gz`.

### Fixed
- Fixed Antigravity MCP server launch error (`fork/exec ${PLUGIN_ROOT}/bin/llmray: no such file or directory`) in `integrations/antigravity-plugin/mcp_config.json` by passing `${PLUGIN_ROOT}/bin/llmray` via `args` (`/usr/bin/env` on macOS/Linux, `cmd.exe /c` in Windows release bundles).

## [0.1.0] - 2026-12-31

### Added
- Initial pure-Go zero-dependency LLMRay engine (`pkg/probe`, `pkg/extract`, `pkg/bank`, `pkg/scorer`, `pkg/client`, `pkg/report`, `pkg/mcpserver`).
- Polymorphic stealth shells (`json_fixture`, `config_audit`, `ts_mock`) and bare canary differential (`--canary`).
- Dynamic-seed micro-reasoning effort traps (`t1`, `t2`, `t3`), inductive conformal open-set drift scoring, multi-round BIC pool decomposition (`--rounds`), stepped long-context ladder (`--ladder`), and local token-billing inflation audit.
- Native SEP-1865 MCP App server (`llmray mcp`), Antigravity plugin bundle (`integrations/antigravity-plugin/`), local web workbench (`llmray ui`), SVG diagnostic card renderer, and WebAssembly entry point (`cmd/wasm`).

[Unreleased]: https://github.com/thinkes/llmray/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/thinkes/llmray/releases/tag/v0.3.0
[0.2.0]: https://github.com/thinkes/llmray/releases/tag/v0.2.0
[0.1.0]: https://github.com/thinkes/llmray/commit/71e5092
