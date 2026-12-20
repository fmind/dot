---
name: ui
description: "Build Gradio model demos and NiceGUI dashboards or browser utilities."
---

# Python UIs (Gradio & NiceGUI)

Use Gradio for ML and LLM model demos, NiceGUI for multi-screen dashboards or general browser utilities, [marimo](../../mlops/references/marimo.md) for reactive notebooks, and [FastAPI](fastapi/GUIDE.md) or [Litestar](litestar/GUIDE.md) plus HTMX and [tailwind](../../web-frontend/references/tailwind.md) for custom public web apps (~half the dependency footprint: 19 to 24 packages vs 49 to 53 for NiceGUI or Gradio).

## Gradio

### 1. Check the locked release and start simple

- Add `gradio` for packages or preserve PEP 723 metadata in scripts, verifying the installed version before coding.
- Prefer single-screen `Interface` or `ChatInterface` over multi-tab `Blocks`, tucking advanced parameters into a closed `gr.Accordion`.

```bash
uv run python -c 'from importlib.metadata import version; print(version("gradio"))'
```

### 2. Style via supported APIs, bind locally, and guard boundaries

- Apply a calm light theme from `~/.agents/DESIGN.md` ([web-frontend](../../web-frontend/SKILL.md)) unless branded otherwise, and use `gr.HTML` (`html_template`, `css_template`, `js_on_load`, since inline `<script>` never runs) instead of brittle internal DOM selectors.
- Launch with `demo.launch(server_name="127.0.0.1", share=False, ...)` (Gradio 6+ moves app-level `theme`, `css`, `js`, and `head` from `gr.Blocks(...)` onto `demo.launch(...)`), requiring explicit authorization before public `share` tunnels, Spaces uploads, or remote endpoints.
- Escape untrusted values in templates and JS, restrict served or downloadable paths to intended artifacts, and enforce server-side auth and validation (Gradio exposes callable HTTP endpoints and `gr.HTML(server_functions=...)` exposes functions to browser JS).

## NiceGUI

### 1. Read the installed version-matched reference

- Add `nicegui` (`httpx2` client included for `nicegui.testing` `User` fixture) or preserve PEP 723 setup, and inspect the bundled `llms.md` before consulting online examples (on `<3.12.0`, read installed source and docs).

```bash
uv run python -c 'from importlib.metadata import version; from importlib.util import find_spec; from pathlib import Path; print(version("nicegui")); print(Path(find_spec("nicegui").origin).with_name("llms.md"))'
```

### 2. Isolate logic, bind locally, and scope state per user

- Keep business logic testable outside UI callbacks and bind dev servers to `127.0.0.1`.
- Keep layouts Google-simple: one focused workspace (`max-w-3xl` tools, `max-w-6xl` data) on `~/.agents/DESIGN.md` light palette ([web-frontend](../../web-frontend/SKILL.md)), essential inputs plus one primary action upfront, advanced options in `ui.expansion`, and no unrequested drawers, headers, tabs, or KPI cards.
- Scope state per page or `app.storage.user` (module-level state is shared across all users), and never treat browser storage IDs as authentication.

## Documentation

- [Gradio quickstart](https://gradio.app/guides/quickstart) ([releases](https://github.com/gradio-app/gradio/releases))
- Gradio upstream skill: [gradio skill](https://github.com/gradio-app/gradio/tree/main/.agents/skills/gradio) (`huggingface/skills` lags it, install snapshots per [vendor-skills](../../agent-harnesses/references/vendor-skills.md) and never run `gradio skills add`)
- [NiceGUI docs](https://nicegui.io/documentation) ([styling](https://nicegui.io/documentation/section_styling_appearance), [testing](https://nicegui.io/documentation/section_testing), [releases](https://github.com/zauberzeug/nicegui/releases))
- NiceGUI upstream ref: [llms.md](https://github.com/zauberzeug/nicegui/blob/main/nicegui/llms.md) ([llms.txt](https://nicegui.io/llms.txt), skipping its `.claude/skills` repo-maintenance files)
