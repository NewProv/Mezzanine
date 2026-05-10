# Mezzanine

[![tests](https://github.com/NewProv/Mezzanine/actions/workflows/test.yml/badge.svg)](https://github.com/NewProv/Mezzanine/actions/workflows/test.yml)
[![license](https://img.shields.io/github/license/NewProv/Mezzanine)](LICENSE)

> A level above the floor that gives you a clear view of everything below.

Mezzanine is a read-only, cross-platform inventory of every AI/LLM artifact on your machine: local models, AI-aware CLIs, IDE/agent configurations, MCP servers, SDK installs in your projects, API-key presence, GPU + CUDA stack. Think of it as WizTree, but for your AI tooling.

**Status**: v0.1 — static-view scope complete. Single static Go binary per OS.

## Goals

- One command, one HTML/JSON report, covering Windows / macOS / Linux.
- Read-only, no telemetry, no network beyond `localhost`.
- Plugin-style detectors — adding a new tool is a one-file change.
- API-key safety: detect *presence*, never *values*.

## What it inventories

| Category | Examples |
|---|---|
| **Models** | Ollama, LM Studio, HuggingFace cache, GPT4All, Jan, ComfyUI / A1111 / Forge / SD.Next / Fooocus / InvokeAI (with full LoRA / VAE / ControlNet visibility) |
| **CLIs** | claude, gemini, codex, aider, llm, ollama, huggingface-cli, sgpt, fabric, mods, lms, cursor, ... |
| **Agents / IDEs** | Claude Code, Cursor, Cline, Continue.dev, Windsurf, Aider |
| **MCP servers** | Unified across Claude Code, Claude Desktop, Cursor, Continue, Cline, Windsurf — deduplicated |
| **SDKs** | anthropic, openai, langchain, llama-index in Python venvs and Node `node_modules` |
| **API keys** | env vars + `.env` files + shell rc — names only, **never values** |
| **Hardware** | NVIDIA / AMD / Apple Silicon GPU, VRAM, CUDA / cuDNN / TensorRT / ROCm / Metal versions |

See [`docs/DESIGN.md`](docs/DESIGN.md) for the full detector spec.

## Building

```sh
go build -o mezzanine ./cmd/mezzanine
```

Requires Go 1.22+.

## Running

```sh
mezzanine                    # terminal summary
mezzanine --json > scan.json # JSON report
mezzanine --html report.html # HTML report (planned)
```

## Status of detectors

| Detector | Implementation status |
|---|---|
| `models.ollama` | Working — uses `localhost:11434/api/tags` with filesystem fallback (TODO) |
| Everything else | Stubs / not yet implemented |

## License

MIT. See [LICENSE](LICENSE).

## Funding

Mezzanine is free, fully open source, every feature included. If it's useful, you can support development:

- **$2/mo** — "thanks, this saved me a Properties click"
- **$5/mo** — "I use this enough to want it maintained"
- **$20** one-time — "keep building it"

Sponsorship link: TBD (GitHub Sponsors / Polar / Ko-fi).
