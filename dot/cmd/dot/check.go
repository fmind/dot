package main

import (
	"context"
	"io"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/repocheck"
)

func checkCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc, flags *runFlags) *cli.Command {
	return &cli.Command{
		Name:         "check",
		Usage:        "Run read-only static repository checks (repo)",
		Description:  "Read-only static audits without executing untrusted code.\n\nExamples: dot check repo -q · dot check repo --json",
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("check", []string{"repo"}),
		Commands: []*cli.Command{
			{
				Name:        "repo",
				Usage:       "Audit repositories for drift against canonical dot pins, baseline files, and context budgets",
				ArgsUsage:   "[PATH...]",
				Description: "Read-only. Fails (exit 1) on broken locks, missing baseline configs, dot CLI coupling, Trivy/uv/Go floor drift, or over-budget context; warns (exit 0) on behind/ahead pins and missing Dockerfile/docs guardrails. Exit 0 clean or warnings only, 1 drift, 2 usage error.\n\nExamples: dot check repo -q · dot check repo --json · dot check repo --skip-context ~/fmind/cli",
				Metadata:    fishMeta(true),
				Flags: []cli.Flag{
					configFlag(),
					&cli.StringFlag{
						Name:      "source",
						Sources:   cli.EnvVars("CHEZMOI_SOURCE_DIR"),
						TakesFile: true,
						Usage:     "dot repo root checkout (not dot/) containing mise.toml and mise.lock",
					},
					&cli.StringFlag{Name: "tier", Value: "auto", Usage: "Baseline tier to enforce: auto, lean, or standard"},
					&cli.BoolFlag{Name: "skip-context", Usage: "Skip in-process local context budget checks"},
					jsonFlag(),
					quietFlag(),
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					return repocheck.Run(ctx, stateFrom(c, stdin, flags), repocheck.Options{
						Paths:       c.Args().Slice(),
						Source:      c.String("source"),
						Tier:        c.String("tier"),
						SkipContext: c.Bool("skip-context"),
						AsJSON:      c.Bool("json"),
						Quiet:       c.Bool("quiet"),
					})
				},
			},
		},
	}
}
