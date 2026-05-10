# Mezzanine — Design Doc (Static View, v0.1)

> **Mezzanine** — a level above the floor that gives you a clear view of everything below. The project's job is to be that overview floor for everything AI on your machine.

A WizTree-style local scanner that produces a single inventory of every AI/LLM artifact on a machine: local models, AI-aware CLIs, IDE/agent configurations, MCP servers, SDK installs in projects, API-key presence, GPU/runtime capability, and CUDA/cuDNN/TensorRT installs. Read-only, cross-platform, no telemetry, no network beyond `localhost`.

**Implementation**: Go, single static binary per OS (Windows / macOS / Linux, x86_64 + arm64).
**License**: MIT for the static scanner (this repo). Pro tier (live telemetry) lives in a separate proprietary repo.

---

## 1. Goals & non-goals

**Goals**
- One command, one HTML/JSON report, covering Win / macOS / Linux.
- Plugin-style detectors so adding a new tool (e.g. tomorrow's "ClaudeBox") is a one-file change.
- Read-only; never writes outside its own report directory.
- API-key safety: detect *presence*, never *values*.
- Complete in under ~30 s on a typical dev machine, ideally under 10 s.

**Non-goals (this version)**
- Live process activity, token/cost tracking, or workflow graphs (paid tier).
- Cloud sync, multi-machine federation.
- Modifying any tool's config (we observe, never write).
- Detecting tools running inside containers / VMs that aren't reachable from the host filesystem.

---

## 2. Detector contract

Every detector is a pure function: take a `Context`, return a typed `Result`. Errors are returned, not raised — one broken detector never aborts the scan.

```text
Detector {
  id            string                  // e.g. "models.ollama"
  category      enum                    // models | clis | agents | mcp | sdks | keys | hardware
  os_support    [windows, macos, linux]
  needs         {processes:[...], paths:[...]}   // declared upfront for audit
  detect(ctx)   -> Result | Error
}

Context {
  user_home, app_data, config_home, cache_home  // per-OS resolved
  scan_roots[]                                   // user-configurable for SDK scanning
  timeout_ms                                     // per-call budget, default 5000
}

Result {
  detector_id, found:bool, items:[...], warnings:[...], duration_ms
}
```

**Non-negotiables**
- Every external call (subprocess, HTTP) has a timeout.
- Detectors *declare* processes they invoke and paths they read (visible to user with `--explain`).
- API-key values are redacted at the parser level — they never enter the in-memory `Result` object, so they cannot leak into JSON/HTML by accident.

---

## 3. Path resolution and scan roots

### 3.1 Scan roots (where we look for projects, diffusion installs, standalone GGUF)

Aggressive defaults — Mezzanine should find things the user forgot they had.

| OS | Default scan roots | Skip list (always) |
|---|---|---|
| Windows | `C:\` (entire drive — see skip list) | `C:\Windows`, `C:\$Recycle.Bin`, `C:\System Volume Information`, `C:\Program Files\WindowsApps`, `C:\ProgramData\Microsoft`, `C:\ProgramData\Package Cache`, `C:\PerfLogs`, `C:\Recovery`, `C:\Boot`, `C:\hiberfil.sys`, `C:\pagefile.sys`, `C:\swapfile.sys`, anything with the system+hidden attributes |
| macOS | `$HOME` | `/System`, `/Library` (system, not user `~/Library`), `/private`, `/Volumes/*` (excl. user-mounted), `~/Library/Caches/com.apple.*`, `.Trash` |
| Linux | `$HOME` | `/proc`, `/sys`, `/dev`, `/run`, `/var`, `/snap`, `/tmp`, `.cache/mozilla`, `.cache/google-chrome` |

Additional drives (Windows: `D:\`, `E:\`...) are **opt-in via config**, not default. They get the same skip list pattern and a few extra heuristics (`$RECYCLE.BIN`, `System Volume Information`).

A `--root <path>` flag adds an ad-hoc scan root for one run without touching config.

**Universal walk skips** (all platforms, every scan root): `node_modules`, `.git`, `.svn`, `.hg`, `__pycache__`, `.venv/lib`, `venv/lib`, `.tox`, `target` (Rust/Maven), `dist`, `build`, `.next`, `.nuxt`, `.cache`, `.gradle`, `.m2`, `.cargo`.

**Performance budget for full-drive scan**: target under 30 s on a typical dev machine with an SSD. Achieved by:
- Project-root signal stops descent (`pyproject.toml`/`package.json` etc. — read manifest, don't recurse).
- Diffusion repo signal stops descent (the `models/` subtree is enumerated as a flat directory list, not walked recursively beyond depth 2 inside categories).
- Standalone GGUF detector only triggers on `*.gguf` / `*.safetensors` files over 100 MB to keep noise low.
- Concurrent walk with bounded worker pool (default 8 workers, configurable).

### 3.2 Per-OS logical paths (used by config/cache detectors)

Most AI tools defy platform conventions and just use `~/.toolname` everywhere. We support both.

| Logical | Windows | macOS | Linux |
|---|---|---|---|
| `home` | `%USERPROFILE%` | `$HOME` | `$HOME` |
| `app_data` (roaming) | `%APPDATA%` | `~/Library/Application Support` | `${XDG_CONFIG_HOME:-~/.config}` |
| `local_data` | `%LOCALAPPDATA%` | `~/Library/Application Support` | `${XDG_DATA_HOME:-~/.local/share}` |
| `cache` | `%LOCALAPPDATA%` | `~/Library/Caches` | `${XDG_CACHE_HOME:-~/.cache}` |
| `shell rc candidates` | `$PROFILE` (PowerShell), `cmd` AutoRun | `~/.zshrc`, `~/.bash_profile`, `~/.profile` | `~/.bashrc`, `~/.zshrc`, `~/.profile` |

WSL note: if running inside WSL, scan only Linux-side. We *flag* `/mnt/c` presence but don't crawl it (different host, different report). Vice versa from Windows — Mezzanine on Windows does not enter WSL distros.

---

## 4. Detectors — full spec

For each: discovery method, locations, parser, fields extracted, edge cases.

### 4.1 `models.ollama`

| Aspect | Details |
|---|---|
| **Primary discovery** | HTTP API at `http://127.0.0.1:11434/api/tags` (cleanest — returns name, size, modified, digest, family, parameter_size, quantization). |
| **Fallback** | Walk filesystem if server is down. |
| **Default model dir** | Win `%USERPROFILE%\.ollama\models`, macOS/Linux `~/.ollama/models`. |
| **Override** | `OLLAMA_MODELS` env var. |
| **Layout** | `manifests/registry.ollama.ai/library/<name>/<tag>` (JSON), `blobs/sha256-<hash>` (GGUF data). Manifests reference blobs by digest; sum referenced blob sizes for true size. |
| **Fields** | `name`, `tag`, `size_bytes`, `quantization`, `parameter_size`, `family`, `modified_at`, `digest`. |
| **Edge cases** | Multiple tags share blobs (dedupe by digest, not by tag). Server-side override of model dir not visible from filesystem alone. Windows installer sometimes splits app (`%LOCALAPPDATA%\Programs\Ollama`) and models (`%USERPROFILE%\.ollama`) — the latter is what we want. |

### 4.2 `models.lmstudio`

| Aspect | Details |
|---|---|
| **Primary discovery** | LM Studio CLI `lms ls --json` if installed (newer versions). |
| **Fallback** | Filesystem walk for `*.gguf` / `*.mlx` files under model dir. |
| **Default model dir** | All OSes: `~/.lmstudio/models/<publisher>/<repo>/<file>` (newer); older: `~/.cache/lm-studio/models/...`. Both checked. |
| **Override** | App-level setting in `~/.lmstudio/settings.json` — parse if present. |
| **Fields** | `publisher`, `repo`, `filename`, `size_bytes`, `format` (gguf/mlx), `quantization` (parsed from filename, e.g. `Q4_K_M`). |
| **Edge cases** | LM Studio sometimes co-locates with HF cache layouts; deduplicate by absolute path. MLX-format models on Apple Silicon only. |

### 4.3 `models.huggingface`

| Aspect | Details |
|---|---|
| **Primary discovery** | In-process Go cache parser. No external dependencies. |
| **Optional fallback** | `--use-hf-cli` flag delegates to `huggingface-cli scan-cache --quiet` for users who want canonical-tool comparison. Disabled by default. |
| **Cache root** | `${HF_HOME:-~/.cache/huggingface}/hub` on macOS/Linux; `%USERPROFILE%\.cache\huggingface\hub` on Win. Also honor `HUGGINGFACE_HUB_CACHE` (older alias). |
| **Layout** | `hub/models--<org>--<repo>/`<br>&nbsp;&nbsp;`snapshots/<commit>/<files>` — symlinks (Linux/macOS) or junctions (Windows) to:<br>&nbsp;&nbsp;`blobs/<sha>` — actual data<br>&nbsp;&nbsp;`refs/main` — pointer to commit hash |
| **Algorithm** | 1. List `models--*` directories. 2. For each, read `refs/` to find current revision. 3. For each `snapshots/<commit>/<file>`, `os.Lstat` to get the link target, resolve to `blobs/<sha>`, record (file, blob, size). 4. Dedupe by blob path — every blob counted once for total. 5. Per-model size = sum of distinct blobs referenced by that model's snapshots. |
| **Fields** | `repo_id` (org/name), `revision`, `size_on_disk`, `last_accessed`, `last_modified`, `nb_files`, `kind` (model/dataset/space — directory prefix is `models--`/`datasets--`/`spaces--`). |
| **Edge cases** | Windows junctions: use `os.Readlink` (Go 1.23+ supports junctions), or `GetFinalPathNameByHandleW` via `golang.org/x/sys/windows`. Datasets and spaces share the cache — categorize separately, don't conflate with models. Stale snapshots without a `refs/` entry should be reported as "orphaned" (real disk usage, no longer referenced). |

### 4.4 `models.standalone_gguf`

| Aspect | Details |
|---|---|
| **Discovery** | User-configured roots only (default: empty). Walk for `*.gguf`, `*.safetensors`, `*.bin` over a configurable size threshold (default 100 MB). |
| **Fields** | `path`, `size_bytes`, `format`, `quantization` (if parseable). |
| **Edge cases** | Don't recurse into Ollama / LM Studio / HF dirs (already covered). Skip `.git`, `node_modules`, `__pycache__`. |

### 4.5 `models.gpt4all`, `models.jan`

| Tool | Locations |
|---|---|
| GPT4All | Win `%LOCALAPPDATA%\nomic.ai\GPT4All\`, macOS `~/Library/Application Support/nomic.ai/GPT4All/`, Linux `~/.cache/gpt4all/`. |
| Jan | All OSes: `~/jan/models/` (configurable in app — read `~/jan/settings.json` if present). |

Both: list `*.gguf` files with size + filename-derived quantization. **Verify exact paths on real installs before shipping** — these vendors rename dirs across versions.

### 4.6 `models.diffusion` (ComfyUI / A1111 / Forge / Fooocus / SD.Next / InvokeAI)

Diffusion stacks ship as git-cloned repos with deep, asset-heavy `models/` subtrees. LoRAs alone routinely number in the hundreds. Mezzanine surfaces all of it but presents it tiered: each diffusion install collapses to one row showing total size + counts; expanding shows per-category subtotals; expanding a category lists individual files.

**Discovery**: search scan roots for repo-signature files (depth limit 4 from each scan root, but skip system dirs — see §3.1).

| Project | Signature | Model subdirs (relative to repo root) |
|---|---|---|
| ComfyUI | `main.py` + `comfy/` dir | `models/checkpoints`, `models/loras`, `models/vae`, `models/controlnet`, `models/clip`, `models/clip_vision`, `models/upscale_models`, `models/embeddings`, `models/hypernetworks`, `models/unet`, `models/diffusion_models`, `models/text_encoders`, `models/style_models`, `models/gligen`, `models/photomaker`, `models/ipadapter` |
| Automatic1111 | `webui.py` + `modules/` | `models/Stable-diffusion`, `models/Lora`, `models/VAE`, `models/ControlNet`, `models/ESRGAN`, `models/GFPGAN`, `models/LDSR`, `models/hypernetworks`, `embeddings/` |
| Forge | A1111-shaped (`webui.py`) but with `modules_forge/` | Same as A1111 + `models/svd` |
| SD.Next | A1111-fork: `launch.py` + `modules/sd_*` | A1111-shaped, plus `models/Reference` |
| Fooocus | `launch.py` + `modules/launch_util.py` (project-specific) | `models/checkpoints`, `models/loras`, `models/vae`, `models/upscale_models`, `models/inpaint`, `models/prompt_expansion` |
| InvokeAI | `invokeai-web` script + `invokeai/` package | `models/sd-1`, `models/sd-2`, `models/sdxl`, `models/flux`, `models/lora`, `models/vae`, `models/controlnet`, `models/text_encoder` |

**Per-asset extraction**: for each file in a model subdir, capture filename, size, format (`.safetensors`/`.ckpt`/`.pt`/`.bin`/`.gguf`), and best-effort metadata. For `.safetensors`, the first 8 bytes are a little-endian header length, followed by a JSON header — cheap to parse and yields model architecture, base model, trained-on tags. Useful for "which SDXL LoRAs do I have?" queries without opening files in an external tool.

**Output structure**:
```
diffusion_install:
  path: D:/AI/ComfyUI
  flavor: comfyui
  total_size_bytes: 187_456_789_123
  total_files: 412
  categories:
    checkpoints:  { count: 14,  size: 92_000_000_000, files: [...] }
    loras:        { count: 287, size: 41_000_000_000, files: [...] }
    vae:          { count: 8,   size: 1_200_000_000,  files: [...] }
    ...
```

**HTML rendering**: each diffusion install renders as a collapsed treemap node. Click → expand to per-category subtotals. Click a category → flat sortable table of files in that category. Default state: collapsed.

**Edge cases**:
- Symlinked model directories (common — users symlink `models/loras` to a network drive). Resolve symlinks once, follow, but flag in output that the data lives elsewhere.
- Multiple diffusion installs sharing the same `models/` via symlink — dedupe by canonical path so the same blob isn't double-counted in totals.
- ComfyUI's `extra_model_paths.yaml` lets users register external model dirs. Parse it if present and include those dirs in the install's inventory (annotated as "external path").
- Workflow JSON files in ComfyUI (`user/default/workflows/*.json`) are tiny but proliferate — count them separately, don't bloat the file list.

### 4.7 `models.text_gen_webui` (oobabooga), `models.koboldcpp`

Similar to diffusion: detect repo signature, enumerate `models/` directory.

---

### 4.8 `clis` — AI-aware CLIs on PATH

Single detector iterating a known list. For each: locate via `where` (Win) / `command -v` (Unix), capture binary path, run `<cmd> --version` with 3 s timeout, capture first line of stdout.

| Binary | Project | Notes |
|---|---|---|
| `claude` | Anthropic Claude Code | Also check `~/.claude/` for install metadata |
| `gemini` | Google gemini-cli | |
| `codex` | OpenAI Codex CLI | |
| `aider` | aider-chat | |
| `llm` | Simon Willison's `llm` | Also enumerate `llm plugins` and `llm models` if found |
| `ollama` | Ollama | Version helps determine API compatibility |
| `huggingface-cli`, `hf` | HF Hub CLI | |
| `sgpt` | shell-gpt | |
| `mods` | Charm `mods` | |
| `fabric` | Daniel Miessler's fabric | |
| `chatblade` | chatblade | |
| `lms` | LM Studio CLI | |
| `cursor` | Cursor (CLI launcher) | |
| `windsurf` | Windsurf | |
| `code` | VS Code | Not AI itself, but host of many AI extensions — see 4.9 |

**Edge cases**: `llm` shadows the system on some installs; capture full path. Windows: prefer `Get-Command` over `where.exe` (which can return false positives from `cmd.exe` builtins). On Unix, follow symlinks once to get real binary path.

---

### 4.9 `agents` — IDE / agent configurations

Each entry parses tool-specific config to extract installed status, version, and any user-configured agents/profiles.

#### `agents.claude_code`
- Locations (all OSes): `~/.claude/`, `~/.claude.json`, `~/.claude/settings.json`, `~/.claude/settings.local.json`, `~/.claude/projects/<hash>/`, `~/.claude/agents/`, `~/.claude/skills/`, `~/.claude/commands/`, `~/.claude/plugins/`.
- Extract: configured agents, slash commands, hooks, plugin list, project sessions count, MCP block (passed to MCP detector).
- Versions: from `~/.claude/.version` if present, else from `claude --version`.

#### `agents.cursor`
- Settings: Win `%APPDATA%\Cursor\User\settings.json`; macOS `~/Library/Application Support/Cursor/User/settings.json`; Linux `~/.config/Cursor/User/settings.json`.
- Global storage: same parent + `globalStorage/`.
- MCP: `~/.cursor/mcp.json` (global) + per-project `.cursor/mcp.json` discovered during SDK scan.
- Extract: configured AI provider, custom modes, rules files (`~/.cursor/rules/` and project `.cursorrules`).

#### `agents.continue_dev`
- Config: `~/.continue/config.json` or `~/.continue/config.yaml`.
- Extract: model providers, slash commands, context providers.

#### `agents.cline` (VS Code extension)
- Lives in VS Code globalStorage: `<vscode-config>/User/globalStorage/saoudrizwan.claude-dev/`.
- Extract: provider, custom instructions, MCP block.

#### `agents.windsurf`
- Codeium IDE; mirrors Cursor's layout under `Windsurf/` instead of `Cursor/`.

#### `agents.aider`
- `~/.aider.conf.yml` (global); per-project `.aider.conf.yml` discovered during SDK scan.
- History: `~/.aider.input.history`, `~/.aider.chat.history.md` (presence + size only, never content).

#### `agents.zed`, `agents.vscode_copilot`, `agents.jetbrains_assistant`
- Optional in v0.1; stub interface ready.

**Edge cases**: VS Code variants (Code, Code Insiders, Cursor, Windsurf, VSCodium) all use the same directory schema with different parent names — factor a shared "VS Code-shaped IDE" detector.

---

### 4.10 `mcp` — MCP server inventory across clients

MCP configs are duplicated across many clients. Goal: produce one unified list, annotated with "configured in: [Claude Code, Cursor, Claude Desktop]".

Sources:

| Client | Config location |
|---|---|
| Claude Code | `~/.claude/settings.json` (`mcpServers` block), per-project `.mcp.json` |
| Claude Desktop | Win `%APPDATA%\Claude\claude_desktop_config.json`; macOS `~/Library/Application Support/Claude/claude_desktop_config.json`; Linux `~/.config/Claude/claude_desktop_config.json` |
| Cursor | `~/.cursor/mcp.json` (global), `.cursor/mcp.json` (project) |
| Continue.dev | embedded in `~/.continue/config.json` |
| Cline | embedded in VS Code globalStorage config |
| Windsurf | mirror of Cursor |

**Dedup key**: SHA-256 of `command + args[] + env-keys-sorted` (env values not included — same server with different secrets is the same server). Detector extracts unique servers and lists where each appears.

**Fields per server**: `name`, `command`, `args[]`, `env_keys[]` (names only), `transport` (stdio / sse / http), `clients[]` (where configured), `status` (configured / unreachable — but reachability is a *live* check, deferred to paid tier; v0.1 just shows configured).

**Edge cases**: HTTP/SSE servers have URLs instead of commands — different dedup. Some clients support `disabled: true` flag — preserve. Path expansion: `~` and env vars in command/args must be resolved consistently.

---

### 4.11 `sdks` — AI SDKs in user projects

This is the only detector that walks beyond known config dirs. Performance budget is the binding constraint.

**Scan roots**: configurable. Defaults: `~/projects`, `~/code`, `~/dev`, `~/repos`, `~/src`, `~/work`, `~/Documents/GitHub`, plus the current working directory. On Windows additionally check `D:\` user-named dirs (the user's primary work drive in our case).

**Algorithm** (depth-limited BFS, max depth 5):
1. At each directory, check for project-root signals: `package.json`, `pyproject.toml`, `requirements*.txt`, `Pipfile`, `pixi.toml`, `uv.lock`, `poetry.lock`, `Cargo.toml`, `go.mod`.
2. If signal found, *do not descend further*. Read the signal file, extract dependency list. Done.
3. Skip: `node_modules`, `.git`, `.venv/lib`, `venv/lib`, `__pycache__`, `target`, `dist`, `build`, `.next`, `.cache`, `.tox`.
4. Symlinks: follow once, track visited inodes to avoid loops.

**Python packages of interest**:
`anthropic`, `openai`, `google-generativeai`, `google-genai`, `mistralai`, `cohere`, `groq`, `together`, `replicate`, `ollama`, `langchain*`, `llama-index*`, `llamaindex`, `autogen-agentchat`, `pyautogen`, `crewai`, `instructor`, `dspy-ai`, `guidance`, `semantic-kernel`, `haystack-ai`, `litellm`.

**Node packages of interest**:
`@anthropic-ai/sdk`, `openai`, `@google/generative-ai`, `@google/genai`, `@mistralai/mistralai`, `cohere-ai`, `groq-sdk`, `replicate`, `ollama`, `ai` (Vercel AI SDK), `langchain`, `@langchain/*`, `llamaindex`, `@llamaindex/*`.

**Output per project**: `path`, `language`, `manifest_file`, `ai_packages[]` (name + version + locked-or-declared).

**Edge cases**: monorepos (multiple `package.json`); pnpm workspaces; declared-but-not-installed deps (we report declared since installation state requires `node_modules` walk we want to avoid). For installed-vs-declared distinction in Python, prefer `<venv>/lib/python*/site-packages/<pkg>-<ver>.dist-info/METADATA` over manifests — but only if a venv is found at the project root (don't recurse into it).

---

### 4.12 `keys` — API key presence (NEVER values)

**The contract**: this detector returns variable *names* and *file references*, never values. Redaction happens at the parser layer, before data enters the result object. Reviewable in code via single function with explicit redaction tests.

**Sources**:

1. **Process env vars** at scan time: enumerate, filter to known patterns (`*_API_KEY`, `*_API_TOKEN`, `*_TOKEN`, plus a known-list including `HF_TOKEN`, `HUGGINGFACE_TOKEN`, `REPLICATE_API_TOKEN`). Store name + `present: true`. Value never read into memory.

2. **Shell rc files**: grep for assignment patterns (`export FOO=`, `setx FOO`, PowerShell `$env:FOO=`). Capture file path + line number + variable name. Value substring is replaced with `<redacted>` *before* the line is stored.

3. **`.env` files** found during SDK scan: list filename + variable names defined. Value never read.

**Known providers list**: ANTHROPIC, OPENAI, GOOGLE / GEMINI, MISTRAL, COHERE, GROQ, XAI, DEEPSEEK, TOGETHER, REPLICATE, FIREWORKS, PERPLEXITY, HUGGINGFACE / HF, AZURE_OPENAI, AWS (Bedrock signals: AWS_ACCESS_KEY_ID present + bedrock SDK in some project), OPENROUTER, NVIDIA (NIM).

**Out of scope**: macOS Keychain, Windows Credential Manager, `pass`, 1Password CLI — too invasive, would require user permission and is paid-tier territory.

---

### 4.13 `hardware` — GPU, runtime, and ML stack capability

Combines live GPU probing with installed-runtime inventory. Two sub-results: `gpu` (devices) and `stacks` (CUDA / cuDNN / TensorRT / ROCm / Metal / Vulkan).

**GPU probing**

| OS | Probe | Captures |
|---|---|---|
| All | `nvidia-smi --query-gpu=name,memory.total,memory.free,driver_version,compute_cap --format=csv,noheader,nounits` | NVIDIA device list, VRAM, driver, CC |
| Linux | `rocm-smi --showproductname --showmeminfo vram --json` | AMD ROCm devices |
| macOS | `sysctl -n machdep.cpu.brand_string`, `system_profiler SPDisplaysDataType -json` | Apple Silicon detection, GPU core count, unified memory, Metal version |
| Win | `Get-CimInstance Win32_VideoController` (PS, fallback) | All video adapters when nvidia-smi is absent |

**ML runtime stacks** — what's actually *installed*, not just what GPUs are present.

| Stack | Windows | Linux | macOS |
|---|---|---|---|
| CUDA Toolkit | `C:\Program Files\NVIDIA GPU Computing Toolkit\CUDA\v*\` — each `v<ver>` dir is a parallel install. Read `version.json` if present. | `/usr/local/cuda*` (each is a version), `/opt/cuda*`. `nvcc --version` for active. | n/a |
| CUDA Driver libraries | `cudart64_*.dll` on `%PATH%` | `libcudart.so.*` via `ldconfig -p` | n/a |
| cuDNN | `<CUDA install>\bin\cudnn64_*.dll`; standalone `C:\Program Files\NVIDIA\CUDNN\` | `<CUDA install>/lib64/libcudnn.so.*` or `/usr/lib/x86_64-linux-gnu/libcudnn*` | n/a |
| TensorRT | `C:\Program Files\NVIDIA Corporation\TensorRT-*\` | `/opt/tensorrt*`, `/usr/local/tensorrt*` | n/a |
| Triton (NVIDIA) | n/a (Linux/Docker only realistically) | `/opt/tritonserver*`; check `tritonserver --version` | n/a |
| ROCm | n/a | `/opt/rocm*`; `rocm-smi --version` | n/a |
| oneAPI / Intel GPU | `C:\Program Files (x86)\Intel\oneAPI\` | `/opt/intel/oneapi/` | n/a |
| Metal | n/a | n/a | Implicit on macOS — capture `MetalVersion` from `system_profiler` |
| Vulkan | `vulkaninfo --summary` if installed | Same | Same (MoltenVK) |

**Per-CUDA-install fields**: `version`, `path`, `is_in_path` (whether bin dir is on PATH), `cudnn_version` (if a cuDNN sits next to it), `nvcc_version` (from running `nvcc --version`).

**Cross-references with models**:
- If NVIDIA GPU + Ollama present, flag VRAM vs largest Ollama model (helpful: "your 7B Q4 fits comfortably; the 70B will spill to RAM/disk").
- If Apple Silicon + LM Studio MLX models present, note Metal accel is available.

**Also reported**: total RAM, CPU model + cores, OS version, kernel/build, machine arch.

**Edge cases**:
- Multiple CUDA versions installed side-by-side (common on dev machines) — list all, mark which one `nvcc` resolves to.
- WSL: NVIDIA GPU is visible from inside WSL via passthrough drivers but no full CUDA toolkit by default; report what's actually installed inside the WSL distro, not the host.
- nvidia-smi can hang if the driver is in a bad state — strict 5 s timeout, fall back to filesystem detection.

---

## 5. Output

### 5.1 Schema (JSON)

```json
{
  "schema_version": "0.1",
  "scan": {
    "started_at": "2026-05-10T12:34:56Z",
    "duration_ms": 8420,
    "host": {"os": "windows", "os_version": "10.0.19045", "arch": "x86_64"},
    "tool_version": "0.1.0"
  },
  "summary": {
    "models_total_bytes": 167234567890,
    "models_count": 42,
    "clis_count": 7,
    "agents_count": 3,
    "mcp_servers_unique": 12,
    "projects_with_ai_sdks": 9,
    "api_keys_in_env": 4
  },
  "detectors": {
    "models.ollama":   { "found": true, "items": [...], "warnings": [] },
    "models.lmstudio": { "found": true, "items": [...], "warnings": [] },
    "...":             {  }
  },
  "errors": [
    { "detector": "models.huggingface", "message": "huggingface-cli timed out after 5s, used filesystem fallback" }
  ]
}
```

### 5.2 HTML report

Single self-contained file, no CDN dependencies (offline-readable, emailable).

Sections, top to bottom:
1. **Header** — host info, scan time, tool version.
2. **At-a-glance cards** — total model bytes, model count, # of CLIs, # of agents, # of MCP servers, # of projects with AI SDKs.
3. **Models** — sortable table (name, host, format, quant, size); collapsible treemap of disk usage by host then model. WizTree-style square treemap.
4. **CLIs & agents** — table with version + binary path.
5. **MCP servers** — unified list, with "configured in" chips per row.
6. **Projects** — list grouped by scan root, AI packages shown per project.
7. **Hardware** — GPU/CPU/RAM card.
8. **API keys** — names only, with source location (env / file).
9. **Diagnostics** — errors, warnings, detectors that returned nothing.

### 5.3 Terminal output

Default: 20-line summary. `--full` prints categorized lists. `--json` writes JSON to stdout. `--html PATH` writes HTML to disk. `--explain` lists every path read and process invoked (audit mode).

---

## 6. Performance & safety

**Performance**:
- All detectors run concurrently. Total scan time = max(detector time) + small overhead.
- Disk-walking detectors (`sdks`, `models.standalone_gguf`, `models.diffusion`) cap at 200 ms per directory budget; if exceeded, log a warning and continue siblings.
- Cache the previous scan in `<cache>/ai-inventory/last-scan.json`; `--diff` shows what changed.

**Safety**:
- Read-only by construction. Write surfaces: only the report path (configurable, `~/Documents/ai-inventory-report.html` default) and the cache file.
- Network: only `localhost`. Ollama API + future paid features. No outbound calls to external services.
- Subprocess invocations: declared in detector metadata, listed by `--explain`. All have timeouts and stderr capture.
- API keys: redaction is a unit-tested invariant (test: scan a fixture rc file, assert that no value appears in the result tree).

---

## 7. Test strategy

**Fixture-based**: a `fixtures/` tree per OS that mimics a real install (fake `.ollama/manifests/*` JSON, fake `.lmstudio/models/*.gguf` zero-byte files, fake `.cursor/mcp.json`, etc.). Each detector has a fixture and a snapshot of expected output.

**Integration runs**: a `make test-real` target runs against the developer's actual machine and compares against a manually curated baseline — manual check, not assertion.

**Cross-OS in CI**: GitHub Actions matrix (windows-latest / macos-latest / ubuntu-latest). Fixtures only — real-tool integration is local.

**Redaction tests**: a fixture rc file containing `export OPENAI_API_KEY=sk-real-looking-value`. Test asserts `sk-real-looking-value` does not appear anywhere in the produced JSON or HTML.

---

## 8. Decisions taken (was: open questions)

| Decision | Resolution |
|---|---|
| Language | **Go**. Single static binary per OS/arch, no runtime install for end users. |
| Project name | **Mezzanine** (CLI: `mezzanine` or short `mz`). |
| License | **MIT** for static scanner (this repo). Pro tier proprietary in a separate private repo. See §10. |
| Windows default scan root | `C:\` with skip list (see §3.1). Other drives are opt-in via config or `--root`. |
| HuggingFace cache | **Parse in-process in Go**. `--use-hf-cli` opt-in fallback. |
| Diffusion coverage | **In v0.1**, full LoRA/VAE/ControlNet/etc. enumeration, condensed by default in HTML (collapsed treemap nodes). |

### Still open / nice-to-have for later

- CLI flag surface (`mz scan`, `mz scan --html`, `mz diff`, `mz models`, `mz mcp`?) — settle during prototype.
- Should the binary self-update? Probably no for v0.1; release via GitHub Releases + winget/brew/scoop later.
- Telemetry opt-in for usage stats (anonymous detector hit rates) to inform Pro priorities? Off by default if ever.

---

## 9. Discovery pass — findings & detector notes

Initial discovery pass run on a Windows 10 dev machine (RTX 3080, 10 GB VRAM, CUDA 12.1). Findings that update detector behavior:

### 9.1 Confirmed-good detector specs

- **Ollama**: `~/.ollama/` confirmed at `%USERPROFILE%\.ollama\` on Windows. API at `127.0.0.1:11434/api/tags` works as documented. Empty `manifests/` and `blobs/` subdirs exist immediately after install — not a signal of "broken" Ollama.
- **HuggingFace cache**: `%USERPROFILE%\.cache\huggingface\hub` confirmed.
- **Claude Code**: `~/.claude/` confirmed with full subdir layout (`backups`, `cache`, `plugins`, `projects`, `sessions`, `shell-snapshots`, `telemetry`, plus `.credentials.json`, `history.jsonl`, `settings.json`, `mcp-needs-auth-cache.json`).
- **Claude Desktop**: `%APPDATA%\Claude\claude_desktop_config.json` confirmed.
- **CUDA**: `C:\Program Files\NVIDIA GPU Computing Toolkit\CUDA\v12.1\` confirmed as version-namespaced layout. cuDNN and TensorRT absent — they're separate optional installs.
- **NVIDIA**: `nvidia-smi` on PATH after standard driver install. CSV query format works as specified.
- **Git**: usually present on dev machines, useful side signal.

### 9.2 Detector behavior corrections (must implement)

- **Claude Code presence ≠ `claude` on PATH**. The CLI binary may not be on PATH even on machines where Claude Code is fully installed and active (observed: Claude Code in use, `Get-Command claude` returns nothing). The reliable signal is `~/.claude/` directory presence with subdir signature (`projects/`, `sessions/`, `settings.json`). PATH lookup is *additional* evidence, not the primary signal.
- **Empty MCP block is normal**. `claude_desktop_config.json` may exist without an `mcpServers` key, or with `"mcpServers": {}`. Detector must treat this as "0 servers configured", never as a parse error or missing-config warning.
- **Empty Ollama models dir is normal**. After install, `~/.ollama/models/blobs/` and `manifests/` are present but empty. Filesystem-fallback detector must not infer "Ollama not installed" from empty model dirs — check for the dir layout, not for non-empty.
- **Ollama version output format**: `ollama --version` returns `ollama version is 0.22.1` (not `ollama 0.22.1`) — version parser must handle the "is " prefix.
- **CUDA version parallel installs**: `C:\Program Files\NVIDIA GPU Computing Toolkit\CUDA\` directly contains version directories like `v12.1` — no enclosing `Toolkit/` subdir despite the path containing that word. Detector parses each `v<ver>` immediate child.

### 9.3 Tools absent on test machine (need other-machine verification before shipping)

LM Studio, GPT4All, Jan, Cursor, Continue.dev, Aider, Windsurf, VS Code, ComfyUI, A1111. Path specs in §4 for these remain "best-effort, verify before shipping."

---

---

## 10. Licensing & funding

### 10.1 License: MIT

Single license, single repo, all features included. Standard MIT text with copyright held by the project owner.

**Why MIT and not Apache 2.0**: both are equivalent for a solo project's purposes. MIT is shorter and more familiar; Apache adds a patent grant + NOTICE file requirement that matters mostly when corporate contributors are involved. Re-licensing from MIT to Apache later is trivial; the reverse direction is not. Start MIT, upgrade later if needed.

### 10.2 Funding: optional support tiers, no feature gate

Mezzanine ships free with every feature — including the eventually-built live telemetry, cost tracking, and workflow graphs — under MIT. Funding comes from optional, no-strings sponsorship.

Tiers (suggested via GitHub Sponsors + Polar/Ko-fi as one-time alternatives):

| Tier | Cadence | Pitch |
|---|---|---|
| **$2/mo** | recurring | "thanks, this saved me a Properties click" |
| **$5/mo** | recurring | "I use this enough to want it maintained" |
| **$20** | one-time | "keep building it" |

**Why this beats a $5–10 paid tier**:
1. No payment processor minimum problems — GitHub Sponsors handles tiny amounts at no overhead.
2. Recurring $5/mo from 100 sponsors compounds; one-time $5 from 100 buyers does not.
3. No feature gate means no support requests of the form "does Pro have X?" — every user gets every feature, every bug report comes from someone with full context.
4. Fully open source maximizes adoption; adoption is the actual scarce resource for a niche dev tool.
5. Live telemetry priorities become a public-issues question, not a closed-roadmap secret. Sponsors can vote with priority labels.

**No feature gating, ever**. If the project survives, it stays MIT. The honest framing for sponsors: "this is here whether you pay or not — pay if you want it to keep getting better."

### 10.3 Trademark

"Mezzanine" is a common English word — it can't be trademarked alone in software. "Mezzanine AI" or a stylized logo can be. For v0.1: don't worry about it. If the project has traction, register a USPTO mark for the wordmark + logo before someone else does.

### 10.4 Third-party code

Go modules pulled in (`golang.org/x/sys`, etc.) ship under their own licenses — record in a generated `LICENSES.md` via `go-licenses` at build time. Trivial to add from day one, painful to retrofit.
