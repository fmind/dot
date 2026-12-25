package main

import (
	"context"
	"io"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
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
				Description:               "Defaults to a GET-only check; writes idempotently only with --apply. Always emits JSON on stdout and JSON error envelopes on stderr.",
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
					jsonFlag(),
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
		Usage:        "Google Workspace payload, extraction, and Drive upload helpers",
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("gws", []string{"chat-body", "docs-text", "drive-upload"}),
		Commands: []*cli.Command{
			{
				Name:         "chat-body",
				Usage:        "Prepare a validated Google Chat text request JSON payload without sending",
				ArgsUsage:    "<input>",
				Description:  "Always emits JSON on stdout and JSON error envelopes on stderr.",
				Metadata:     alwaysJSONMeta(true),
				Flags:        []cli.Flag{&cli.StringFlag{Name: "syntax", Value: "chat", Usage: "Markup mode: chat or markdown"}, &cli.StringFlag{Name: "thread", Usage: "Existing spaces/SPACE/threads/THREAD resource name"}, jsonFlag()},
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
				Description:  "Always emits JSON on stdout and JSON error envelopes on stderr.",
				Metadata:     alwaysJSONMeta(true),
				Flags:        []cli.Flag{jsonFlag()},
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one saved documents.get JSON path or '-'")
					}
					return gws.RunDocsText(stateFrom(c, stdin, nil), c.Args().First())
				},
			},
			{
				Name:      "drive-upload",
				Usage:     "Upload or upsert a local file to Google Drive via isolated gws with read-back checks",
				ArgsUsage: "<source>",
				Metadata:  fishMeta(true),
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
		},
	}
}

func mailToolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "mail",
		Usage:        "Rich HTML Gmail draft composition helpers",
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("mail", []string{"draft"}),
		Commands: []*cli.Command{
			{
				Name:                      "draft",
				Usage:                     "Create or update a rich HTML multipart Gmail draft without sending",
				ArgsUsage:                 "<input>",
				Description:               "Always emits JSON on stdout and JSON error envelopes on stderr.",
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
					jsonFlag(),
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
		Usage:        "Project mise lockfile audit helpers",
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("mise", []string{"audit"}),
		Commands: []*cli.Command{
			{
				Name:                      "audit",
				Usage:                     "Audit mise lockfiles, warning on unfixed advisories and failing on fixable ones",
				DisableSliceFlagSeparator: true,
				Metadata:                  fishMeta(false, "dir"),
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "dir", Usage: "Project directory containing mise.lock (repeatable; defaults to current directory)"},
					&cli.BoolFlag{Name: "global", Usage: "Also audit the global workstation mise lock"},
					jsonFlag(),
					quietFlag(),
				},
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := app.NoArgs(c, "usage: dot tool mise audit [--dir DIR]... [--global] [--json] [--quiet]"); err != nil {
						return err
					}
					return mise.RunAudit(ctx, stateFrom(c, stdin, nil), mise.AuditOptions{
						Dirs:   c.StringSlice("dir"),
						Global: c.Bool("global"),
						AsJSON: c.Bool("json"),
						Quiet:  c.Bool("quiet"),
					})
				},
			},
		},
	}
}

func toolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "tool",
		Usage:        "Run compiled first-party skill helper commands",
		Description:  "Ignores dot.yaml. Run dot tool <domain> <action> --help for contracts and schemas.",
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("tool", []string{"github", "gws", "mail", "mise"}),
		Commands: []*cli.Command{
			githubToolCmd(stdin, onUsage),
			gwsToolCmd(stdin, onUsage),
			mailToolCmd(stdin, onUsage),
			miseToolCmd(stdin, onUsage),
		},
	}
}
