---
name: aws
description: "Operate AWS accounts, SSO, IAM, S3, and ECS via aws."
---

# Amazon Web Services CLI

Operate AWS accounts, IAM, S3, ECS, and CloudWatch with `aws`.

`awscli` is not globally installed in `fmind/dot`, so pin it per project with `mise use --pin awscli` or verify `command -v aws`.

## Workflow

### 1. Verify profile and identity

- Never assume roles or run under ambiguous profiles.
- Sign in via IAM Identity Center or interactive login (`--remote` headless) rather than static keys.

```bash
aws sso login --profile <profile>
# or interactive browser login:
aws login --profile <profile>
aws sts get-caller-identity --profile <profile> --output json --no-cli-pager
aws configure list-profiles
```

### 2. Pin `--profile` and `--region` on bounded reads

- Pass `--profile` and `--region` on every call so env vars cannot redirect targets.
- Pair server filters, `--max-items`, and JMESPath `--query` before mutating.

```bash
aws ecs list-clusters --profile <profile> --region <region> --max-items 20 --output json --no-cli-pager
```

### 3. Authorize mutations

- Require explicit approval before resource creation, security group edits, IAM changes, or deletions.

## Gotchas

- **`--query` filters client-side**: Pair it with `--max-items` (`--page-size` sets HTTP pages), keep `NextToken`, and flag capped results partial.
- **Structured errors without `--debug`**: Pass `--no-cli-pager --cli-error-format json` for `Code` and `Message` errors.
- **Failures are findings**: Report `AccessDeniedException` or missing roles directly instead of escalating IAM.

## Official Skills

- **Inspect before installing**: Follow [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md) for the [AWS Agent Toolkit](https://docs.aws.amazon.com/agent-toolkit/latest/userguide/).
- **Disable toolkit hints**: `fmind/dot` sets `AWS_CLI_AGENT_TOOLKIT_HINT_DISABLED=true` globally in `dot_config/mise/config.toml` and `dot_config/fish/conf.d/env.fish`, so export it on unconfigured hosts.
- **Never auto-configure**: Never run `aws configure agent-toolkit --yes`.

```bash
aws agent-toolkit list-available-skills
# search or inspect a specific skill:
aws agent-toolkit search-skills <query>
aws agent-toolkit get-skill-metadata <skill>
aws agent-toolkit get-skill-file <skill> <path>
```

## Documentation

- [AWS CLI User Guide](https://docs.aws.amazon.com/cli/latest/userguide/)
- [AWS CLI Command Reference](https://docs.aws.amazon.com/cli/latest/)
- [AWS CLI releases](https://github.com/aws/aws-cli/releases)
- [infra/opentofu](../../infra/references/opentofu/GUIDE.md)
- [code-security](../../code-security/SKILL.md)
