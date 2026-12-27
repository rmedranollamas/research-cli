---
name: gemini-research
description: Perform deep research, fast grounded search, and image generation using the Gemini Interactions API via the research CLI. Use when the user needs in-depth information, technical analysis, comprehensive reports, or grounded quick answers.
---

# Gemini Deep Research Skill

Run long-running Deep Research tasks, fast grounded search, image generation, and local task history queries using the `research` CLI.

## Prerequisites

- `RESEARCH_GEMINI_API_KEY`: Required Gemini API key with access to the v1alpha Interactions API.
- `research` binary:
  - From a platform release archive (`<os>.<arch>.research-cli.tar.gz`), invoke the bundled `scripts/research`.
  - From a source/git install, invoke `research` on `PATH` (install via `install.sh` or `go build -o research .`).

## Commands

### Deep Research (`run`)

Start a new deep research task (default agent: `deep-research-preview-04-2026`; max: `deep-research-max-preview-04-2026`).

```bash
research run "The impact of solid-state batteries on the EV industry"
```

### Fast Search (`search`)

Run a quick grounded search using `gemini-3-flash-preview`.

```bash
research search "Latest changes in the Gemini Interactions API"
```

### Check Status (`status`)

Poll an existing interaction by ID.

```bash
research status <interaction_id>
```

### Generate Image (`generate-image`)

Generate an image using `gemini-3-pro-image-preview`.

```bash
research generate-image "A clean product render of a brass desk lamp" -o lamp.png
```

### Task History (`list` / `show`)

List recent local research tasks or display a stored report.

```bash
research list
research show <task_id>
```
