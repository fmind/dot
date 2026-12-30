package secret

import (
	"fmt"
	"io"
	"strings"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runctx"
)

func emitList(st *runctx.State, entries []Entry, passed bool, opts ListOptions) error {
	if opts.AsJSON {
		if err := report.WriteJSON(st.Stdout, secretJSONReport{Mode: "list", Passed: passed, Secrets: entries}); err != nil {
			return err
		}
		if !passed {
			return &errs.SilentExitError{Code: 1}
		}
		return nil
	}
	if len(entries) == 0 {
		if !opts.Quiet {
			if _, err := io.WriteString(st.Stdout, "No secrets stored in ~/.config/dot/secrets.\n"); err != nil {
				return err
			}
		}
		if !passed {
			return &errs.SilentExitError{Code: 1}
		}
		return nil
	}
	rows := make([][]string, len(entries))
	for i, e := range entries {
		rows[i] = []string{e.Name, strings.ToUpper(e.Status), e.Mode, e.Error}
	}
	if err := report.WriteTable(st.Stdout, []string{"NAME", "STATUS", "MODE", "DETAIL"}, rows, report.TableOptions{
		ColorMode: st.EffectiveColorMode(),
		CellStyle: func(_, c int, cell string) string {
			switch c {
			case 0:
				return "bold"
			case 1:
				if cell == "OK" {
					return "pass"
				}
				return "fail"
			default:
				return "dim"
			}
		},
	}); err != nil {
		return err
	}
	if !passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func emitDelete(st *runctx.State, entries []Entry, passed bool, opts DeleteOptions) error {
	if opts.AsJSON {
		if err := report.WriteJSON(st.Stdout, secretJSONReport{Mode: "delete", Passed: passed, Secrets: entries}); err != nil {
			return err
		}
		if !passed {
			return &errs.SilentExitError{Code: 1}
		}
		return nil
	}
	color := st.UseColor(st.Stdout)
	for _, e := range entries {
		if opts.Quiet && e.Status == "deleted" {
			continue
		}
		if _, err := fmt.Fprintf(st.Stdout, "%s: %s\n", report.Style(e.Name, "bold", color), report.Style("deleted", "pass", color)); err != nil {
			return err
		}
	}
	return nil
}
