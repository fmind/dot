package gwstool

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

const maxPagesInputBytes = 50 * 1024 * 1024

// PagesOptions configures `dot tool gws pages`.
type PagesOptions struct {
	Input           string
	Items           string
	AllowIncomplete bool
}

// PagesReport holds merged paginated gws results with completeness metadata.
type PagesReport struct {
	Items            []any   `json:"items"`
	PageCount        int     `json:"pageCount"`
	Complete         bool    `json:"complete"`
	NextPageToken    *string `json:"nextPageToken"`
	IncompleteSearch bool    `json:"incompleteSearch"`
}

func validatePage(raw any, field string) (map[string]any, error) {
	page, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New("expected successful page objects; check the original gws exit status/error")
	}
	if _, hasErr := page["error"]; hasErr {
		return nil, errors.New("expected successful page objects; check the original gws exit status/error")
	}
	if val, has := page[field]; has {
		if _, okL := val.([]any); !okL {
			return nil, errors.New("requested top-level items field must contain an array")
		}
	}
	if tok, has := page["nextPageToken"]; has && tok != nil {
		if _, okS := tok.(string); !okS {
			return nil, errors.New("nextPageToken must be a string or null")
		}
	}
	if inc, has := page["incompleteSearch"]; has && inc != nil {
		if _, okB := inc.(bool); !okB {
			return nil, errors.New("incompleteSearch must be a boolean or null")
		}
	}
	return page, nil
}

func decodePageStream(text, field string) ([]map[string]any, error) {
	var pages []map[string]any
	offset := 0
	for offset < len(text) {
		ch := text[offset]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			offset++
			continue
		}
		dec := jsontext.NewDecoder(strings.NewReader(text[offset:]))
		var rawPage any
		if err := json.UnmarshalDecode(dec, &rawPage); err != nil {
			pos := utf8.RuneCountInString(text[:offset+int(dec.InputOffset())])
			return nil, fmt.Errorf("invalid JSON near character %d; retain only gws stdout", pos)
		}
		consumed := int(dec.InputOffset())
		if consumed <= 0 {
			pos := utf8.RuneCountInString(text[:offset])
			return nil, fmt.Errorf("invalid JSON near character %d; retain only gws stdout", pos)
		}
		page, err := validatePage(rawPage, field)
		if err != nil {
			return nil, err
		}
		if len(pages) > 0 {
			prevTok, _ := pages[len(pages)-1]["nextPageToken"].(string)
			if prevTok == "" {
				return nil, errors.New("page after a terminal page; do not concatenate separate queries")
			}
		}
		pages = append(pages, page)
		offset += consumed
	}
	return pages, nil
}

// CollectPages decodes a concatenated JSON/NDJSON stream and validates pagination completeness.
func CollectPages(text, field string, allowIncomplete bool) (PagesReport, error) {
	if strings.TrimSpace(field) == "" {
		return PagesReport{}, errors.New("--items must be a non-empty key name")
	}
	pages, err := decodePageStream(text, field)
	if err != nil {
		return PagesReport{}, err
	}
	if len(pages) == 0 {
		return PagesReport{}, errors.New("no pages found; an empty stream is not a successful empty result")
	}
	var tokPtr *string
	if lastTok, ok := pages[len(pages)-1]["nextPageToken"].(string); ok && lastTok != "" {
		tokPtr = &lastTok
	}
	incomplete := false
	items := []any{}
	for _, p := range pages {
		if flag, _ := p["incompleteSearch"].(bool); flag {
			incomplete = true
		}
		if arr, ok := p[field].([]any); ok {
			items = append(items, arr...)
		}
	}
	complete := tokPtr == nil && !incomplete
	if !complete && !allowIncomplete {
		return PagesReport{}, errors.New("results are incomplete; narrow/refine the query or use --allow-incomplete for a labeled sample")
	}
	return PagesReport{
		Items:            items,
		PageCount:        len(pages),
		Complete:         complete,
		NextPageToken:    tokPtr,
		IncompleteSearch: incomplete,
	}, nil
}

func readBoundedPagesInput(stdin io.Reader, source string) (string, error) {
	limit := int64(maxPagesInputBytes + 1)
	var data []byte
	var err error
	if source == "-" {
		data, err = io.ReadAll(io.LimitReader(stdin, limit))
	} else {
		info, lerr := os.Lstat(source)
		if lerr != nil {
			return "", lerr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("refusing symlinked input file")
		}
		//nolint:gosec // G304: source is a user-supplied JSON/NDJSON file checked against symlinks.
		f, oerr := os.Open(source)
		if oerr != nil {
			return "", oerr
		}
		defer func() { _ = f.Close() }()
		data, err = io.ReadAll(io.LimitReader(f, limit))
	}
	if err != nil {
		return "", err
	}
	if len(data) > maxPagesInputBytes {
		return "", fmt.Errorf("input exceeds %d bytes limit", maxPagesInputBytes)
	}
	if !utf8.Valid(data) {
		return "", errors.New("input is not valid UTF-8; retain only UTF-8 gws stdout")
	}
	return string(data), nil
}

// RunPages executes `dot tool gws pages`.
func RunPages(state *dotcli.State, opts PagesOptions) error {
	if strings.TrimSpace(opts.Items) == "" {
		return errs.NewUsage("--items must be a non-empty key name")
	}
	text, err := readBoundedPagesInput(state.Stdin, opts.Input)
	if err != nil {
		return err
	}
	rep, err := CollectPages(text, opts.Items, opts.AllowIncomplete)
	if err != nil {
		return err
	}
	return report.WriteJSON(state.Stdout, rep)
}
