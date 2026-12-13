# Changelog

All notable changes to this project are documented in this file.

## [18.13.0] - 2026-12-13

### Features

- _(testing)_ Replace allure-spec and Allure templates with pytest-claims
- _(spec)_ Add /spec skill and test-first verification workflow
- _(python)_ Standardize Python 3.15+ craft, Ruff 0.17+ defaults, and strict ty rules
- _(ci)_ Add CodeQL SAST, OpenSSF Scorecard, PR lockfile audit, and SLSA provenance

### Bug Fixes

- _(dot)_ Treat malformed Workspace OAuth scope URLs as unknown auth state

### Refactor

- _(dot)_ Adopt strict Ruff/ty checks and add Hypothesis property tests

### Documentation

- _(skills)_ Expand GCP, security, operations, and evaluation guidance

### Miscellaneous

- _(deps)_ Bump brain-framework to 37.1.0

## [18.12.1] - 2026-12-13

### Bug Fixes

- _(uv)_ Keep exclude-newer out of global uv.toml so uv.lock stays CI-reproducible

## [18.12.0] - 2026-12-13

### Features

- _(dot)_ Migrate policy to Python, support npm locks, and retire audit
- _(workstation)_ Add agent-chrome, allure-spec, eza, and ImageMagick policy; retire guards and agentsview

### Bug Fixes

- _(ci)_ Keep Ruff cache outside the chezmoi source tree
- _(dot)_ Satisfy CodeQL alerts #9 and #10 in auth and privacy tests
- _(agent-chrome)_ Use BSD-compatible chmod syntax on macOS

### Documentation

- _(skills)_ Add offline HTML and mockup guides, merge design/fmind skills, and align docs

### Build & CI

- _(repo)_ SHA-pin workflows, rename dprint.jsonc, and refresh tool locks

### Miscellaneous

- _(workstation)_ Remove retired dot-trust and launchd-agents-reload hooks

## [18.11.0] - 2026-12-09

### Features

- _(dot)_ Support mise lockfile v5, expand audit, and harden CI

### Bug Fixes

- _(fish)_ Resolve starship via PATH in cached prompt init

### Documentation

- _(skills)_ Align templates, CI guidance, and global communication rules

## [18.10.0] - 2026-12-09

### Features

- _(guard)_ Harden Pi tool guard and expand protected agent paths
- _(dot)_ Reconcile pinned Pi packages and refine repo audit checks
- _(macos)_ Add launchd agentsview units and harden dot checks
- _(skills)_ Add /design skill for editable Google Slides UI mockups

### Bug Fixes

- _(security)_ Harden secret-dir repairs, guard policy, and privacy tokens
- _(workstation)_ Prevent reload-hook state poisoning and harden macOS log rotation

### Documentation

- _(skills)_ Update harness, GitHub, and Python test-integrity templates

### Miscellaneous

- _(deps)_ Pin fmind/theme 416c1b8 and refresh locks
- _(supagents)_ Upgrade to supagents 2.1.0 and drop supagents.yaml
- _(deps)_ Upgrade locked tools, theme pin, dprint, and nvim plugins

## [18.9.1] - 2026-12-06

### Bug Fixes

- _(tests)_ Isolate CI tests from host gitconfig, PATH bf, and uutils sleep

## [18.9.0] - 2026-12-06

### Features

- _(harnesses)_ Configure Pi power stack, fmind theme, statusline, and Copilot autopilot
- _(pi)_ Add web_fetch tool and pin earendil-works/pi-voice
- _(fish)_ Source ~/.public.fish before ~/.private.fish
- _(harnesses)_ Refine Pi extensions, Fish aliases, and CLI settings
- _(dot)_ Parallelize audits, refine Fish/systemd launchers, and harden privacy checks
- _(harnesses)_ Harden Pi extensions and update Copilot and Antigravity profiles
- _(dot)_ Add with-secret --check mode to verify secrets without reading values
- _(harnesses)_ Fix Pi extensions, add biome/tsc gates, Antigravity guard, and Fish helpers
- _(dot)_ Add declarative dot sync, harden CLI/tasks, and retire decision
- _(harnesses)_ Harden guard, compile supagents on apply, and simplify workstation configs

### Bug Fixes

- _(hooks)_ Run pre-push tests after static checks to avoid CPU starvation
- _(with-secret)_ Return boolean source check to satisfy CodeQL clear-text alert #5
- _(security)_ Harden guards, trim Pi extensions, fold decision

### Refactor

- _(vale,humanize)_ Keep mechanical Vale rules and add working-draft outline gate
- _(skills)_ Consolidate infra, openspec, and decision skills and sync persona
- _(harnesses)_ Extract Pi web-search fetch helpers into web-search/
- _(skills)_ Retire openspec, migrate bdd to acceptance, and tighten Python/skill contracts
- _(dot)_ Retire chezmoi age encryption, add drift checks, and simplify agy isolation

### Documentation

- _(humanize,calibrate)_ Match target room language and require 3+ calibration variants
- _(humanize)_ Mandate audience filter and ban executive technical tables and invented deadlines
- _(humanize,write)_ Refine voice guidance and gdoc import/tab rules
- _(skills)_ Update bf, harnesses, humanize, python, and write skills
- _(skills)_ Sync bf v35.3 flags and add live Drive modifiedTime guards to write/draft
- _(skills)_ Update skills, docs, SVG diagrams, and contract tests

### Testing

- _(contracts)_ Allow Pi TypeScript extensions under private_dot_pi

### Miscellaneous

- _(tools)_ Add vhs/ttyd, upgrade ty 1.1.0, and refresh lockfiles
- _(tools)_ Bump Python 3.15, pin mise 2026.12.3, and lock GitHub Actions
- _(bf)_ Upgrade global brain-framework to v36.0.0 and sync bf skill
- _(tools)_ Upgrade repo/global locks, dprint, Neovim, and set 2d release cooldown

## [18.8.1] - 2026-12-01

### Bug Fixes

- _(ci)_ Pin mise 2026.12.0 in GitHub Actions workflows

## [18.8.0] - 2026-12-01

### Features

- _(gws)_ Allow headings and tables in Chat Markdown mode
- _(fish)_ Add bfs and bfw abbreviations for bf status
- _(dot)_ Upgrade dot audit to v2, fold helper modules, and harden CLI
- _(typst)_ Package @local/fmind:0.1.0 with typstyle and draft/deck tooling
- _(workstation)_ Harden corporate isolation, Git signing, and secret denies
- _(dot)_ Harden privacy scanning, audit reads, and Antigravity deny drift checks
- _(typst)_ Support neutral and client palettes, draft gating, and symlink-safe deck builds

### Bug Fixes

- _(supagents)_ Switch reviewers to model inherit for agy 1.5.20

### Refactor

- _(skills)_ Trim global AGENTS.md, split bf authoring, and refresh guides
- _(supagents)_ Streamline reviewer prompts and enforce Vale rules

### Documentation

- _(bf)_ Align global bf skill with brain-framework v35 details

### Miscellaneous

- _(mise)_ Bump minimum mise version to 2026.12.0 and align repo docs

## [18.7.0] - 2026-11-29

### Features

- _(dot)_ Add zero-config dot audit, harden CLI modules, and adopt setup-mise v1.1.0
- _(calibrate)_ Align global AGENTS.md, Vale rules, prose skills, and reviewers on 5 North Stars

### Refactor

- _(skills)_ Slim openspec, engineering guides, and standalone scripts

## [18.6.0] - 2026-11-28

### 🚀 Features

- _(dot)_ Simplify CLI modules, workstation configs, and repo tooling
- _(supagents)_ Consolidate to 7 orthogonal reviewer roles
- _(skills)_ Refine engineering skills, OpenSpec authoring, and test layout
- _(calibrate)_ Promote content calibrations, granular examples, and gotchas
- _(workstation)_ Bump mise to 2026.11.14, adopt self-repo CI refs, and refine supagents
- _(decision)_ Add Gemini Decision 1 CLI script, skill, lockfile, and tests
- _(skills)_ Add FastAPI and Python craft guides and refresh engineering skills

### 🐛 Bug Fixes

- _(dot)_ Harden hook validation, manifest shadowing, and stream timeouts

### 📚 Documentation

- _(calibrate)_ Promote French voice rules and universal zero-emoji standard
- _(calibrate)_ Promote teammate Chat pushback and GitHub PR review rules

## [18.5.1] - 2026-11-27

### 🐛 Bug Fixes

- _(tests)_ Mock allure lookup in report_bdd tests and forward GITHUB_TOKEN to tflint init

## [18.5.0] - 2026-11-27

### 🚀 Features

- _(subagent)_ Add priority balancing and canonical P0-P2 scale
- _(dot)_ Harden CLI auth, privacy gws profile tokens, doctor, and completions
- _(agents)_ Route reviewers to flash, tighten context guards, and add host-local secret denies
- _(tools)_ Add OpenSpec, AgentsView daemon, stricter Vale rules, and locked tool updates
- _(skills)_ Add openspec and sre skills, refine catalog guides, templates, and audits

### 🐛 Bug Fixes

- _(dot)_ Fail closed on workspace OAuth project mismatch

### 📚 Documentation

- _(draft)_ Document Google Slides PPTX import and French NBSP regex pitfalls

## [18.4.0] - 2026-11-24

### 🚀 Features

- _(dot)_ Audit global agy isolation and skill updated metadata
- _(vale)_ Add ProseBackticks and InternalPlumbing prose rules
- _(ci)_ Enforce UV_LOCKED and least-privilege workflow permissions
- _(skills)_ Harden BDD leak checks, starter templates, and guides

## [18.3.0] - 2026-11-23

### 🚀 Features

- _(tools)_ Add ast-grep and opengrep to global toolchain, doctor, and completions
- _(zellij)_ Configure ask-detach quit, session suggestions, and fullscreen keybinds
- _(skills)_ Standardize starter baselines with cliff.toml, SECURITY.md, lychee, typos, and docs lefthook
- _(testing)_ Add Allure 3 BDD templates, report sanitizer, and expanded testing guides

### 🐛 Bug Fixes

- _(tests)_ Isolate GWS config env and parametrize URL fixture ID against leaks

### 📚 Documentation

- _(agents)_ Refine proportional feedback, reviewer routing, and defect-to-linter guidance

### 🧹 Miscellaneous

- _(chezmoi)_ Remove .chezmoiremove after final rollout

## [18.2.2] - 2026-11-23

### 🐛 Bug Fixes

- _(dot)_ Harden trust ordering, secret repair, privacy tokens, and dead helpers
- _(fish)_ Fall back on init cache write errors and guard unreadable caches

### 📚 Documentation

- _(skills)_ Trim agy-cli guide under token cap and drop retired git dft reference

### 🧹 Miscellaneous

- _(deps)_ Upgrade brain-framework to 33.2.1

## [18.2.1] - 2026-11-23

### 📚 Documentation

- _(mise)_ Document tool_config.locked and multi-file usage defaults
- _(agent-harnesses)_ Update agy 1.5.14 and SDK 0.1.24 guidance
- _(agents)_ Add architecture and design north star

### 🧹 Miscellaneous

- _(deps)_ Pin fmind/theme to v11.0.1
- _(deps)_ Upgrade global mise tools to latest
- _(deps)_ Upgrade Neovim plugins to latest
- _(deps)_ Upgrade brain-framework to 33.2.0

## [18.2.0] - 2026-11-22

### 🚀 Features

- _(dot)_ Add dot privacy --staged and wire pre-commit hook

### 🐛 Bug Fixes

- _(dot)_ Fail closed on ancestor git errors and corrupt packed refs

### 📚 Documentation

- _(agents)_ Standardize suggestion tags and bump bf skill to v33

### ⚙️ Build & CI

- Split macOS starter contracts into parallel job

### 🧹 Miscellaneous

- _(tools)_ Bump global supagents (2.0.0) and brain-framework (33.0.0) locks
- _(tools)_ Bump global brain-framework lock to 33.1.0

## [18.1.0] - 2026-11-22

### 🚀 Features

- _(dot)_ Add dot privacy CLI, lazy-load commands, and harden trust parsing
- _(agents)_ Add shell/analytics/spec roles, rename extract/sql skills, and refine persona

### ⚡ Performance

- _(fish)_ Cache interactive tool init and theme scripts with XDG hardening

### 📚 Documentation

- Move SECURITY.md to repo root and align docs and contract tests

### ⚙️ Build & CI

- Share setup-mise action, reuse CI in CD, and bump mise to 2026.11.12

## [18.0.0] - 2026-11-22

### 🚀 Features

- _(dot)_ Split SQLite parsers with per-session stamps and harden OAuth
- _(agents)_ Enforce 2-tier zero-shell reviewers and credential denies
- _(config)_ Optimize Fish, pin Neovim and bootstrap, refresh locks and Vale rules

### 🐛 Bug Fixes

- _(git)_ Widen retired signing key valid-before for v17.3.0
- _(env)_ Scope gws file keyring backend to macOS
- _(skills)_ Unify Typst escaping scanner and Vale config resolution

### ♻️ Refactor

- _(dot)_ [**breaking**] Drop session archive, harden OAuth, trust, privacy, and release gates
- _(agents)_ [**breaking**] Consolidate harnesses on Antigravity and Copilot, refresh skills and supagents

### 📚 Documentation

- Sync README, AGENTS, SECURITY, and architecture diagrams

### 🧹 Miscellaneous

- _(tools)_ Bump global brain-framework lock to 29.0.1

## [17.5.0] - 2026-11-19

### 🚀 Features

- _(agents)_ Enforce progressive disclosure and plain-English stakeholder defaults
- _(zellij)_ Enable desktop turn notifications across Zellij and harnesses

## [17.4.0] - 2026-11-18

### 🚀 Features

- _(dot)_ Harden sqlite archive sync, doctor headroom, and oauth flows
- _(agents)_ Split architecture and estimate reviewers and harden permissions

### 📚 Documentation

- _(skills)_ Refine skill contracts, references, and repository docs

### 🧹 Miscellaneous

- _(git)_ Add new machine signing key and retire old macbook key
- _(tools)_ Update mise lockfiles, harness configs, and shell env

## [17.3.0] - 2026-11-17

### 🚀 Features

- _(agents)_ Harden persona rigor, skills, and 33 reviewer roles

## [17.2.2] - 2026-11-16

### 🐛 Bug Fixes

- _(ci)_ Pass GITHUB_TOKEN to starter contracts for tflint init

## [17.2.1] - 2026-11-16

### 🐛 Bug Fixes

- _(tests)_ Guard live sqruff Neovim probe with native_binary

## [17.2.0] - 2026-11-16

### 🚀 Features

- _(skills)_ Add standard .gdoc guide and user format choice
- _(agents)_ Expand reviewer suite to 17 roles on supagents 1.6.0
- Overhaul workstation tools, agent architecture, and project starters

### 🧹 Miscellaneous

- _(mise)_ Bump minimum mise version to 2026.11.9

## [17.1.0] - 2026-11-16

### 🚀 Features

- _(agents)_ Add fmind-review-* subagents, subagent skill, and vale
- _(dot)_ Add module entrypoint and expand doctor harness probes
- _(skills)_ Add Nov 2026 starter configs, MCP/API/ML/Copier templates, and guides

### 🐛 Bug Fixes

- _(dot)_ Batch workspace API enables and refine default scopes
- _(config)_ Harden npm/fish/nvim defaults and drop firebase-tools trust overrides

### 🧪 Testing

- _(starters)_ Expand contract and smoke tests across all project starters

### 🧹 Miscellaneous

- _(bf)_ Upgrade brain-framework to 26.0.0 and sync bf skill

## [17.0.0] - 2026-11-16

### 🚀 Features

- _(zellij)_ Enable attention startup card, command tracking, and unbind Alt+o

### ♻️ Refactor

- _(dot)_ [**breaking**] Streamline CLI to seven commands, drop pydantic, and migrate with-secret

### 📚 Documentation

- _(agents)_ Refine global AGENTS.md core principles

## [16.4.0] - 2026-11-15

### 🚀 Features

- _(skills)_ Add PyPI metadata, provenance, and lifecycle guidance
- _(skills)_ Update bf connector for Brain Framework 25

### 🐛 Bug Fixes

- Harden dot runtime, skill scripts, workflows, and hooks
- Harden archive parser bump, trust symlinks, gws drafts, and docs

### 🧹 Miscellaneous

- _(deps)_ Lock pypi:brain-framework 25.0.0

## [16.3.0] - 2026-11-14

### 🚀 Features

- _(skills)_ Add editable pptx template and refine backtick rules
- _(skills)_ Add fmind skill and overhaul humanize, draft-typst-deck, and skillify

### ♻️ Refactor

- _(skills)_ Trim catalog for progressive disclosure and close CLI coverage gaps

### 🧹 Miscellaneous

- _(deps)_ Upgrade workstation tools, locks, and plugins

## [16.2.0] - 2026-11-13

### 🚀 Features

- _(skills)_ Overhaul humanize and draft-typst-deck with Google Slides support
- _(skills)_ Add pup and cf connectors and streamline catalog

### 🧹 Miscellaneous

- _(deps)_ Upgrade global tools, uv dependencies, and nvim plugins

## [16.1.0] - 2026-11-13

### 🚀 Features

- _(skills)_ Honor PORT override in Zensical serve:docs starters
- _(diagrams)_ Adopt Typst globally and pin fmind.typ theme
- _(skills)_ Add draft-typst-deck skill for 16:9 Typst PDF decks

### 🐛 Bug Fixes

- _(dot)_ Harden macOS shell startup and multi-machine isolation
- _(dot)_ Harden doctor colab auth, git origin overrides, and privacy
- _(skills)_ Harden Typst figure validation and align skill docs
- _(skills)_ Guard Typst deck output path and disable raw syntax colors

### ⚡ Performance

- _(cli)_ Avoid git subprocesses for repo metadata and origin checks

### 📚 Documentation

- _(skills)_ Align Zensical, Mermaid, agy, and macOS workflow guides

### 🧹 Miscellaneous

- _(deps)_ Upgrade uv.lock to latest
- _(deps)_ Upgrade repository mise.lock to latest
- _(deps)_ Upgrade global mise tools to latest
- _(deps)_ Upgrade lazy-lock.json to latest

## [16.0.0] - 2026-11-13

### 🚀 Features

- [**breaking**] Replace desktop turn notifications with Zellij attention

## [15.12.0] - 2026-11-12

### 🚀 Features

- _(zellij)_ Configure attention inbox, Alt i jump, and pane TERM
- Adopt Gemini 4 Hydrogen and agy Orchestrator across skills and harnesses

## [15.11.2] - 2026-11-11

### 🐛 Bug Fixes

- _(agents)_ Center Python defaults on proven packages and refine persona rules

## [15.11.1] - 2026-11-11

### 🐛 Bug Fixes

- Harden CLI, harness configs, and skills and refresh locks
- _(dot)_ Decouple agy display renderer, harden pi vertex startup, and simplify runtime

### ♻️ Refactor

- _(skills)_ Merge evaluation, visuals, and lesson-learned skills and tighten guides

### ⚙️ Build & CI

- _(mise)_ Upgrade ty to 0.0.101 and refresh pypi tool locks

## [15.11.0] - 2026-11-11

### 🚀 Features

- _(dot)_ Migrate CLI to argparse, add pi harness, and merge gh skills

### 🐛 Bug Fixes

- _(dot)_ Drop opencode 1.x parser and harden archive, auth, and pull
- _(skills)_ Isolate gws cwd, tighten dialect and baseline checks, and sync docs
- _(dot)_ Move Claude directory trust to dot trust and harden CLI

### ♻️ Refactor

- _(skills)_ Merge dprint, mcp-setup, and google-developer skills

### 📚 Documentation

- _(skills)_ Note linked BigQuery dataset IAM and redacted .env TTY

### ⚙️ Build & CI

- _(mise)_ Bind pypi tools to python 3.14 and refresh locks
- _(mise)_ Refresh tool locks, add typos gate, and trim workflows

## [15.10.2] - 2026-11-08

### 🐛 Bug Fixes

- _(nvim)_ Sort the file picker lexicographically on an empty prompt

## [15.10.1] - 2026-11-08

### 🧪 Testing

- _(hooks)_ Bind the test bus socket by relative path for macOS

## [15.10.0] - 2026-11-08

### 🚀 Features

- _(theme)_ Pin fmind/theme 6.0.0 and load the data-only fish theme
- _(doctor)_ Name the missing-keyring fix for plaintext gh tokens
- _(persona)_ Ask for concrete replies and short writing for other people
- _(skills)_ Make stakeholder-writing short and message-first by default

### 🐛 Bug Fixes

- _(theme)_ Pin fmind/theme 6.0.1 and let the Ghostty theme own minimum-contrast
- _(dot)_ Keep the runner usable after worker errors and validate completions.path
- _(nvim)_ Keep xclip on X11 desktops and detect Android's terminal VM by kernel
- _(draft-mail)_ Stage the upload inside the working directory gws accepts
- _(hooks)_ Find the user bus socket and chime without a banner
- _(privacy)_ Fail closed when dot.yaml cannot load
- _(config)_ Reject relative paths and unknown agent sources
- _(orphan)_ Name chezmoi's error when it fails
- _(archive)_ Keep sessions with a lone surrogate as partial
- _(skills)_ Run gws uploads from the file's folder
- _(gws)_ Always name the Chat markup syntax
- _(agy)_ Leave native notifications at agy's default
- _(skills)_ Share headless Chrome screenshot helper and strip gws banners

### ♻️ Refactor

- _(archive)_ Let finalize compute Copilot and OpenCode token totals
- _(skills)_ Fold 13 skills into their owners and retire their links
- _(dot)_ Deduplicate sync state, native binary lookup, and archive checks
- _(skills)_ Fold format:imports into format:python and tighten templates

### 📚 Documentation

- State which signature checks stay on and what trivy scans
- Note that Google Chrome ships for Debian arm64
- _(skills)_ Fix stale guidance and trim generic text
- Refine global persona, README, and stakeholder-writing checklist
- _(skills)_ Use simple headings and inline figures in stakeholder-writing

### 🧪 Testing

- _(status)_ Cover interrupted git operations

### ⚙️ Build & CI

- _(dependabot)_ Drop template directories security updates ignore

### 🧹 Miscellaneous

- _(theme)_ Pin fmind/theme 8.0.0
- _(deps)_ Upgrade tools, typer 0.28, Neovim plugins, and workflow actions
- _(theme)_ Pin fmind/theme 8.0.1
- _(deps)_ Lock lazygit 0.66.3 and groff 1.25.0
- _(deps)_ Lock Brain Framework 21.2.0
- _(nvim)_ Update nvim-treesitter lock

## [15.9.0] - 2026-11-07

### 🚀 Features

- _(mise)_ Lock one fresh tool release with lock:tool
- _(persona)_ Investigate, then confirm uncertain facts before building
- _(workstation)_ Add the Googlebook signing key and linux-arm64 tool locks
- _(mise)_ Adopt lockfile revision 4, mise 2026.11.2, and pypi tool keys
- _(agent)_ Measure agy usage from provider token counters
- _(nvim)_ Copy to the clipboard with OSC 52 on Linux terminals without a display
- _(dot)_ Exempt already-public names from the privacy check in local config

### 🐛 Bug Fixes

- _(skills)_ Read the merge author from the target checkout and fail closed
- _(fish)_ Point puppeteer at Chromium when Google Chrome is absent
- _(tests)_ Bump the database mtime before the retained-measurement sync
- _(security)_ Pass the betterleaks config explicitly
- _(dot)_ Prune only stale mise cache entries by default
- _(config)_ Refresh editor, shell, git, and harness settings
- _(agy)_ Alert once per turn through dot's notify hook
- _(copilot)_ Let autopilot ask clarifying questions

### 📚 Documentation

- _(skills)_ Adopt vetted rules from third-party skill repos
- _(git-delivery)_ Build split commits in a worktree with hooks on
- _(skills)_ Align the bf connector with Brain Framework 21
- _(skills)_ Add lesson-learned and route session lessons through it
- _(dot-cli)_ Say that status and pull never hydrate Git LFS objects
- Correct OpenCode login, signing-key titles, and platform support

### 🧪 Testing

- Share fixtures and fix stale tests

### ⚙️ Build & CI

- Fail the weekly workflow audit closed and tidy repository checks
- _(dot)_ Reject blanket ty ignores and measure subprocess coverage

### 🧹 Miscellaneous

- _(skills)_ Set template labels in sentence case
- _(theme)_ Pin fmind/theme fe39035 for sentence-case labels
- _(deps)_ Lock Brain Framework 21.0.0
- _(deps)_ Lock Brain Framework 21.0.1
- _(deps)_ Lock Brain Framework 21.1.0
- _(deps)_ Upgrade Python dependencies, dprint and Neovim plugins, and the theme pin

## [15.8.4] - 2026-11-01

### 🐛 Bug Fixes

- _(mise)_ Bundle six with kaggle for python-dateutil 4

### 🧹 Miscellaneous

- _(deps)_ Lock Brain Framework 20.1.0

## [15.8.3] - 2026-11-01

### 🐛 Bug Fixes

- _(skills)_ Flag SSH key comments that name machines in the privacy check
- _(mise)_ Keep sonarqube-cli tokens private and its telemetry off
- _(opencode)_ Retire compaction.prune, which OpenCode 2.x dropped
- _(cli)_ Skip a stopped Docker engine when dot cache inspects all providers
- _(skills)_ Fail when a Mermaid figure cannot meet the draft-doc width cap
- _(skills)_ Require the region and create the mise lock in the infra-as-code template
- _(skills)_ Check the author email before a squash merge

### 📚 Documentation

- _(skills)_ Stop claiming apply deletes retired secret files
- _(skills)_ Keep the default Betterleaks archive depth and name check:local
- _(skills)_ Note that macOS installs Colima and the Docker CLI through mise
- _(skills)_ Define SCRATCH for the draft-mail commands
- _(skills)_ Add SECURITY.md when the owner has no default policy
- _(skills)_ Fix the jactionlint configuration link

### ⚙️ Build & CI

- Bump jdx/mise-action to v5.2.5
- Run workflows and templates on ubuntu-26.04

### 🧹 Miscellaneous

- _(mise)_ Upgrade tools, the theme pin, and Neovim plugins

## [15.8.2] - 2026-11-01

### 🐛 Bug Fixes

- _(skills)_ Remove default cloud identifiers and tighten privacy checks

## [15.8.1] - 2026-11-01

### 📚 Documentation

- _(skills)_ Check registry deprecations and README notices in upgrade-tools

## [15.8.0] - 2026-10-31

### 🚀 Features

- _(security)_ Switch to betterleaks and jactionlint

### 🧹 Miscellaneous

- Remove retired .chezmoiremove targets

## [15.7.0] - 2026-10-31

### 🚀 Features

- _(mise)_ Retire aws-sso-util and use registry names for Copilot and Databricks
- _(nvim)_ Use the OpenTofu language server, formatter, and linters for opentofu files
- _(persona)_ Verify web UIs in Chrome, mark recommended options, and offload procedures to skills

### ♻️ Refactor

- _(mise)_ Keep the full gate free of formatting

### 📚 Documentation

- _(skills)_ Verify browser UIs live in Chrome
- _(skills)_ Default HTTP client examples to httpx2

## [15.6.1] - 2026-10-31

### 🐛 Bug Fixes

- _(secrets)_ Delete retired JULES_API_KEY and UV_PUBLISH_TOKEN seeds on apply

### 🧪 Testing

- _(mise)_ Validate both locks with the refresh gate

## [15.6.0] - 2026-10-31

### 🚀 Features

- _(mise)_ Install the Docker stack through mise on macOS
- _(secrets)_ Retire the Vertex, Antigravity SDK, and Stitch keys
- _(persona)_ Add scientific rigor and customer-data rules, tighten wording

### ♻️ Refactor

- _(fish)_ Drop the Zellij session-persistence wrapper
- _(mise)_ Share task paths through vars instead of exported env
- _(git)_ Sort config sections and stop inheriting upstream tracking

### 📚 Documentation

- _(skills)_ Default agents to ADK then LangGraph, and cover Litestar forms and HTMX
- Rewrite README and AGENTS.md for scanning
- _(skills)_ Align bf with Brain Framework 20.0.1

### 🧹 Miscellaneous

- _(deps)_ Lock Brain Framework 20.0.1

## [15.5.0] - 2026-10-31

### 🚀 Features

- _(mise)_ Drop the release-age cooldown and adopt Brain Framework 20

### 🐛 Bug Fixes

- _(mise)_ Retire stale tool installs before the global install rebuilds them

## [15.4.0] - 2026-10-31

### 🚀 Features

- _(auth,skills)_ Add Firebase Workspace APIs and keep admin bypass on GitHub baseline
- _(auth)_ Require gcloud for Workspace setup and use the Postmaster v2 traffic scope
- _(opencode)_ Manage the 2.x cli.json and drop ignored lsp settings
- _(mise)_ Add firebase-tools, drop the gcloud plugin override, and refresh locks
- _(fish)_ Complete agy --settings
- _(persona)_ Design Google-simple UIs with the Fmind theme

### 🐛 Bug Fixes

- _(dot)_ Skip worktrees dirtied during pull and redact path tokens before punctuation
- _(agent)_ Skip agy backup directories and end notify-send options before text
- _(release)_ Reject rename sources outside the generated release files
- _(contracts)_ Check email addresses that follow delimiters
- _(release)_ Name the failing git command and classify clobbered tags

### ♻️ Refactor

- _(theme)_ Include git colours from the pinned theme and advance the pin
- _(nvim)_ Keep every language server in lsp.lua

### 📚 Documentation

- _(skills)_ Refresh skills for current tools, the Python stack, and OpenCode 2.x

### ⚙️ Build & CI

- Audit workflow templates online, align mise-action, and bound release notes from HEAD^

### 🧹 Miscellaneous

- _(nvim)_ Update the plugin lockfile
- _(security)_ Keep Trivy scans local without telemetry or version checks
- _(lint)_ Adopt Ruff BLE, PLE, and PLW

## [15.3.0] - 2026-10-30

### 🚀 Features

- _(security)_ Enforce email domain and workstation token privacy contracts

### 🐛 Bug Fixes

- _(mise,skills)_ Store sonarqube-cli tokens in file and forbid security -w on third-party keychain items
- _(release)_ Preserve changelog history and bound release notes after tag retirement

## [15.2.0] - 2026-10-30

### 🚀 Features

- _(auth)_ Add Workspace Postmaster Tools read-only scope and API

### ⚡ Performance

- _(hooks)_ Run pre-push vulnerability scan and tests in parallel

### 🧹 Miscellaneous

- _(tools)_ Bump pipx:fmind to 2.0.4
- _(deps)_ Upgrade Python dependencies to latest
- _(deps)_ Upgrade mise tools to latest
- _(deps)_ Upgrade Neovim plugins to latest

## [15.1.0] - 2026-10-29

### 🚀 Features

- _(draft-mail)_ Enforce rich HTML multipart drafts with sendAs signature

## [15.0.1] - 2026-10-29

### 🐛 Bug Fixes

- _(prune)_ Drop broken and temporary mise tracked-config links

### ♻️ Refactor

- _(config)_ Drop retired fmind-ai workspace and owner defaults
- _(config)_ Drop retired mlops-courses workspace and owner defaults

### 📚 Documentation

- _(agents)_ Require fast CI and trim startup context budget

## [15.0.0] - 2026-10-29

### 🚀 Features

- _(trust)_ [**breaking**] Replace agy_projects_exclude with agy_projects allowlist

### 🐛 Bug Fixes

- _(doctor)_ Fail on dangling secret symlinks and sync skill docs

## [14.5.0] - 2026-10-29

### 🚀 Features

- _(doctor)_ Check signing key and optional private.fish permissions

### 🐛 Bug Fixes

- _(dot)_ Slug agy project IDs and expand default exclusions

### ⚡ Performance

- _(dot)_ Parallelize completion, cache, orphan, trust, and theme I/O

### 📚 Documentation

- _(agents)_ Add concurrent and async I/O guidance

### 🧹 Miscellaneous

- _(theme)_ Advance the fmind/theme pin to v4.0.0
- _(deps)_ Upgrade mise tools to latest
- _(deps)_ Upgrade neovim plugins to latest

## [14.4.2] - 2026-10-28

### 📚 Documentation

- _(skills)_ Define the draft-doc scratch folder

## [14.4.1] - 2026-10-28

### 🐛 Bug Fixes

- _(mise)_ Override embedded vfox-gcloud plugin (#112)
- _(hooks)_ Detect headless agy print mode on macOS
- _(skills)_ Verify draft-doc against live Google Docs
- _(zellij)_ Save running sessions before kill-all-sessions
- _(dot)_ Require home or absolute pull directories
- _(dot)_ Treat empty XDG_CACHE_HOME as unset and read full ps arguments

### 📚 Documentation

- _(skills)_ Merge PRs with the repository author and dismiss alerts on removed manifests
- _(skills)_ Correct auth, ADC, completion, and notification guidance

### 🧹 Miscellaneous

- _(deps)_ Upgrade tools, Python dependencies, and Neovim plugins
- Drop resolved cf Trivy exceptions and the multidict pin

## [14.4.0] - 2026-10-28

### 🚀 Features

- _(skills)_ Add draft-doc skill for native Google Docs Markdown (#110)
- _(dot)_ Add notification sound and Zellij tab and title context
- _(agy)_ Show the conversation title in the terminal title

### 🐛 Bug Fixes

- _(zellij)_ Persist background and killed sessions for resurrection (#109)
- _(dot)_ Clear gws token caches and seed Claude directories from dot.yaml (#111)

## [14.3.0] - 2026-10-27

### 🚀 Features

- _(tasks)_ Retire superseded hash-suffixed mise installs in full

### 🧹 Miscellaneous

- _(deps)_ Refresh global pipx dependency graphs

## [14.2.1] - 2026-10-27

### 🧹 Miscellaneous

- _(deps)_ Upgrade cf, ty, ruff, dprint markdown, and tool locks

## [14.2.0] - 2026-10-26

### 🚀 Features

- _(dot)_ Fit Workspace scopes under Google's consent limit

### 📚 Documentation

- _(skills)_ Date the OAuth scope guidance updates

## [14.1.2] - 2026-10-26

### 🐛 Bug Fixes

- _(dot)_ Prune retired completions and nested mise lock graphs (#108)

### 📚 Documentation

- _(agents)_ Letter suggestions a, b, c for quick replies

## [14.1.1] - 2026-10-26

### 📚 Documentation

- _(stakeholder-writing)_ Frame rules as guidelines, add link sensitivity, platform features, and a Markdown template

## [14.1.0] - 2026-10-26

### 🚀 Features

- _(auth)_ Open the Workspace sign-in URL in the local browser

### 🐛 Bug Fixes

- _(auth)_ Drop the unused GitHub project scope and print gh device codes
- _(python-web)_ Annotate the Granian server with its concrete classes

### 📚 Documentation

- _(stakeholder-writing)_ Add key terms, bold skimming, figures, and designed layout
- _(agents)_ Split the persona intro and widen the learning rule

### ⚙️ Build & CI

- _(mise)_ Install OpenCode 2.x from npm and exempt beta-only cf from release age

### 🧹 Miscellaneous

- _(deps)_ Update ty, dprint markdown plugin, and Neovim plugins

## [14.0.0] - 2026-10-25

### 🚀 Features

- _(dot)_ Add safe and aggressive prune tiers; report diverged pulls
- _(mise)_ Install stylua, tflint, and OpenTofu for Neovim
- _(skills)_ Add stakeholder-writing for reports to busy readers
- _(dot)_ [**breaking**] Request key and package writes as one-off login grants
- _(nvim)_ Lint Terraform files with tflint

### 🐛 Bug Fixes

- _(dot)_ Disambiguate colliding Claude subagent sidechains by parent session
- Correct retired-agent reports, agy exclusions, and leftovers
- _(tasks)_ Let mise run lock add newly declared tools
- _(dot)_ Stop advising recapture for retired agent archives
- _(dot)_ Type cache and prune providers; confirm only emptied caches
- _(agy)_ Start the Remote Control daemon through the agy fish function

### ♻️ Refactor

- [**breaking**] Trim tools, harnesses, and skills for agy-first work
- _(skills)_ Drop four unused skills; fold two into git-delivery
- _(skills)_ Drop agents/openai.yaml host metadata guidance

### 📚 Documentation

- _(agents)_ Rewrite the persona for audience-aware, readable output
- _(agents)_ Add security, agent-ready, and report-shape rules
- _(skills)_ Align report steps with the persona report shape
- _(skills)_ Drop the AgentOps course reference profile from course-development
- _(agents)_ Split communication rules by audience
- _(agents)_ Record the global tool choice rule
- _(agents)_ Add rigor, honesty, and review-speed rules
- _(skills)_ Describe report coverage instead of fixed formats
- Align skills, README, and comments with current behavior

### 🧹 Miscellaneous

- Stop managing the ChromeOS Downloads link
- _(mise)_ Resolve latest only after a one-day release age

## [13.1.0] - 2026-10-24

### 🚀 Features

- _(terminal)_ Tile Zellij panes in columns, add a centred zen tab, and lint mise configs in Neovim
- _(chezmoi)_ Link the ChromeOS Downloads folder and retire the v13 migration shims

### 🐛 Bug Fixes

- _(mise)_ Enable daily automatic self-update on workstation (#107)

### ♻️ Refactor

- _(dot)_ Simplify archive internals, retire lock graphs in full, and lint workflow templates

### 📚 Documentation

- _(skills)_ Trim the catalog, defer bf procedures to upstream, and refresh tool guidance

### 🧹 Miscellaneous

- _(deps)_ Upgrade workstation tools, locks, and the mise 2026.10.18 baseline

## [13.0.0] - 2026-10-21

### 🐛 Bug Fixes

- _(ghostty)_ Keep X11 on every Crostini
- _(cli)_ Name the commands that print JSON or YAML without --json
- _(mise)_ Require mise 2026.10.15 and mise-action v5.2.1

### ♻️ Refactor

- _(dot)_ [**breaking**] Define completion sources in code and simplify internals
- _(skills)_ Fold seven skills into domain guides and delete delegate-tasks

### 📚 Documentation

- _(documentation-site)_ Refresh for Zensical 0.0.71
- _(agents)_ Drop the delegate-reads persona rule

### 🧪 Testing

- _(auth)_ Cover the SSH signing key and admin scope defaults

### 🧹 Miscellaneous

- _(deps)_ Upgrade mise tools to latest
- _(theme)_ Advance the fmind/theme pin
- _(deps)_ Upgrade Neovim plugins
- _(config)_ Drop redundant tool settings and use the LazyVim chezmoi extra
- _(mise)_ Rename the tools task to full and trim aliases and root configs

## [12.2.0] - 2026-10-19

### 🚀 Features

- _(skills)_ Default Dependabot to security updates only
- _(git)_ Sign commits and tags with a per-machine SSH key

### 🐛 Bug Fixes

- _(mise)_ Use github backend for fastfetch universal macOS release (#106)
- _(ghostty)_ Keep GPU rendering on Crostini with GPU support
- _(git)_ Sign annotated tags without breaking plain tags
- _(auth)_ Wait for a timed-out readiness probe only once

### 📚 Documentation

- _(github-repository)_ Add Actions hardening and immutable releases to the settings baseline
- _(skills)_ Correct stale commands, links, and update dates

## [12.1.1] - 2026-10-19

### 🐛 Bug Fixes

- _(mise)_ Keep global installs from rewriting the global lock

### ♻️ Refactor

- _(hooks)_ Send Linux notifications only through notify-send
- _(archive)_ Drop the windowed sync state

### 🧪 Testing

- _(dot)_ Loosen subprocess ceilings that flake under load

## [12.1.0] - 2026-10-18

### 🚀 Features

- _(fish)_ Complete agy 1.4.2 install, mcp add, and plugin flags

### 🐛 Bug Fixes

- _(archive)_ Skip agy transcript entries with truncated content
- _(chezmoi)_ Reject unknown config-merge formats

### ⚡ Performance

- _(agy)_ Start the status line renderer without site imports

### ♻️ Refactor

- _(dot)_ Drop the vestigial dirty guard in pull

### 📚 Documentation

- _(agy)_ Refresh the skill for Antigravity CLI 1.4.2
- _(readme)_ Drop retired roles from the overview illustration

## [12.0.0] - 2026-10-18

### 🚀 Features

- _(agents)_ [**breaking**] Drop shared subagent roles and the Supagents compiler
- _(dot)_ [**breaking**] Speed up usage reports and simplify the CLI

### 🐛 Bug Fixes

- _(lazygit)_ Keep delta diffs readable in narrow panes
- _(mise)_ Hold Mermaid CLI during lock upgrades

### ♻️ Refactor

- _(config)_ Merge config templates and drop default settings

### 📚 Documentation

- _(skills)_ Refresh Zensical, Antigravity, and official skill references

### 🧹 Miscellaneous

- _(deps)_ Upgrade workstation tools and editor plugins

## [11.6.0] - 2026-10-17

### 🚀 Features

- _(agy)_ Manage immediate message delivery and high verbosity

### 🐛 Bug Fixes

- _(dot)_ Reject home trust roots and register pup completions

### 📚 Documentation

- _(bf)_ Sync skill references with Brain Framework 19.0.0

### 🧹 Miscellaneous

- _(deps)_ Lock Brain Framework 19.0.0

## [11.5.0] - 2026-10-16

### 🚀 Features

- _(tools)_ Manage Grok through its official npm package
- _(archive)_ Preserve Claude meta user turns in session bundles
- _(config)_ Grant Google management scopes and Business Profile and PageSpeed APIs
- _(mise)_ Add datadog pup to workstation tools (#105)

### 🐛 Bug Fixes

- _(svg)_ Render previews in an inert image context
- _(svg)_ Embed preview images to avoid macOS file loads
- _(svg)_ Block scripts and network in direct previews
- _(dot)_ Preserve usage evidence and harden unattended operations
- _(skills)_ Preserve artifacts and stop unsafe failure paths

### 🧪 Testing

- _(svg)_ Run the real-browser preview check on Linux CI only

### 🧹 Miscellaneous

- _(tools)_ Refresh verified workstation tools and integration pins

## [11.4.2] - 2026-10-12

### 🐛 Bug Fixes

- Stop child processes interrupted during startup

## [11.4.1] - 2026-10-12

### 🐛 Bug Fixes

- Preserve user data and evidence during maintenance

### 🧹 Miscellaneous

- _(deps)_ Refresh mise, Copier, and action pins

## [11.4.0] - 2026-10-12

### 🚀 Features

- _(nvim)_ Continue Markdown lists on Enter and accept completions with Tab

### 🐛 Bug Fixes

- _(nvim)_ Continue lists in text, commit, and unnamed buffers

## [11.3.1] - 2026-10-12

### 🐛 Bug Fixes

- _(pricing)_ Price Grok Build turns at their served model rate

### 🧪 Testing

- _(nvim)_ Assert the Wayland clipboard only on Linux hosts

## [11.3.0] - 2026-10-12

### 🚀 Features

- _(pricing)_ Add Claude Haiku 5.5 and Grok 4.7 rates

### 🐛 Bug Fixes

- _(archive)_ Surface unreadable session archives and sources
- _(config)_ Fail closed on unreadable or deeply nested YAML
- _(workstation)_ Count macOS speculative pages and survive cache probe failures
- _(nvim)_ Scope branch review to the buffer and keep native clipboards
- _(tasks)_ Validate lock paths and skill metadata, format only staged shell files
- _(skills)_ Bound clipboard input, tighten SVG checks, extract Docs dropdowns

### 📚 Documentation

- _(skills)_ Tighten release, secret, vendor, and template guidance

### ⚙️ Build & CI

- _(deps)_ Upgrade tools and hold Python at 3.14

## [11.2.0] - 2026-10-10

### 🚀 Features

- _(theme)_ Deploy DESIGN.md as the default agent design system
- _(login)_ Reconcile per-machine providers with concurrent probes

## [11.1.2] - 2026-10-09

### 🐛 Bug Fixes

- _(archive)_ Date Copilot usage by its latest turn and keep agy workspaces
- _(usage)_ Treat compact dates as whole days for end bounds
- _(release)_ Report recovery steps when tagging fails
- _(status)_ Classify auth failures narrowly and tidy failed rows
- _(config)_ Follow terminal theme in Copilot and drop empty Grok Stop hook

### 📚 Documentation

- Sync persona and skills with current behavior

### 🧪 Testing

- Bound subprocess calls and merge duplicate cases

### 🧹 Miscellaneous

- _(deps)_ Update neovim to 0.12.6

## [11.1.1] - 2026-10-09

### 🐛 Bug Fixes

- _(ci)_ Check sensitive values without rejecting macOS paths

## [11.1.0] - 2026-10-09

### 🚀 Features

- Improve workstation diagnostics and dot shortcuts

### 🐛 Bug Fixes

- _(pricing)_ Correct Sonnet 5.5 cache read estimates
- Align provider scopes and agent context hooks

## [11.0.2] - 2026-10-07

### ♻️ Refactor

- _(skills)_ Drop social-post and agent-loops, rename three skills

## [11.0.1] - 2026-10-07

### 🐛 Bug Fixes

- _(fish)_ Preserve Darwin Homebrew path precedence over /usr/local/bin (#103)

### 📚 Documentation

- _(skills)_ Align bf with Brain Framework 18.3.0

### 🧹 Miscellaneous

- _(deps)_ Lock Brain Framework 18.3.0

## [11.0.0] - 2026-10-07

### 🚀 Features

- _(nvim)_ Switch to native Copilot, live Markdown preview, and git base keymaps
- _(git)_ Add a dt alias for Neovim's directory difftool
- _(cli)_ [**breaking**] Add login --check, status --fetch, and agent-facing help contracts
- _(agent)_ [**breaking**] Count OpenCode steps and model requests with parser 11 and a shared host registry

### ♻️ Refactor

- _(system)_ Unify the cache and prune registry and group nested orphans

### 📚 Documentation

- _(skills)_ Tighten the catalog and refresh tool guidance

### 🧪 Testing

- _(delegate-tasks)_ Outlast the kill grace in the leaked-grandchild check

### ⚙️ Build & CI

- _(tasks)_ Gate releases on network scans and verify every lock entry

### 🧹 Miscellaneous

- _(security)_ Accept the cf lock's sharp advisory until miniflare upgrades
- Format the v10.1.2 changelog
- _(deps)_ Upgrade mise tools and Python dependencies
- _(mise)_ Disable agents-cli usage telemetry

## [10.1.2] - 2026-10-06

### ♻️ Refactor

- _(skills)_ Fold containerize into docker and update-ignores into repository-maintenance
- _(agents)_ Keep four shared roles in exact agent directories
- _(deploy)_ Install the dot CLI with uv tool install

### 📚 Documentation

- _(skills)_ Keep image pins in project locks and drop the dot command table
- Trim the persona, project rules, and redundant README illustrations
- _(skills)_ Mirror the bf-action skill of Brain Framework 18.2.0

### 🧪 Testing

- Deflake the chezmoi fixture and archive lock race

### 🧹 Miscellaneous

- _(shell)_ Simplify editor, pager, ignore, and database preset config
- _(deps)_ Upgrade typer, workstation tools, and Neovim plugins
- _(deps)_ Lock Brain Framework 18.2.0

## [10.1.1] - 2026-10-06

### 🐛 Bug Fixes

- Support custom meminfo on darwin and deflake agy test timeout
- _(security)_ Keep SSH, gws, and cloud credentials out of searches
- _(agy)_ Merge user hooks and reload systemd drop-ins on change
- _(config)_ Ignore .DS_Store globally and let gh use nvim-tty
- _(hooks)_ Format the editor wrapper on commit
- _(delegate-tasks)_ Keep the canceled state when a worker ignores SIGTERM
- _(dot)_ Name the move-aside step for unreadable transcripts
- _(skills)_ Name missing guide markers instead of a no-op fix
- _(skills)_ Correct stale commands, policies, and template defaults

### 📚 Documentation

- _(skills)_ Trim duplicated archive and pin guidance

### 🧪 Testing

- Deflake timing-bound tests and drop dead fixtures

### 🧹 Miscellaneous

- _(deps)_ Upgrade usage, a neovim plugin, and template pins

## [10.1.0] - 2026-10-06

### 🚀 Features

- Add cache/trust JSON, doctor discovery, and agent shell defaults
- _(doctor)_ Report caller-environment checks as non-failing notes
- Fail fast instead of opening nvim without a terminal

### 🧹 Miscellaneous

- Drop release-age cooldowns from npm, Dependabot, and skills
- _(deps)_ Upgrade tools, theme pin, and editor plugins

## [10.0.0] - 2026-10-05

### ♻️ Refactor

- [**breaking**] Trim unused commands, release publishing, and gates
- Lead rules with bold summaries and open subagent roles

## [9.0.3] - 2026-10-04

### 🐛 Bug Fixes

- _(auth)_ Copy the GitHub device code through X11 on Crostini
- _(codex)_ Leave a converged config in the layout Codex wrote

## [9.0.2] - 2026-10-04

### 🐛 Bug Fixes

- _(skills)_ Publish the Python starter through Trusted Publishing only

### 🧹 Miscellaneous

- _(config)_ Retire removal markers that every workstation applied
- _(secrets)_ Retire the unused JULES_API_KEY seed

## [9.0.1] - 2026-10-04

### 🐛 Bug Fixes

- _(git)_ Match the chezmoi source include through symlinked paths

## [9.0.0] - 2026-10-04

### 🚀 Features

- _(secrets)_ [**breaking**] Retire dot secret publish and the personal PyPI token
- _(auth)_ Own brain-sensor Workspace scopes and flag plaintext gh tokens
- _(git)_ Commit personal checkouts with the personal email
- _(agents)_ Register the brain SessionStart hook for Claude and Codex
- _(archive)_ Resolve agy workspaces, follow archived Codex rollouts, and prove current transcripts

### 🐛 Bug Fixes

- _(cli)_ Report Cancelled. on interrupted commands and drop dead Copilot doctor branches
- _(fish)_ Export the fzf theme only once chezmoi fetched it

### 📚 Documentation

- _(skills)_ Correct stale commands, links, and tool contracts

### 🧪 Testing

- _(release)_ Keep release wait tests with the release suite

### ⚙️ Build & CI

- _(cd)_ Gate releases on macOS tests and outlast the publish bounds
- _(mise)_ Require mise 2026.10.2 and lock template formatters

## [8.4.0] - 2026-10-04

### 🚀 Features

- _(cache)_ Label each provider in a multi-provider report
- _(agent)_ Fail context checks on duplicate skill names
- _(skills)_ Optimize the catalog and give colliding skills unique names

### 🐛 Bug Fixes

- _(cli)_ Keep Fish completion candidates whole and on one line
- _(agent)_ Name date-filter time bases and reject zero-length windows
- _(secret)_ Supply scoped credentials without reading dot.yaml
- _(trust)_ Report when no harness has state to trust

### ♻️ Refactor

- _(process)_ Classify probe timeouts by error type
- _(tasks)_ Drop an unused release helper and a redundant audit guard

### 📚 Documentation

- _(dot-cli)_ Document scoped secrets, trust notices, cache labels, and date rules
- Illustrate the README and add an SVG illustration standard

### 🧪 Testing

- _(agy)_ Keep the registry sentinel out of macOS temporary paths
- _(clipboard)_ Pin the Sommelier signal in backend selection cases

### ⚙️ Build & CI

- Drop redundant ignore patterns and widen format and lint coverage
- _(tools)_ Drop harper-ls and its Neovim prose LSP

### 🧹 Miscellaneous

- _(deps)_ Refresh locked tools and sidecar dependency graphs

## [8.3.0] - 2026-10-04

### 🚀 Features

- _(theme)_ Fetch the lazygit theme and guard copied theme blocks
- _(shell)_ End-mark managed shell blocks and migrate legacy ones

### ♻️ Refactor

- _(config)_ Retire completed host migrations and bridges
- _(skills)_ Replace the lexical routing fixture with package and budget checks
- _(dot)_ Simplify CLI internals and the release task

### 📚 Documentation

- _(agy)_ Document agy 1.2.16 modes, remote control, and SDK usage

### 🧪 Testing

- _(process)_ Let the SIGTERM timeout case outlast loaded interpreter startup

## [8.2.0] - 2026-10-03

### 🚀 Features

- _(agents)_ Replace verifier with security-reviewer
- _(agents)_ Expand shared roles and rename reviewer to code-reviewer
- _(skills)_ Add clipboard skill
- _(agy)_ Add structured review, project sync, and status display
- _(dot)_ Add doctor --headroom and concise agent context checks

### 🐛 Bug Fixes

- _(tasks)_ Target the dot project explicitly in uv tasks

### 📚 Documentation

- _(skills)_ Ship Zensical starter templates for documentation sites

### 🧪 Testing

- _(agy)_ Cover review task, project sync, and status display

### ⚙️ Build & CI

- _(tools)_ Add ffmpeg, harper-ls, and typos; drop kube-linter

## [8.1.3] - 2026-10-03

### 📚 Documentation

- _(skills)_ Align bf-use with Brain Framework 18.1.1

### 🧹 Miscellaneous

- _(deps)_ Lock Brain Framework 18.1.1

## [8.1.2] - 2026-10-03

### 📚 Documentation

- _(skills)_ Align bf-use with Brain Framework 18.1.0

### 🧹 Miscellaneous

- _(deps)_ Lock Brain Framework 18.1.0

## [8.1.1] - 2026-10-03

### 🐛 Bug Fixes

- _(mise)_ Serialize Trivy tasks that share the vulnerability database

## [8.1.0] - 2026-10-03

### 🚀 Features

- _(theme)_ Pin fmind/theme externals to a checksummed commit

### 🐛 Bug Fixes

- _(skills)_ Pin mise in shipped workflow and mise templates

### ⚙️ Build & CI

- Run starter contracts on Linux

## [8.0.0] - 2026-10-03

### 🚀 Features

- _(cli)_ [**breaking**] Unify JSON envelopes, GitHub host, and short flags

### 🐛 Bug Fixes

- _(chezmoi)_ Refuse to replace host skill directories and end shell blocks with a newline

### 📚 Documentation

- _(skills)_ Give Colab auth and skill registration single owners

### 🧹 Miscellaneous

- Exclude generated locks from ripgrep and fd searches
- _(mise)_ Run the watched test suite once at startup
- _(deps)_ Upgrade tools, tool environments, and Neovim plugins

## [7.13.0] - 2026-10-03

### 🚀 Features

- _(auth)_ Add `dot login colab` with required ADC scopes and verified session access

### 📚 Documentation

- _(skills)_ Align bf-use with Brain Framework 18

### 🧹 Miscellaneous

- _(deps)_ Lock Brain Framework 18.0.0

## [7.12.0] - 2026-10-02

### 🚀 Features

- _(mise)_ Add sonarqube-cli to workstation tools (#97)
- _(mise)_ Add cloudflare cf cli (#98)
- _(nvim)_ Add <leader>fh keymap to show and copy full file path (#99)
- _(mise)_ Adopt lockfile revision 3 and refresh the tool baseline
- _(agents)_ Disable claude.ai skill sync and tighten harness settings
- _(agy)_ Prune stale Remote Control registry entries

### 🐛 Bug Fixes

- _(fish)_ Return to the shell when Zellij exits
- _(trust)_ Note inherited Copilot trust for skipped repositories
- _(dot)_ Correct usage accounting and harden session archiving
- _(chezmoi)_ Skip keyless bf credentials and survive Crostini OOM kills
- _(security)_ Require mise 2026.10.0 and tighten scans, CI, and defaults
- _(config)_ Correct Atuin, Ghostty, Neovim, and app defaults
- _(gws)_ Keep smart-chip text in document exports
- _(skills)_ Accept max effort in deleguate-tasks

### 📚 Documentation

- _(kaggle)_ Schedule competition deadline reminders
- Synchronize skills and README with dot behavior
- _(skills)_ Align bf-use with Brain Framework 17
- _(skills)_ Align skills with current tools and repository practice

### 🧪 Testing

- Keep usage-error and submodule tests independent of CI color and Git identity

### 🧹 Miscellaneous

- _(deps)_ Upgrade tools and Neovim plugins
- _(deps)_ Lock Brain Framework 16.1.1 and Claude Code 2.1.285
- _(deps)_ Bump the actions group across 2 directories with 3 updates (#96)
- _(deps)_ Lock Brain Framework 17.0.0

## [7.11.0] - 2026-09-29

### 🚀 Features

- _(workspace)_ Add reactions, media, activity, support, and profile scopes

### 📚 Documentation

- _(skills)_ Align bf-use with Brain Framework 16.1

### 🧹 Miscellaneous

- _(deps)_ Lock Brain Framework 16.1.0

## [7.10.0] - 2026-09-29

### 🚀 Features

- _(agent)_ Notify on idle turns and use native harness attention
- Add .ignore template and project search guidelines

### 📚 Documentation

- _(skills)_ Align bf-use with Brain Framework 15
- _(skills)_ Align bf-use with Brain Framework 16

### 🧪 Testing

- Isolate tests from the repository Git exports to hooks

### 🧹 Miscellaneous

- _(deps)_ Lock Brain Framework 15.0.0
- _(deps)_ Upgrade workstation tools, dependencies, and plugins
- _(deps)_ Lock Brain Framework 16.0.1

## [7.9.1] - 2026-09-28

### 🐛 Bug Fixes

- Keep the Brain Framework config directory private

### 📚 Documentation

- _(skills)_ Align bf-use with Brain Framework 14
- _(skills)_ Correct bf-use execution, schedule and attention rules

### 🧹 Miscellaneous

- _(deps)_ Update Brain Framework to 14.0.0

## [7.9.0] - 2026-09-27

### 🚀 Features

- Integrate shared agents and preserve complete archive usage
- Adopt strict Supagents 1.4 verification

### 🐛 Bug Fixes

- Prevent bytecode races during chezmoi checks

### ⚙️ Build & CI

- Adopt supagents 1.3.0 from PyPI

## [7.8.0] - 2026-09-26

### 🚀 Features

- _(secrets)_ Add OpenRouter management key for usage reporting

### 🐛 Bug Fixes

- Harden CLI accounting, tooling, and operational guidance

### 🧪 Testing

- Resolve mise configuration paths on macOS

### 🧹 Miscellaneous

- _(agents)_ Update Brain Framework to 12.0.0 and its bf-use guidance
- _(deps)_ Update Brain Framework to 12.0.2

## [7.7.1] - 2026-09-25

### 🐛 Bug Fixes

- Harden lockfile recovery and workstation upgrades

### 📚 Documentation

- _(skills)_ Mirror Brain Framework 11 guidance in bf-use

### 🧹 Miscellaneous

- _(deps)_ Upgrade Brain Framework to 11.0.0

## [7.7.0] - 2026-09-25

### 🚀 Features

- _(workstation)_ Integrate Brain Framework
- _(nvim)_ Enhance buffer deletion, snacks pickers, and formatting

### 🐛 Bug Fixes

- Harden test runner, macos locks, starters, and tool audit (#94)
- Qualify macOS runtime and audit configured tool versions

### 📚 Documentation

- _(skills)_ Mirror Brain Framework guidance in bf-use
- _(skills)_ Mirror the Brain Framework assets folder guidance
- _(skills)_ Fix lefthook staged leaks task reference

### 🧹 Miscellaneous

- _(deps)_ Upgrade Brain Framework to 9.1.0
- _(deps)_ Upgrade Brain Framework to 9.2.0

## [7.6.0] - 2026-09-24

### 🚀 Features

- _(workstation)_ Support local configs, dynamic claude env, and bitwarden/vault tools (#93)

### 🧹 Miscellaneous

- _(deps)_ Upgrade FKF to 8.2.2
- _(workstation)_ Merge remote config support with FKF upgrade
- _(workstation)_ Remove FKF integration

## [7.5.0] - 2026-09-24

### 🚀 Features

- _(skills)_ Add dot-verify and run it before every dot-release

## [7.4.0] - 2026-09-24

### 🚀 Features

- _(dot)_ Add dot orphan and report retained sessions in agent doctor

### 🧹 Miscellaneous

- _(deps)_ Upgrade FKF to 8.2.1
- _(deps)_ Upgrade workstation tools, drop the Colab kernel pin, and keep acli completions
- _(pricing)_ Refresh API prices and add missing GPT-5 and dated Claude models

## [7.3.0] - 2026-09-23

### 🚀 Features

- Lock tool dependency graphs and harden archives, hooks, and trust

### 🧹 Miscellaneous

- _(mise)_ Lock fkf 8.0.1
- _(fkf)_ Lock fkf 8.1.0 and sync the learning guide
- _(mise)_ Update fmind CLI to 2.0.1

## [7.2.0] - 2026-09-23

### 🚀 Features

- _(fkf)_ Declare FKF 8 bases, hourly updates and the knowledge skill

### 🧹 Miscellaneous

- _(mise)_ Lock fkf 8.0.0

## [7.1.0] - 2026-09-22

### 🚀 Features

- _(bootstrap)_ Defer hooks until tools install and add full task
- _(security)_ Narrow workspace trust and harden release, deploy, and hooks

## [7.0.4] - 2026-09-21

### 📚 Documentation

- _(security)_ Add audit coverage records and AI boundary checks

## [7.0.3] - 2026-09-20

### 🐛 Bug Fixes

- _(release)_ Include dependency upgrades in patch releases

### 🧹 Miscellaneous

- _(deps)_ Upgrade workstation tools and Neovim plugins

## [7.0.2] - 2026-09-20

### 🐛 Bug Fixes

- Harden session archives and streamline workstation workflows

## [7.0.1] - 2026-09-19

### 🐛 Bug Fixes

- _(release)_ Resolve publication notes from the repository root

## [7.0.0] - 2026-09-19

### 🚀 Features

- _(dot)_ Add fish completions for extra mise tools (#91)
- _(mise)_ Merge optional tool extras into workstation baseline (#92)
- _(workstation)_ Refresh tool defaults, retire cursor and terraform
- _(dot)_ Add dot trust to pre-accept harness folder trust
- _(workstation)_ Trust mise configs under home and approve brain MCP
- _(agent)_ [**breaking**] Keep the latest copy per session and capture by incremental sync
- _(harness)_ Keep only notify hooks and clear retired capture events
- _(secrets)_ Replace shell exports with scoped credentials

### 🐛 Bug Fixes

- _(workstation)_ Rebuild the bat theme cache in the same apply
- _(workstation)_ Restore zellij normal mode by default
- _(dot)_ Keep Ctrl+C responsive at the prune confirmation
- _(archive)_ Keep the last measured usage when extraction fails
- _(auth)_ Treat expired gcloud sessions as needing login
- _(release)_ Accept only plain release version tags
- _(archive)_ Serialize publication and keep sync previews read-only
- _(docs)_ Correct credential imports before release

### ♻️ Refactor

- _(dot)_ Harden archive, process, and release tasks
- _(skills)_ Merge planning and script guides, drop cursor and jules

### 📚 Documentation

- Sync README and AGENTS with the workstation changes
- Fix stale CLI migration, notification, and uninstall notes
- _(dot)_ Document the v3 session store, sync-only capture, and agent doctor checks

### ⚙️ Build & CI

- Split local and network checks and stage release publishing

### 🧹 Miscellaneous

- _(deps)_ Update Tree-sitter plugin

## [6.3.2] - 2026-09-18

### 🐛 Bug Fixes

- _(workstation)_ Include pending health and configuration fixes

## [6.3.1] - 2026-09-17

### 🐛 Bug Fixes

- _(agent)_ Restore hooks and improve desktop notifications

## [6.3.0] - 2026-09-17

### 🚀 Features

- _(mise)_ Modularize tool extras and add cloud, data, and cluster skills (#90)
- Add model-providers skill and configure openrouter for opencode

### 🐛 Bug Fixes

- _(mise)_ Bundle pgcli PostgreSQL client libraries

## [6.2.1] - 2026-09-16

### 🐛 Bug Fixes

- _(test)_ Normalize colored context validation errors

## [6.2.0] - 2026-09-16

### 🚀 Features

- _(skills)_ Consolidate catalog and secure upgrades

## [6.1.0] - 2026-09-16

### 🚀 Features

- _(agy)_ Update completions, features reference, and task tests
- _(skills)_ Add copier skill and template defaults
- _(skills)_ Enrich task delegation outputs and update tracking docs

### 🐛 Bug Fixes

- _(test)_ Strip ansi escapes and add delegation batch script

### 📚 Documentation

- _(skills)_ Refine cli contracts and delegation tracking guidelines

### 🧪 Testing

- _(skills)_ Test native agy defaults and typecheck script

## [6.0.1] - 2026-09-16

### 🐛 Bug Fixes

- _(test)_ Neutralize runner color in session window CLI test

## [6.0.0] - 2026-09-16

### 🚀 Features

- _(cli)_ [**breaking**] Consolidate agent stats and modernize cli contracts
- _(skills)_ Add deleguate-tasks skill

## [5.2.0] - 2026-09-15

### 🚀 Features

- _(skills)_ Add terms-review and agy repository indexing

## [5.1.1] - 2026-09-15

### 🐛 Bug Fixes

- _(cli)_ Keep prune confirmation responsive to interrupts

## [5.1.0] - 2026-09-15

### 🚀 Features

- Add a2a CLI and link upstream releases across skills
- _(theme)_ Wire fmind/theme v2.1.0 across every themed tool
- _(theme)_ Wire lualine and bump fmind/theme to v2.2.0
- Adopt light theme, Google Sans fonts, and new skills
- _(mise)_ Establish shared tool baseline and prune unused tools
- _(workstation)_ Refine fonts, notifications, and tool defaults

### 🐛 Bug Fixes

- _(theme)_ Follow upstream main and refresh externals on apply
- Harden archive cleanup and terminal cancellation tests

### 📚 Documentation

- _(skills)_ Update langchain and langgraph for v1 APIs
- _(skills)_ Document resource budgets and refresh references

### 🧪 Testing

- Give the harness renderer the theme_variant it now needs

### 🧹 Miscellaneous

- _(deps)_ Upgrade toolchain and dependency locks

## [5.0.2] - 2026-09-11

### 🐛 Bug Fixes

- _(dot)_ Drop GITHUB_ACTIONS from the starter contract environment

## [5.0.1] - 2026-09-11

### 🐛 Bug Fixes

- _(dot)_ Keep starter contracts color-free so CD assertions hold

## [5.0.0] - 2026-09-11

### 🚀 Features

- [**breaking**] Overhaul the Python experience and consolidate the skill catalog

### 🐛 Bug Fixes

- _(cursor)_ Install cursor-agent via bootstrap hook instead of mise (#88)
- Document every --json flag and align managed defaults

## [4.1.0] - 2026-09-10

### 🚀 Features

- Expand agent skills and modularize mise tasks

## [4.0.0] - 2026-09-10

### 🐛 Bug Fixes

- _(dot)_ Version statistics schemas after removing legacy counters

### ♻️ Refactor

- _(dot)_ [**breaking**] Remove legacy formats and start a fresh archive

## [3.0.1] - 2026-09-10

### 🐛 Bug Fixes

- _(ci)_ Make signal and shell contracts portable across runners
- _(cloud-run)_ Reject invalid inputs without relying on errexit

## [3.0.0] - 2026-09-10

### 🚀 Features

- Expand agent harnesses and skill catalog
- _(dot)_ [**breaking**] Simplify runtime and unify transactional session archives

### 🐛 Bug Fixes

- _(dot)_ Open browser on workspace login and drop keep scope (#85)
- _(dot)_ Fix d2 backend and make tool completions non-blocking (#86)
- _(opencode)_ Restore template delimiters in modify_opencode.json (#87)

### 🧹 Miscellaneous

- Merge upstream OpenCode template repair

## [2.1.0] - 2026-09-09

### 🚀 Features

- Add opencode agent harness and marimo support

## [2.0.1] - 2026-09-08

### 🐛 Bug Fixes

- _(deploy)_ Verify installed CLI via version option

## [2.0.0] - 2026-09-08

### 🐛 Bug Fixes

- _(test)_ Resolve darwin parity and deploy script errexit validation (#84)

### ♻️ Refactor

- [**breaking**] Simplify dot CLI and agent workflows

## [1.27.0] - 2026-09-06

### 🚀 Features

- _(dot)_ Migrate CLI from Go to Python

### 🐛 Bug Fixes

- Harden tooling, agent workflows, and validation contracts
- _(ci)_ Make Python gate environment-independent

### ♻️ Refactor

- Streamline scripts, agent skill catalog, and tool configs

## [1.26.2] - 2026-09-04

### 📚 Documentation

- _(mermaid)_ Require clear human-readable labels in diagram standard

## [1.26.1] - 2026-09-04

### 🐛 Bug Fixes

- Upgrade tools and handle darwin symlinks in prune validation (#82)

### 🧹 Miscellaneous

- _(mise)_ Update tool and neovim plugin lockfiles

## [1.26.0] - 2026-09-04

### 🚀 Features

- _(skills)_ Update global skills and tooling contracts
- _(dot)_ Add agent usage tracking and expand skills catalog

## [1.25.1] - 2026-08-30

### 🐛 Bug Fixes

- _(mise)_ Use musl assets for atuin and update tool locks

## [1.25.0] - 2026-08-30

### 🚀 Features

- _(skills)_ Expand workflows and release verification

## [1.24.0] - 2026-08-29

### 🚀 Features

- _(mise)_ Add fgraph tool

## [1.23.0] - 2026-08-27

### 🚀 Features

- _(config)_ Update lazygit, copilot, and fish environment (#80)
- _(secrets)_ Add UV_PUBLISH_TOKEN for package publishing

## [1.22.1] - 2026-08-23

### 🐛 Bug Fixes

- _(dot)_ Drop keep scope and extend session retention

## [1.22.0] - 2026-08-23

### 🚀 Features

- _(mise)_ Add acli tool and update lockfiles
- _(dot)_ Add contacts.other and keep scopes to default workspace login

## [1.21.0] - 2026-08-22

### 🚀 Features

- _(skills)_ Add full-review skill for repo health audits

### 🐛 Bug Fixes

- _(grok)_ Require the exact install path for the bootstrap idempotency check
- _(agent)_ Prune Grok's chat_history.jsonl sibling with its transcript
- _(skills)_ Correct stale version pins and a renamed task reference

### 🧹 Miscellaneous

- _(deps)_ Upgrade mise tools, Go modules, and formatter plugins

## [1.20.0] - 2026-08-21

### 🚀 Features

- _(grok)_ Enable native auto-update and bootstrap hook (#79)
- _(nvim)_ Enable inline buffer image previews in snacks.nvim

## [1.19.0] - 2026-08-16

### 🚀 Features

- _(grok)_ Enable vim editing in the prompt

## [1.18.3] - 2026-08-16

### 📚 Documentation

- _(fish)_ Drop the GROK_WEB_FETCH rationale comment

### 🧹 Miscellaneous

- _(deps)_ Bump mason-lspconfig.nvim

## [1.18.2] - 2026-08-16

### 🐛 Bug Fixes

- _(grok)_ Correct the lock note now that mise checksums grok

### 🧹 Miscellaneous

- _(deps)_ Upgrade mise toolchain and Neovim plugins

## [1.18.1] - 2026-08-16

### 🐛 Bug Fixes

- _(chezmoi)_ Prune stale agent config keys and pin compat sessions

## [1.18.0] - 2026-08-16

### 🚀 Features

- _(grok)_ Integrate Grok Build CLI as a first-class agent

## [1.17.1] - 2026-08-14

### 🐛 Bug Fixes

- _(mise)_ Use asdf backend for ollama on macOS (#76)

### 🧹 Miscellaneous

- _(deps)_ Update stack templates, skills, and tool pins
- _(deps)_ Update lockfiles and bump default antigravity model

## [1.17.0] - 2026-08-11

### 🚀 Features

- _(skills)_ Add handover skill and GOTH asset bundling

## [1.16.0] - 2026-08-10

### 🚀 Features

- _(dot)_ Add 1-letter path aliases for agent and query commands

## [1.15.2] - 2026-08-10

### ♻️ Refactor

- _(dot)_ Remove externals pull dirs and update agent clean prefixes

## [1.15.1] - 2026-08-10

### 🧹 Miscellaneous

- _(mise)_ Remove ollama

## [1.15.0] - 2026-08-09

### 🚀 Features

- _(dot,nvim)_ Add completion tools and fix likec4 loading

## [1.14.1] - 2026-08-09

### 🐛 Bug Fixes

- _(k3d)_ Remove custom eviction hard kubelet argument

## [1.14.0] - 2026-08-09

### 🚀 Features

- _(skills)_ Merge the product lifecycle into product-loop and rename code-review to diff-review

### 🐛 Bug Fixes

- _(dot)_ Stop verify from reporting healthy tools as broken
- _(k8s-local)_ Move ingress off 8080/8443 and stop DiskPressure from blocking scheduling

## [1.13.1] - 2026-08-08

### 🐛 Bug Fixes

- _(dot)_ Compare evaluated paths in the skill resource containment check

## [1.13.0] - 2026-08-08

### 🚀 Features

- _(skills)_ Add twenty skills and tighten the repository gate

## [1.12.1] - 2026-08-07

### 🐛 Bug Fixes

- _(dot)_ Remove just from completions

## [1.12.0] - 2026-08-07

### 🚀 Features

- _(skills)_ Add skills for cloud-run, hugo, sops-secrets, terraform-stack, and typst

## [1.11.1] - 2026-08-07

### 📚 Documentation

- _(agents)_ Update global instructions and chezmoiignore

## [1.11.0] - 2026-08-06

### 🚀 Features

- _(tools)_ Add slack-cli

## [1.10.7] - 2026-08-04

### 🐛 Bug Fixes

- _(chezmoi)_ Drop leading slashes rejected by chezmoi 2.72
- _(mise)_ Authenticate GitHub API with the gh CLI token

### 🧹 Miscellaneous

- _(mise)_ Build in the all gate and refresh lockfiles
- _(nvim)_ Refresh LazyVim plugin lockfile

## [1.10.6] - 2026-08-04

### 🐛 Bug Fixes

- _(mise)_ Align task execution directories and binary paths (#74)
- _(mise)_ Pin task directories to config_root instead of cwd

## [1.10.5] - 2026-08-02

### 📚 Documentation

- _(agents)_ Require language identifier for markdown code blocks

## [1.10.4] - 2026-08-02

### 🐛 Bug Fixes

- _(claude)_ Update model identifier to opus[1m]

## [1.10.3] - 2026-08-02

### ♻️ Refactor

- _(skills)_ Align skill declarations and update contract tests

## [1.10.2] - 2026-08-02

### ♻️ Refactor

- _(release)_ Simplify release tag workflow and reapply dot binary

## [1.10.1] - 2026-08-02

### 🐛 Bug Fixes

- _(dot)_ Increase default capability probe timeout to 15s

## [1.10.0] - 2026-08-02

### 🚀 Features

- _(verify)_ Gate install freshness on build inputs and redeploy post-commit

### 🐛 Bug Fixes

- _(cluster)_ Create the local cluster when no k3d cluster exists

### 🧹 Miscellaneous

- _(upgrade)_ Bump global tools and Neovim plugins

## [1.9.0] - 2026-08-02

### 🚀 Features

- _(github)_ Add agent-runnable issue queue
- _(release)_ Gate publication on exact-head CI
- _(dot)_ Emit bounded and redacted project context
- _(agent)_ Add cross-agent discovery and hook doctor
- _(cluster)_ Collect bounded sanitized diagnostics
- _(security)_ Add scheduled full-history scans
- _(stacks)_ Resolve exact local dependency source
- _(skill)_ Add exact-head release audit
- _(skill)_ Add cross-cutting repository review
- _(agent)_ Add versioned session query exports
- _(agent)_ Sync Copilot sessions from personal hook (#69)
- _(skill)_ Add evidence-first project backlog (#70)
- _(skill)_ Add bounded Kubernetes review (#71)
- _(skill)_ Add cooperative issue execution (#72)
- _(config)_ Update root directories for fmind, fmind-ai, and mlops-courses
- _(dot)_ Unify agent sources, add configurable bounds, simplify bootstrap

### 🐛 Bug Fixes

- _(verify)_ Probe CLI capabilities instead of shims
- _(ai)_ Pack diffs with explicit omission evidence
- _(agent)_ Make session ingestion lineage-safe
- _(prune)_ Retain raw sessions until verified
- _(cluster)_ Isolate and verify kubeconfig targets
- _(bootstrap)_ Verify pinned installers
- _(bootstrap)_ Trust nested mise configs hermetically
- _(verify)_ Support Helm 4 capability probe (#73)

### ♻️ Refactor

- _(mise)_ Separate update and convergence phases

### 🧪 Testing

- _(docs)_ Validate agent command contracts
- _(ci)_ Validate workflows and skill contracts

## [1.8.0] - 2026-07-31

### 🚀 Features

- _(dot)_ Consolidate prune command into dot cli and refine skills

## [1.7.3] - 2026-07-31

### 🐛 Bug Fixes

- _(skills)_ Correct inaccurate commands and broken hook ordering

### 🧹 Miscellaneous

- _(prune)_ Include the antigravity brain dir in agent transcript pruning

## [1.7.2] - 2026-07-31

### 🐛 Bug Fixes

- _(claude)_ Keep Claude Code runtime settings across chezmoi applies

### 🧪 Testing

- _(dot)_ Expand unit test coverage across dot cli subcommands

## [1.7.1] - 2026-07-31

### ♻️ Refactor

- _(dot)_ Drop the duplicate agent notify subcommand

### 🧹 Miscellaneous

- _(mise)_ Re-sync the global lockfile with installed platforms

## [1.7.0] - 2026-07-31

### 🚀 Features

- _(dot)_ Notify desktop on agent stop and session end

### 🐛 Bug Fixes

- _(ci)_ Lock trivy and restore a green cross-platform pipeline
- _(check)_ Render chezmoi against a seeded config so CI can validate it
- _(dot)_ Stub the platform browser opener so macOS tests pass

### ♻️ Refactor

- _(dot)_ Resolve command alias collisions

## [1.6.0] - 2026-07-31

### 🚀 Features

- Update dot CLI agent tools, dotfiles tasks, and skills

### 🧹 Miscellaneous

- _(claude)_ Remove DISABLE_TELEMETRY setting

## [1.5.0] - 2026-07-16

### 🚀 Features

- _(skills)_ Add visual and presentation skills

## [1.4.4] - 2026-07-15

### 🧹 Miscellaneous

- _(mise)_ Update lockfile

## [1.4.3] - 2026-07-15

### 🧹 Miscellaneous

- Ignore local skills, remove completions hook, update k8s docs

## [1.4.2] - 2026-07-14

### 🧹 Miscellaneous

- _(gh)_ Remove prefer_editor_prompt

## [1.4.1] - 2026-07-14

### 📚 Documentation

- _(agents)_ Allow direct push to main branch

## [1.4.0] - 2026-07-14

### 🚀 Features

- _(bash)_ Add mise activation and paths

## [1.3.0] - 2026-07-14

### 🚀 Features

- _(skills)_ Add dependabot skill

## [1.2.4] - 2026-07-13

### 🧹 Miscellaneous

- Configure lsd and disable slsa attestations in mise

## [1.2.3] - 2026-07-13

### ♻️ Refactor

- Replace eza with lsd

## [1.2.2] - 2026-07-12

### 🐛 Bug Fixes

- _(mise)_ Pin gws to 0.22.4 for glibc compatibility

## [1.2.1] - 2026-07-12

### 🧹 Miscellaneous

- Add hadolint linter and migrate lazygit config

## [1.2.0] - 2026-07-12

### 🚀 Features

- _(dot)_ Add agent session log management command
- _(dot)_ Improve CLI commands, tests, and configuration files

### ♻️ Refactor

- _(dot)_ Consolidate gcloud login and add python-script skill

## [1.1.1] - 2026-07-08

### ♻️ Refactor

- Trim cliff.toml defaults and dot-release skill

## [1.1.0] - 2026-07-08

### 🚀 Features

- _(dot)_ Add release command and html-slides skill

## [1.0.0] - 2026-07-06

### 🚀 Features

- Initial public release
