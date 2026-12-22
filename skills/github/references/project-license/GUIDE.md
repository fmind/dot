---
name: project-license
description: "Choose, write, and declare a repository LICENSE (MIT, CC-BY-4.0, or proprietary) by namespace and content."
---

# Project License

Select, write, and declare a repository's `LICENSE` from its namespace, visibility, and content.

[repository](../repository/GUIDE.md) owns GitHub settings, and [bootstrap](../bootstrap.md) calls this guide during scaffolding.

## Workflow

### 1. Inspect namespace and existing license

- Check existing license files and repository metadata without printing raw Git remotes (which may embed credentials).
- Keep any existing license unless explicitly asked to replace it.

```bash
ls LICENSE*
gh repo view --json nameWithOwner,isPrivate,licenseInfo
```

### 2. Select the matching license

- **Public `fmind` code**: Copy [MIT](templates/MIT) as `LICENSE`.
- **Written course material** (lessons, exercises, prose such as `fmind/mlops-coding-course`): Fetch CC-BY-4.0 as `LICENSE.txt`.
- **Every private repository and every other namespace**: Copy [PROPRIETARY](templates/PROPRIETARY) as `LICENSE` (never an open-source license).

```bash
# CC-BY-4.0 for written course material:
curl -fsSL --max-time 10 https://creativecommons.org/licenses/by/4.0/legalcode.txt -o LICENSE.txt
```

### 3. Write the root file and declare metadata

- Set `<holder>` to `Médéric Hurier (Fmind)` in `fmind` (keep existing owner or ask in customer or employer repos) and `<year>` to `date +%Y`.
- For Python packages, declare PEP 639 SPDX in `pyproject.toml`: `license = "MIT"` or `license = "LicenseRef-Proprietary"` plus `license-files = ["LICENSE"]`.

## Gotchas

- **Namespace does not determine content type**: `fmind` publishes both MIT code and CC-BY-4.0 courses, so check content first.
- **Never create `LICENSE` beside `LICENSE.txt`**: Two files create conflicting terms.
- **Valid SPDX only**: `"Proprietary"` fails PEP 639 build backends, so always use `LicenseRef-Proprietary`.

## Documentation

- [Choose a License](https://choosealicense.com/)
- [SPDX list](https://spdx.org/licenses/)
- [PEP 639](https://peps.python.org/pep-0639/)
- [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)
- [CC BY 4.0 legalcode.txt](https://creativecommons.org/licenses/by/4.0/legalcode.txt)
