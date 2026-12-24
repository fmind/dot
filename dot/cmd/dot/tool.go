package main

import (
	"context"
	"io"
	"strings"

	"github.com/urfave/cli/v3"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/diagrams"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/finops"
	"github.com/fmind/dot/dot/internal/ghbaseline"
	"github.com/fmind/dot/dot/internal/gwstool"
	"github.com/fmind/dot/dot/internal/htmlbundle"
	"github.com/fmind/dot/dot/internal/maildraft"
	"github.com/fmind/dot/dot/internal/misetool"
	"github.com/fmind/dot/dot/internal/proposal"
)

const proposalSchemaDesc = `Read-only. Validates WBS P10/P50/P90 effort estimates and computes exact Decimal commercial totals.
Exit 0 valid, 1 violations or input error, 2 usage error.

JSON WBS estimate schema:
  {"tasks": [{"id", "phase", "p10", "p50", "p90", "category"?: "delivery"|"overhead"}],
   "pricing": {"rate", "currency", "tax_rate"?: 0..1, "discount_pct"?: 0..100,
               "contingency_pct"?: 0..100, "utilization"?: 0..1 (default 0.80),
               "working_days_per_year"?: 220}}
Note: tax_rate and utilization are 0..1 decimals; discount_pct and contingency_pct are 0..100 percentages.`

const finopsSchemaDesc = `Read-only. Computes deterministic Decimal cloud + LLM monthly/annual TCO, compaction, P90 spikes, and cache breakeven.
Exit 0 success, 1 input/math error, 2 usage error.

JSON scenario schema (requests_per_month = sessions/month for multi-turn workloads):
  {"p90_spike_mult"?: "1.50", "one_time_items"?: [{"name", "amount"}],
   "cloud_items"?: [{"name", "unit_price", "units", "monthly_growth"?: "0"}],
   "llm_workloads"?: [{"name", "turns"?: 1, "base_input_tokens", "turn_growth_tokens"?: 0,
     "output_tokens"?: 0, "compaction_cap_tokens"?, "cache_hit_ratio"?,
     "cache_write_mult"?: "1.25", "cache_read_mult"?: "0.10",
     "input_per_1m", "output_per_1m", "requests_per_month", "monthly_growth"?: "0"}]}`

func missingSubcommandAction(group string, valid []string) cli.ActionFunc {
	expected := strings.Join(valid, ", ")
	return func(_ context.Context, c *cli.Command) error {
		if c.Args().Len() > 0 {
			return errs.NewUsage("unknown " + group + " command: " + c.Args().First() + " (expected " + expected + ")")
		}
		return errs.NewUsage("missing " + group + " command (expected " + expected + ")")
	}
}

func diagramsToolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "diagrams",
		Usage:        "SVG checks, variant contact sheets, and sandboxed VHS recordings",
		Flags:        sharedFlags(),
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("diagrams", []string{"check-svg", "gallery", "record"}),
		Commands: []*cli.Command{
			{
				Name:         "check-svg",
				Usage:        "Check hand-authored SVGs and optionally render isolated Chrome previews",
				ArgsUsage:    "<svg>...",
				Metadata:     fishMeta(true, "render"),
				Flags:        append(sharedFlags(), &cli.Float64Flag{Name: "width", Value: 960, Usage: "Expected viewBox width; 0 skips the check"}, &cli.StringFlag{Name: "render", Usage: "Also write brand and fallback-font PNGs to DIR"}, jsonFlag()),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() == 0 {
						return errs.NewUsage("expected at least one SVG file")
					}
					return diagrams.RunCheckSVG(ctx, stateFrom(c, stdin), diagrams.SVGOptions{
						Files:     c.Args().Slice(),
						Width:     c.Float64("width"),
						RenderDir: c.String("render"),
						AsJSON:    c.Bool("json"),
					})
				},
			},
			{
				Name:         "gallery",
				Usage:        "Build a numbered light/dark HTML contact sheet of visual variants",
				ArgsUsage:    "<folder>",
				Metadata:     fishMeta(true),
				Flags:        append(sharedFlags(), &cli.StringFlag{Name: "title", Value: "Variants", Usage: "Sheet heading"}, &cli.BoolFlag{Name: "png", Usage: "Also screenshot gallery.html with Chrome or Chromium"}, jsonFlag()),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one variants folder")
					}
					return diagrams.RunGallery(ctx, stateFrom(c, stdin), diagrams.GalleryOptions{
						Folder: c.Args().First(),
						Title:  c.String("title"),
						PNG:    c.Bool("png"),
						AsJSON: c.Bool("json"),
					})
				},
			},
			{
				Name:         "record",
				Usage:        "Validate and record a VHS tape in a clean temporary HOME",
				ArgsUsage:    "<font> [tape]",
				Metadata:     fishMeta(true),
				Flags:        append(sharedFlags(), &cli.IntFlag{Name: "validate-timeout", Value: 15, Usage: "Validation timeout in seconds"}, &cli.IntFlag{Name: "timeout", Value: 120, Usage: "Recording timeout in seconds"}, jsonFlag()),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() < 1 || c.Args().Len() > 2 {
						return errs.NewUsage("usage: dot tool diagrams record <font> [tape]")
					}
					tape := ""
					if c.Args().Len() == 2 {
						tape = c.Args().Get(1)
					}
					return diagrams.RunRecord(ctx, stateFrom(c, stdin), diagrams.RecordOptions{
						Font:            c.Args().First(),
						Tape:            tape,
						ValidateTimeout: c.Int("validate-timeout"),
						Timeout:         c.Int("timeout"),
						AsJSON:          c.Bool("json"),
					})
				},
			},
		},
	}
}

func finopsToolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "finops",
		Usage:        "Cloud and LLM unit-economics helpers",
		Flags:        sharedFlags(),
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("finops", []string{"tco"}),
		Commands: []*cli.Command{
			{
				Name:         "tco",
				Usage:        "Compute deterministic Decimal cloud + LLM TCO, compaction, P90 spikes, and cache breakeven",
				ArgsUsage:    "<scenario>",
				Description:  finopsSchemaDesc,
				Metadata:     fishMeta(true),
				Flags:        append(sharedFlags(), &cli.IntFlag{Name: "months", Value: 12, Usage: "Horizon length in months (1-1200)"}, jsonFlag()),
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one scenario JSON path or '-'")
					}
					return finops.Run(stateFrom(c, stdin), finops.Options{
						Scenario: c.Args().First(),
						Months:   c.Int("months"),
						AsJSON:   c.Bool("json"),
					})
				},
			},
		},
	}
}

func githubToolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "github",
		Usage:        "GitHub repository governance and release verification helpers",
		Flags:        sharedFlags(),
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("github", []string{"baseline", "verify-release"}),
		Commands: []*cli.Command{
			{
				Name:                      "baseline",
				Usage:                     "Check or apply the solo-maintainer GitHub settings baseline",
				ArgsUsage:                 "[OWNER/REPO]",
				Description:               "Defaults to a GET-only check; writes idempotently only with --apply. Always emits JSON on stdout and JSON error envelopes on stderr.",
				DisableSliceFlagSeparator: true,
				Flags: append(sharedFlags(),
					&cli.StringFlag{Name: "owner", Usage: "Check or apply all unarchived repos for OWNER"},
					&cli.IntFlag{Name: "workers", Value: 8, Usage: "Concurrent workers for --owner mode (1-16)"},
					&cli.BoolFlag{Name: "apply", Usage: "Apply baseline settings before reading back"},
					&cli.BoolFlag{Name: "check", Usage: "Only read back and compare (default; GET requests only)"},
					&cli.StringSliceFlag{Name: "disable", Usage: "Turn a sidebar feature off (repeatable: issues, wiki, projects, discussions)"},
					&cli.BoolFlag{Name: "skip-sha-pinning", Usage: "Leave the SHA-pin requirement unchanged"},
					jsonFlag(),
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() > 1 {
						return errs.NewUsage("specify at most one OWNER/REPO argument")
					}
					return ghbaseline.Run(ctx, stateFrom(c, stdin), ghbaseline.Options{
						Repository:     c.Args().First(),
						Owner:          c.String("owner"),
						Workers:        c.Int("workers"),
						Apply:          c.Bool("apply"),
						Check:          c.Bool("check"),
						Disable:        c.StringSlice("disable"),
						SkipSHAPinning: c.Bool("skip-sha-pinning"),
					})
				},
			},
			{
				Name:        "verify-release",
				Usage:       "Read-only audit of a published GitHub release tag, commit CI, and optional assets",
				ArgsUsage:   "<OWNER/REPO> <TAG>",
				Description: "Read-only. Peels TAG to its commit SHA, checks exact-commit workflow conclusions, verifies release metadata, and optionally checks downloaded asset checksums and attestations.",
				Flags: append(sharedFlags(),
					&cli.StringFlag{Name: "sha", Usage: "Expected 40-character lowercase commit SHA"},
					&cli.StringFlag{Name: "workflow", Value: ".github/workflows/cd.yml", Usage: "Expected signer workflow path"},
					&cli.BoolFlag{Name: "skip-assets", Usage: "Skip asset download, checksum, and attestation checks"},
					jsonFlag(),
					quietFlag(),
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 2 {
						return errs.NewUsage("usage: dot tool github verify-release <OWNER/REPO> <TAG>")
					}
					return ghbaseline.RunVerifyRelease(ctx, stateFrom(c, stdin), ghbaseline.ReleaseVerifyOptions{
						Repository: c.Args().Get(0),
						Tag:        c.Args().Get(1),
						SHA:        c.String("sha"),
						Workflow:   c.String("workflow"),
						SkipAssets: c.Bool("skip-assets"),
						AsJSON:     c.Bool("json"),
						Quiet:      c.Bool("quiet"),
					})
				},
			},
		},
	}
}

func gwsToolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "gws",
		Usage:        "Google Workspace payload, extraction, pagination, and Drive upload helpers",
		Flags:        sharedFlags(),
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("gws", []string{"chat-body", "docs-text", "drive-upload", "pages"}),
		Commands: []*cli.Command{
			{
				Name:         "chat-body",
				Usage:        "Prepare a validated Google Chat text request JSON payload without sending",
				ArgsUsage:    "<input>",
				Metadata:     fishMeta(true),
				Flags:        append(sharedFlags(), &cli.StringFlag{Name: "syntax", Value: "chat", Usage: "Markup mode: chat or markdown"}, &cli.StringFlag{Name: "thread", Usage: "Existing spaces/SPACE/threads/THREAD resource name"}, jsonFlag()),
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one input file path or '-'")
					}
					return gwstool.RunChatBody(stateFrom(c, stdin), gwstool.ChatOptions{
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
				Metadata:     fishMeta(true),
				Flags:        append(sharedFlags(), jsonFlag()),
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one saved documents.get JSON path or '-'")
					}
					return gwstool.RunDocsText(stateFrom(c, stdin), c.Args().First())
				},
			},
			{
				Name:      "drive-upload",
				Usage:     "Upload or upsert a local file to Google Drive via isolated gws with read-back checks",
				ArgsUsage: "<source>",
				Metadata:  fishMeta(true),
				Flags: append(sharedFlags(),
					&cli.StringFlag{Name: "drive-folder", Usage: "Target Drive folder ID"},
					&cli.StringFlag{Name: "file-id", Usage: "Existing Drive file ID to update in place"},
					&cli.StringFlag{Name: "name", Usage: "Remote Drive filename"},
					&cli.StringFlag{Name: "content-type", Usage: "Source MIME type override"},
					&cli.StringFlag{Name: "target-mime", Usage: "Target Drive MIME type"},
					&cli.BoolFlag{Name: "protect-copy", Usage: "Set copyRequiresWriterPermission=true"},
					dryRunFlag("Validate inputs and print upload plan without writing"),
					jsonFlag(),
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one local file path")
					}
					return gwstool.RunDriveUpload(ctx, stateFrom(c, stdin), gwstool.DriveUploadOptions{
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
				Name:         "pages",
				Usage:        "Combine saved gws JSON/NDJSON pages while retaining completeness checks",
				ArgsUsage:    "<input>",
				Metadata:     fishMeta(true),
				Flags:        append(sharedFlags(), &cli.StringFlag{Name: "items", Required: true, Usage: "Top-level array key, e.g. files, messages, spaces, items"}, &cli.BoolFlag{Name: "allow-incomplete", Usage: "Emit partial data with complete=false"}, jsonFlag()),
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one saved JSON/NDJSON path or '-'")
					}
					return gwstool.RunPages(stateFrom(c, stdin), gwstool.PagesOptions{
						Input:           c.Args().First(),
						Items:           c.String("items"),
						AllowIncomplete: c.Bool("allow-incomplete"),
					})
				},
			},
		},
	}
}

func htmlToolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "html",
		Usage:        "Offline HTML bundling and self-containment checks",
		Flags:        sharedFlags(),
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("html", []string{"bundle", "check"}),
		Commands: []*cli.Command{
			{
				Name:                      "bundle",
				Usage:                     "Compile Tailwind + daisyUI CSS and build one offline HTML file",
				ArgsUsage:                 "<body>",
				DisableSliceFlagSeparator: true,
				Metadata:                  fishMeta(true, "output", "scan", "head-file", "script-file", "extra-css", "daisyui-dir"),
				Flags: append(sharedFlags(),
					&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Required: true, Usage: "Output self-contained .html path"},
					&cli.StringFlag{Name: "title", Value: "Interactive Brief", Usage: "HTML document <title>"},
					&cli.StringFlag{Name: "lang", Value: "en", Usage: "HTML document lang attribute"},
					&cli.StringFlag{Name: "theme", Value: "fmind", Usage: "'fmind', 'neutral', or path to a custom theme CSS file"},
					&cli.StringSliceFlag{Name: "scan", Usage: "Extra source file(s) for Tailwind class scanning"},
					&cli.StringFlag{Name: "head-file", Usage: "Optional HTML snippet injected in <head>"},
					&cli.StringFlag{Name: "script-file", Usage: "Optional inline JS file appended before </body>"},
					&cli.StringFlag{Name: "extra-css", Usage: "Optional extra CSS appended after theme rules"},
					&cli.StringFlag{Name: "daisyui-dir", Usage: "Directory holding daisyui.mjs and daisyui-theme.mjs for plain tailwindcss"},
					&cli.IntFlag{Name: "max-bytes", Value: htmlbundle.DefaultMaxBytes, Usage: "Max output size in bytes (0 disables)"},
					jsonFlag(),
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one input HTML body fragment file")
					}
					return htmlbundle.RunBundle(ctx, stateFrom(c, stdin), htmlbundle.BundleOptions{
						Body:       c.Args().First(),
						Output:     c.String("output"),
						Title:      c.String("title"),
						Lang:       c.String("lang"),
						Theme:      c.String("theme"),
						Scan:       c.StringSlice("scan"),
						HeadFile:   c.String("head-file"),
						ScriptFile: c.String("script-file"),
						ExtraCSS:   c.String("extra-css"),
						DaisyUIDir: c.String("daisyui-dir"),
						MaxBytes:   c.Int("max-bytes"),
						AsJSON:     c.Bool("json"),
					})
				},
			},
			{
				Name:         "check",
				Usage:        "Validate an existing .html file for strict offline self-containment",
				ArgsUsage:    "<source>",
				Metadata:     fishMeta(true),
				Flags:        append(sharedFlags(), &cli.IntFlag{Name: "max-bytes", Value: htmlbundle.DefaultMaxBytes, Usage: "Max file size in bytes (0 disables)"}, jsonFlag()),
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one standalone .html file to check")
					}
					return htmlbundle.RunCheck(stateFrom(c, stdin), htmlbundle.CheckOptions{
						Source:   c.Args().First(),
						MaxBytes: c.Int("max-bytes"),
						AsJSON:   c.Bool("json"),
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
		Flags:        sharedFlags(),
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("mail", []string{"draft"}),
		Commands: []*cli.Command{
			{
				Name:                      "draft",
				Usage:                     "Create or update a rich HTML multipart Gmail draft without sending",
				ArgsUsage:                 "<input>",
				DisableSliceFlagSeparator: true,
				Metadata:                  fishMeta(true, "attach"),
				Flags: append(sharedFlags(),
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
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one HTML body fragment path or '-'")
					}
					return maildraft.Run(ctx, stateFrom(c, stdin), maildraft.Options{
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
		Usage:        "Project mise lockfile, audit, and upgrade helpers",
		Flags:        sharedFlags(),
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("mise", []string{"audit", "upgrade"}),
		Commands: []*cli.Command{
			{
				Name:                      "audit",
				Usage:                     "Audit mise lockfiles, warning on unfixed advisories and failing on fixable ones",
				DisableSliceFlagSeparator: true,
				Metadata:                  fishMeta(false, "dir"),
				Flags: append(sharedFlags(),
					&cli.StringSliceFlag{Name: "dir", Usage: "Project directory containing mise.lock (repeatable; defaults to current directory)"},
					&cli.BoolFlag{Name: "global", Usage: "Also audit the global workstation mise lock"},
					jsonFlag(),
					quietFlag(),
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := dotcli.NoArgs(c, "usage: dot tool mise audit [--dir DIR]... [--global] [--json] [--quiet]"); err != nil {
						return err
					}
					return misetool.RunAudit(ctx, stateFrom(c, stdin), misetool.AuditOptions{
						Dirs:   c.StringSlice("dir"),
						Global: c.Bool("global"),
						AsJSON: c.Bool("json"),
						Quiet:  c.Bool("quiet"),
					})
				},
			},
			{
				Name:                      "upgrade",
				Usage:                     "Lock bumped project mise tools before installing them under locked mode",
				DisableSliceFlagSeparator: true,
				Metadata:                  fishMeta(false, "dir"),
				Flags: append(sharedFlags(),
					&cli.StringSliceFlag{Name: "exclude", Usage: "Tool name to hold back from upgrading (repeatable)"},
					&cli.StringFlag{Name: "dir", Usage: "Project directory containing mise.toml (defaults to current directory)"},
					dryRunFlag("Preview lockable tool upgrades without modifying files"),
					jsonFlag(),
				),
				OnUsageError: onUsage,
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := dotcli.NoArgs(c, "usage: dot tool mise upgrade [--exclude TOOL]... [--dir DIR] [--dry-run] [--json]"); err != nil {
						return err
					}
					return misetool.RunUpgrade(ctx, stateFrom(c, stdin), misetool.UpgradeOptions{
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

func proposalToolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "proposal",
		Usage:        "Commercial proposal estimation helpers",
		Flags:        sharedFlags(),
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("proposal", []string{"check-estimate"}),
		Commands: []*cli.Command{
			{
				Name:         "check-estimate",
				Usage:        "Validate WBS P10/P50/P90 effort estimates and compute exact Decimal totals",
				ArgsUsage:    "<spec>",
				Description:  proposalSchemaDesc,
				Metadata:     fishMeta(true),
				Flags:        append(sharedFlags(), jsonFlag()),
				OnUsageError: onUsage,
				Action: func(_ context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 {
						return errs.NewUsage("expected one JSON WBS spec path or '-'")
					}
					return proposal.Run(stateFrom(c, stdin), proposal.Options{
						Spec:   c.Args().First(),
						AsJSON: c.Bool("json"),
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
		Flags:        sharedFlags(),
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("tool", []string{"diagrams", "finops", "github", "gws", "html", "mail", "mise", "proposal"}),
		Commands: []*cli.Command{
			diagramsToolCmd(stdin, onUsage),
			finopsToolCmd(stdin, onUsage),
			githubToolCmd(stdin, onUsage),
			gwsToolCmd(stdin, onUsage),
			htmlToolCmd(stdin, onUsage),
			mailToolCmd(stdin, onUsage),
			miseToolCmd(stdin, onUsage),
			proposalToolCmd(stdin, onUsage),
		},
	}
}
