package main

import (
	"context"
	"io"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/tool/covcheck"
	"github.com/fmind/dot/dot/internal/tool/github"
	"github.com/fmind/dot/dot/internal/tool/gws"
	"github.com/fmind/dot/dot/internal/tool/maildraft"
	"github.com/fmind/dot/dot/internal/tool/mise"
)

func missingSubcommandAction(group string, valid []string) cli.ActionFunc {
	expected := strings.Join(valid, ", ")
	return func(_ context.Context, c *cli.Command) error {
		if c.Args().Len() > 0 {
			return errs.NewUsage("unknown " + group + " command: " + c.Args().First() + " (expected " + expected + ")")
		}
		return errs.NewUsage("missing " + group + " command (expected " + expected + ")")
	}
}

func githubToolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "github",
		Usage:        "GitHub repository governance helpers",
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("github", []string{"baseline"}),
		Commands: []*cli.Command{
			{
				Name:                      "baseline",
				Usage:                     "Check or apply the solo-maintainer GitHub settings baseline",
				ArgsUsage:                 "[OWNER/REPO]",
				Description:               "Defaults to a GET-only check; writes idempotently only with --apply. Always emits JSON on stdout and JSON error envelopes on stderr.\n\nExamples: dot tool github baseline owner/repo · dot tool github baseline --owner fmind --apply · dot tool github baseline owner/repo --secret HOMEBREW_TAP_TOKEN",
				DisableSliceFlagSeparator: true,
				Metadata:                  alwaysJSONMeta(false),
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "owner", Usage: "Check or apply all unarchived repos for OWNER"},
					&cli.IntFlag{Name: "workers", Value: 8, Usage: "Concurrent workers for --owner mode (1-16)"},
					&cli.BoolFlag{Name: "apply", Usage: "Apply baseline settings before reading back"},
					&cli.BoolFlag{Name: "check", Usage: "Only read back and compare (default; GET requests only)"},
					&cli.StringSliceFlag{Name: "disable", Usage: "Turn a sidebar feature off (repeatable: issues, wiki, projects, discussions)"},
					&cli.StringSliceFlag{Name: "secret", Usage: "Ensure GitHub 'release' environment secret NAME exists (sync from dot secret on --apply; repeatable)"},
					&cli.BoolFlag{Name: "skip-sha-pinning", Usage: "Leave the SHA-pin requirement unchanged"},
					alwaysJSONFlag(),
					quietFlag(),
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() > 1 {
						return errs.NewUsage("specify at most one OWNER/REPO argument")
					}
					return github.RunBaseline(ctx, stateFrom(c, stdin, nil), github.BaselineOptions{
						Repository:     c.Args().First(),
						Owner:          c.String("owner"),
						Workers:        c.Int("workers"),
						Apply:          c.Bool("apply"),
						Check:          c.Bool("check"),
						Disable:        c.StringSlice("disable"),
						Secrets:        c.StringSlice("secret"),
						SkipSHAPinning: c.Bool("skip-sha-pinning"),
						Quiet:          c.Bool("quiet"),
					})
				},
			},
		},
	}
}

func gwsToolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "gws",
		Usage:        "Google Workspace payload, Docs extraction, Drive upload, and Gmail draft helpers",
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("gws", []string{"chat-body", "docs-text", "drive-upload", "mail-draft"}),
		Commands: []*cli.Command{
			{
				Name:         "chat-body",
				Usage:        "Prepare a validated Google Chat text request JSON payload without sending",
				ArgsUsage:    "<input>",
				Description:  "Always emits JSON on stdout and JSON error envelopes on stderr. Pass '-' to read stdin.\n\nExamples: dot tool gws chat-body message.txt · dot tool gws chat-body message.md --syntax markdown",
				Metadata:     alwaysJSONMeta(true),
				Flags:        []cli.Flag{&cli.StringFlag{Name: "syntax", Value: "chat", Usage: "Markup mode: chat or markdown"}, &cli.StringFlag{Name: "thread", Usage: "Existing spaces/SPACE/threads/THREAD resource name"}, alwaysJSONFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one input file path or '-'")
					}
					return gws.RunChatBody(stateFrom(c, stdin, nil), gws.ChatOptions{
						Input:     c.Args().First(),
						Syntax:    c.String("syntax"),
						Thread:    c.String("thread"),
						HasThread: c.IsSet("thread"),
					})
				},
			},
			{
				Name:         "docs-text",
				Usage:        "Extract labeled text sections from saved Google Docs JSON",
				ArgsUsage:    "<input>",
				Description:  "Always emits JSON on stdout and JSON error envelopes on stderr. Pass '-' to read stdin.\n\nExamples: dot tool gws docs-text document.json · dot tool gws docs-text - < document.json",
				Metadata:     alwaysJSONMeta(true),
				Flags:        []cli.Flag{alwaysJSONFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one saved documents.get JSON path or '-'")
					}
					return gws.RunDocsText(stateFrom(c, stdin, nil), c.Args().First())
				},
			},
			{
				Name:        "drive-upload",
				Usage:       "Upload or upsert a local file to Google Drive via isolated gws with read-back checks",
				ArgsUsage:   "<source>",
				Description: "Runs gws inside a private .env-free temp directory with MD5, size, and MIME read-back verification.\n\nExamples: dot tool gws drive-upload report.html --drive-folder FOLDER_ID --dry-run --json",
				Metadata:    fishMeta(true),
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "drive-folder", Usage: "Target Drive folder ID"},
					&cli.StringFlag{Name: "file-id", Usage: "Existing Drive file ID to update in place"},
					&cli.StringFlag{Name: "name", Usage: "Remote Drive filename"},
					&cli.StringFlag{Name: "content-type", Usage: "Source MIME type override"},
					&cli.StringFlag{Name: "target-mime", Usage: "Target Drive MIME type"},
					&cli.BoolFlag{Name: "protect-copy", Usage: "Set copyRequiresWriterPermission=true"},
					dryRunFlag("Validate inputs and print upload plan without writing"),
					jsonFlag(),
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one local file path")
					}
					return gws.RunDriveUpload(ctx, stateFrom(c, stdin, nil), gws.DriveUploadOptions{
						Source:         c.Args().First(),
						DriveFolder:    c.String("drive-folder"),
						HasDriveFolder: c.IsSet("drive-folder"),
						FileID:         c.String("file-id"),
						HasFileID:      c.IsSet("file-id"),
						Name:           c.String("name"),
						HasName:        c.IsSet("name"),
						ContentType:    c.String("content-type"),
						HasContentType: c.IsSet("content-type"),
						TargetMIME:     c.String("target-mime"),
						HasTargetMIME:  c.IsSet("target-mime"),
						ProtectCopy:    c.Bool("protect-copy"),
						DryRun:         c.Bool("dry-run"),
						AsJSON:         c.Bool("json"),
					})
				},
			},
			{
				Name:                      "mail-draft",
				Usage:                     "Create or update a rich HTML multipart Gmail draft without sending",
				ArgsUsage:                 "<input>",
				Description:               "Always emits JSON on stdout and JSON error envelopes on stderr. Never sends mail.\n\nExamples: dot tool gws mail-draft body.html --reply-to MESSAGE_ID --dry-run · dot tool gws mail-draft body.html --to alice@example.com --subject 'Subject'",
				DisableSliceFlagSeparator: true,
				Metadata:                  alwaysJSONMeta(true, "attach"),
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "to", Usage: "To recipient(s), comma-separated"},
					&cli.StringSliceFlag{Name: "cc", Usage: "CC recipient(s), comma-separated"},
					&cli.StringSliceFlag{Name: "bcc", Usage: "BCC recipient(s), comma-separated"},
					&cli.StringSliceFlag{Name: "remove", Usage: "Exclude recipient(s) from To/CC"},
					&cli.StringFlag{Name: "subject", Usage: "Email subject (required for new threads; defaults to Re: ... on replies)"},
					&cli.StringFlag{Name: "from", Usage: "Send-as email address (defaults to authenticated user)"},
					&cli.StringFlag{Name: "reply-to", Usage: "Gmail message ID to reply to"},
					&cli.BoolFlag{Name: "reply-all", Usage: "Include original To/CC recipients on reply"},
					&cli.StringFlag{Name: "draft-id", Usage: "Update an existing Gmail draft ID in place"},
					&cli.StringSliceFlag{Name: "attach", Aliases: []string{"a"}, Usage: "Attach a file (repeatable)"},
					dryRunFlag("Validate and preview draft payload without writing"),
					alwaysJSONFlag(),
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one HTML body fragment path or '-'")
					}
					return maildraft.Run(ctx, stateFrom(c, stdin, nil), maildraft.Options{
						Input:      c.Args().First(),
						To:         c.StringSlice("to"),
						Cc:         c.StringSlice("cc"),
						Bcc:        c.StringSlice("bcc"),
						Remove:     c.StringSlice("remove"),
						Subject:    c.String("subject"),
						HasSubject: c.IsSet("subject"),
						From:       c.String("from"),
						HasFrom:    c.IsSet("from"),
						ReplyTo:    c.String("reply-to"),
						HasReplyTo: c.IsSet("reply-to"),
						ReplyAll:   c.Bool("reply-all"),
						DraftID:    c.String("draft-id"),
						HasDraftID: c.IsSet("draft-id"),
						Attach:     c.StringSlice("attach"),
						DryRun:     c.Bool("dry-run"),
					})
				},
			},
		},
	}
}

func miseToolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "mise",
		Usage:        "Project mise lock-first upgrade helper",
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("mise", []string{"upgrade"}),
		Commands: []*cli.Command{
			{
				Name:                      "upgrade",
				Usage:                     "Lock bumped project mise tools before installing them under locked mode",
				Description:               "Snapshots mise.toml, mise.lock, and .mise/locks/ before upgrading and rolls back on failure.\n\nExamples: dot tool mise upgrade · dot tool mise upgrade --exclude npm:lighthouse · dot tool mise upgrade --dry-run --json",
				DisableSliceFlagSeparator: true,
				Metadata:                  fishMeta(false, "dir"),
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "exclude", Usage: "Tool name to hold back from upgrading (repeatable)"},
					&cli.StringFlag{Name: "dir", Usage: "Project directory containing mise.toml (defaults to current directory)"},
					dryRunFlag("Preview lockable tool upgrades without modifying files"),
					jsonFlag(),
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := app.NoArgs(c, "usage: dot tool mise upgrade [--exclude TOOL]... [--dir DIR] [--dry-run] [--json]"); err != nil {
						return err
					}
					return mise.RunUpgrade(ctx, stateFrom(c, stdin, nil), mise.UpgradeOptions{
						Dir:     c.String("dir"),
						Exclude: c.StringSlice("exclude"),
						DryRun:  c.Bool("dry-run"),
						AsJSON:  c.Bool("json"),
					})
				},
			},
		},
	}
}

func covcheckToolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "covcheck",
		Usage:        "Run Go tests with merged unit and black-box GOCOVERDIR coverage floors",
		Description:  "Auto-detects the Go module path in --dir, runs go test -race -cover with GOCOVERDIR, and enforces total and per-package floors.\n\nExamples: dot tool covcheck · dot tool covcheck --min-total 88 --min-pkg 75 --blackbox-env APP_TEST_GOCOVERDIR",
		Metadata:     fishMeta(false, "dir"),
		OnUsageError: onUsage,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "dir", Value: ".", Usage: "Go module directory to test"},
			&cli.Float64Flag{Name: "min-total", Value: 80.0, Usage: "Minimum total statement coverage percentage"},
			&cli.Float64Flag{Name: "min-pkg", Value: 70.0, Usage: "Minimum per-package statement coverage percentage"},
			&cli.StringSliceFlag{Name: "pkg-pattern", Usage: "Package pattern(s) to measure (defaults to ./cmd/... ./internal/...)"},
			&cli.StringSliceFlag{Name: "exclude", Usage: "Package name or suffix to exclude (repeatable)"},
			&cli.StringFlag{Name: "blackbox-env", Usage: "Env var name populated with the black-box GOCOVERDIR temp path"},
			&cli.BoolFlag{Name: "require-blackbox", Usage: "Fail if the black-box coverage directory is empty (defaults true when --blackbox-env is set)"},
			&cli.BoolFlag{Name: "coverpkg-all", Usage: "Pass -coverpkg=<prod pkgs> to go test"},
			jsonFlag(),
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() > 0 {
				return errs.NewUsage("covcheck accepts flags only")
			}
			bbEnv := c.String("blackbox-env")
			requireBB := c.Bool("require-blackbox")
			if !c.IsSet("require-blackbox") && bbEnv != "" {
				requireBB = true
			}
			return covcheck.Run(ctx, stateFrom(c, stdin, nil), covcheck.Options{
				Dir:             c.String("dir"),
				MinTotal:        c.Float64("min-total"),
				MinPackage:      c.Float64("min-pkg"),
				PkgPatterns:     c.StringSlice("pkg-pattern"),
				Excludes:        c.StringSlice("exclude"),
				BlackboxEnv:     bbEnv,
				RequireBlackbox: requireBB,
				CoverPkgAll:     c.Bool("coverpkg-all"),
				AsJSON:          c.Bool("json"),
			})
		},
	}
}

func toolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "tool",
		Usage:        "Run compiled first-party skill helpers (covcheck, github, gws, mise)",
		Description:  "Ignores dot.yaml. Run dot tool <domain> <action> --help for contracts and schemas.",
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("tool", []string{"covcheck", "github", "gws", "mise"}),
		Commands: []*cli.Command{
			covcheckToolCmd(stdin, onUsage),
			githubToolCmd(stdin, onUsage),
			gwsToolCmd(stdin, onUsage),
			miseToolCmd(stdin, onUsage),
		},
	}
}
