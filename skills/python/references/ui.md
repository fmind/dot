---
name: ui
description: "Build Gradio model demos and NiceGUI dashboards or browser utilities."
---

# Python UIs (Gradio & NiceGUI)

Use Gradio for ML and LLM model demos, NiceGUI for dashboards or browser utilities, and [marimo](../../mlops/references/marimo.md) for reactive notebooks.

Prefer [FastAPI](fastapi/GUIDE.md) or [Litestar](litestar.md) plus HTMX and [tailwind](../../web-frontend/references/tailwind.md) for custom public web apps, cutting dependency count roughly in half (19 to 24 packages vs 49 to 53).

## Gradio

### 1. Check the locked release and start simple

- Add `gradio` for packages or preserve PEP 723 metadata in scripts, verifying the installed version before coding.
- Prefer single-screen `Interface` or `ChatInterface` over multi-tab `Blocks`, tucking advanced parameters into a closed `gr.Accordion`.

```bash
uv run python -c 'from importlib.metadata import version; print(version("gradio"))'
```

### 2. Style via supported APIs, bind locally, and guard boundaries

- Apply a calm light theme from `~/.agents/DESIGN.md` per [web-frontend](../../web-frontend/SKILL.md) unless branded otherwise.
- Use `gr.HTML` (`html_template`, `css_template`, `js_on_load`, since inline `<script>` never runs) instead of brittle DOM selectors.
- Launch on `server_name="127.0.0.1"` with `share=False` (Gradio 6+ moves `theme`, `css`, `js`, and `head` onto `demo.launch(...)`), requesting explicit approval before public tunnels, Spaces uploads, or remote endpoints.
- Escape untrusted values in templates and JS, restrict served paths to intended artifacts, and enforce server-side auth because `gr.HTML(server_functions=...)` and Gradio endpoints are callable from HTTP and browser JS.

## NiceGUI

### 1. Read the installed version-matched reference

- Add `nicegui` (includes `httpx2` for `nicegui.testing` `User`) or preserve PEP 723 setup, inspecting bundled `llms.md` before online examples (on `<3.12.0`, read installed source and docs).

```bash
uv run python -c 'from importlib.metadata import version; from importlib.util import find_spec; from pathlib import Path; print(version("nicegui")); print(Path(find_spec("nicegui").origin).with_name("llms.md"))'
```

### 2. Isolate logic, bind locally, and scope state per user

- Keep business logic testable outside UI callbacks and bind dev servers to `127.0.0.1`.
- Use one focused workspace (`max-w-3xl` tools, `max-w-6xl` data) on the `~/.agents/DESIGN.md` light palette per [web-frontend](../../web-frontend/SKILL.md), showing essential inputs plus one primary action upfront.
- Tuck advanced options into `ui.expansion` and omit unrequested drawers, headers, tabs, or KPI cards.
- Scope state per page or `app.storage.user` because module-level state is shared across all users, and never treat browser storage IDs as authentication.

## Documentation

- [Gradio quickstart](https://gradio.app/guides/quickstart)
- [Gradio releases](https://github.com/gradio-app/gradio/releases)
- [Gradio upstream skill](https://github.com/gradio-app/gradio/tree/main/.agents/skills/gradio)
- [NiceGUI docs](https://nicegui.io/documentation)
- [NiceGUI styling](https://nicegui.io/documentation/section_styling_appearance)
- [NiceGUI testing](https://nicegui.io/documentation/section_testing)
- [NiceGUI releases](https://github.com/zauberzeug/nicegui/releases)
- [NiceGUI llms.md](https://github.com/zauberzeug/nicegui/blob/main/nicegui/llms.md)
- [NiceGUI llms.txt](https://nicegui.io/llms.txt)
- [vendor-skills](../../agent-harnesses/references/vendor-skills.md)
