<!--
  Humanized Markdown brief starter for colleague notes and 1-page decision briefs.
  Replace {placeholders}, keep plain English with zero prose backticks, and drop unused sections (keep technical items in the bottom table only when they clarify the change).
  Dialect notes:
  - Google Docs (.md): strip HTML comments and <details> blocks; embed compiled <= 440pt PNGs via write/doc.
  - Zensical docs: use === tabs or 4-space indented ??? info blocks for optional raw logs.
-->

# {Short clear title}

**Decision needed by {Date}:** {plain one-sentence recommendation and timing.}

{One to two plain sentences explaining the outcome against a named baseline, with [inline links to primary sources]({https://primary.source/page}).}

## Rollout plan

- {First clear step and timing in plain English.}
- {Second clear step and safeguard.}
- {Third clear step and ongoing ownership.}

## Options compared

| Option                                 | Annual cost         | Fit                 | Main trade-off          |
| :------------------------------------- | :------------------ | :------------------ | :---------------------- |
| **{Recommended option} (Recommended)** | {Range vs baseline} | {Ready / compliant} | {Bounded upkeep}        |
| {Alternative option}                   | {Range vs baseline} | {Ready / compliant} | {Higher cost or effort} |
| Keep current setup                     | {Baseline cost}     | {Gap or risk}       | {Zero change}           |

**Main risk:** {top risk in plain words}, mitigated by {concrete safeguard}.

## Technical details

| Item                   | Value              | Notes                         |
| :--------------------- | :----------------- | :---------------------------- |
| {Service or component} | {Plain identifier} | {Region, version, or purpose} |
| {Key metric}           | {Measured value}   | {Comparison vs baseline}      |
| {Rollout switch}       | {Flag or toggle}   | {Instant rollback setting}    |

<details>
<summary>Sources and assumptions</summary>

- [{Primary source title}]({https://primary.source/page}) ({date}): grounds {the baseline metric or constraint}.

</details>
