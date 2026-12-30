package main

import (
	"context"
	"io"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runctx"
	"github.com/fmind/dot/dot/internal/tool/gws"
)

func runctxFrom(c *cli.Command, stdin io.Reader) *runctx.State {
	st := runctx.New(c.Bool("no-color"), stdin, c.Root().Writer, c.Root().ErrWriter)
	if mode, err := report.ParseColorMode(effectiveString(c, "color")); err == nil {
		st.ColorMode = mode
	}
	return st
}

func gwsToolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "gws",
		Usage:        "Google Workspace Docs extraction and Drive upload helpers",
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("gws", []string{"docs-text", "drive-upload"}),
		Commands: []*cli.Command{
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
					return gws.RunDocsText(runctxFrom(c, stdin), c.Args().First())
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
					return gws.RunDriveUpload(ctx, runctxFrom(c, stdin), gws.DriveUploadOptions{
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

func toolCmd(stdin io.Reader, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "tool",
		Usage:        "Run compiled first-party skill helpers (gws)",
		Description:  "Ignores dot.yaml. Run dot tool <domain> <action> --help for contracts and schemas.",
		Flags:        nil,
		OnUsageError: onUsage,
		Action:       missingSubcommandAction("tool", []string{"gws"}),
		Commands: []*cli.Command{
			gwsToolCmd(stdin, onUsage),
		},
	}
}
