---
name: aws
description: "Operate AWS accounts, SSO, IAM, S3, and ECS via aws."
---

# AWS CLI Guardrails

Pin `awscli` per project via `mise use --pin awscli` (not installed globally in `fmind/dot`).

## Auth and Scoping

- **SSO or interactive login**: Use `aws sso login` or `aws login` (`--remote` headless) instead of static keys, and verify `aws sts get-caller-identity` first.
- **Pin `--profile` and `--region`**: Pass both on every call so ambient env vars cannot redirect targets, and request approval before mutations, security group edits, IAM changes, or deletes.

## Gotchas

- **`--query` filters client-side**: Pair with `--max-items`, keep `NextToken`, pass `--no-cli-pager --cli-error-format json` for structured errors, and report `AccessDeniedException` without escalating IAM.
- **Disable toolkit hints**: `fmind/dot` exports `AWS_CLI_AGENT_TOOLKIT_HINT_DISABLED=true`, so set it on unconfigured hosts and never run `aws configure agent-toolkit --yes`.

## Official Skills

- Inspect [AWS Agent Toolkit](https://docs.aws.amazon.com/agent-toolkit/latest/userguide/) via `aws agent-toolkit list-available-skills` and vet per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [AWS CLI User Guide](https://docs.aws.amazon.com/cli/latest/userguide/)
- [AWS CLI Command Reference](https://docs.aws.amazon.com/cli/latest/)
- [infra/opentofu](../../infra/references/opentofu/GUIDE.md)
