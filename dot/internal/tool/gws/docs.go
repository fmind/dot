package gws

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
)

const maxDocsInputBytes = 50 * 1024 * 1024

// DocsSection represents one extracted body, header, footer, or footnote section.
type DocsSection struct {
	TabID    *string `json:"tabId"`
	TabTitle *string `json:"tabTitle"`
	Kind     string  `json:"kind"`
	ID       string  `json:"id"`
	Text     string  `json:"text"`
}

// DocsReport is the structured text extraction payload emitted by `dot tool gws docs-text`.
type DocsReport struct {
	DocumentID          any           `json:"documentId"`
	Title               any           `json:"title"`
	SuggestionsViewMode any           `json:"suggestionsViewMode"`
	Coverage            string        `json:"coverage"`
	Sections            []DocsSection `json:"sections"`
}

type chipExtractor struct {
	kind     string
	propsKey string
	fields   []string
}

var chipExtractors = []struct {
	key  string
	spec chipExtractor
}{
	{"person", chipExtractor{"person", "personProperties", []string{"name", "email"}}},
	{"richLink", chipExtractor{"link", "richLinkProperties", []string{"title", "uri"}}},
	{"dateElement", chipExtractor{"date", "dateElementProperties", []string{"displayText"}}},
	{"dropdown", chipExtractor{"dropdown", "dropdownProperties", []string{"displayValue"}}},
	{"footnoteReference", chipExtractor{"footnote", "", []string{"footnoteNumber"}}},
}

func chipLabel(kind, label string) string {
	if label != "" {
		return "[" + kind + ": " + label + "]"
	}
	return "[" + kind + "]"
}

func hasNonEmptySlice(m map[string]any, key string) bool { //allow:dynamic-map walks dynamic Google Docs REST API JSON trees
	if m == nil {
		return false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return false
	}
	switch t := v.(type) {
	case []any:
		return len(t) > 0
	case string:
		return t != ""
	default:
		return false
	}
}

func annotateSuggestion(elem map[string]any, text string) string { //allow:dynamic-map walks dynamic Google Docs REST API JSON trees
	if text == "" {
		return text
	}
	if hasNonEmptySlice(elem, "suggestedInsertionIds") {
		text = "[ins: " + text + "]"
	}
	if hasNonEmptySlice(elem, "suggestedDeletionIds") {
		text = "[del: " + text + "]"
	}
	return text
}

func asMap(v any) map[string]any { //allow:dynamic-map walks dynamic Google Docs REST API JSON trees
	m, _ := v.(map[string]any) //allow:dynamic-map walks dynamic Google Docs REST API JSON trees
	return m
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func paragraphRunText(run map[string]any) string { //allow:dynamic-map walks dynamic Google Docs REST API JSON trees
	if raw, has := run["textRun"]; has {
		tr := asMap(raw)
		content, _ := tr["content"].(string)
		return annotateSuggestion(tr, content)
	}
	if raw, has := run["inlineObjectElement"]; has {
		return annotateSuggestion(asMap(raw), "[inline object]")
	}
	for _, entry := range chipExtractors {
		raw, has := run[entry.key]
		if !has {
			continue
		}
		elem := asMap(raw)
		src := elem
		if entry.spec.propsKey != "" {
			src = asMap(elem[entry.spec.propsKey])
		}
		label := ""
		for _, f := range entry.spec.fields {
			if val, ok := src[f]; ok && val != nil {
				if s, okS := val.(string); okS && s != "" {
					label = s
					break
				}
			}
		}
		return annotateSuggestion(elem, chipLabel(entry.spec.kind, label))
	}
	return ""
}

func structuralText(elements []any) string {
	var b strings.Builder
	for _, item := range elements {
		elem := asMap(item)
		if elem == nil {
			continue
		}
		if pRaw, has := elem["paragraph"]; has {
			for _, runRaw := range asSlice(asMap(pRaw)["elements"]) {
				if piece := paragraphRunText(asMap(runRaw)); piece != "" {
					b.WriteString(piece)
				}
			}
		} else if tRaw, has := elem["table"]; has {
			for _, rowRaw := range asSlice(asMap(tRaw)["tableRows"]) {
				row := asMap(rowRaw)
				cellItems := asSlice(row["tableCells"])
				cells := make([]string, 0, len(cellItems))
				for _, cRaw := range cellItems {
					txt := structuralText(asSlice(asMap(cRaw)["content"]))
					cells = append(cells, strings.TrimRight(txt, "\n"))
				}
				b.WriteString(strings.Join(cells, "\t"))
				b.WriteByte('\n')
			}
		} else if tocRaw, has := elem["tableOfContents"]; has {
			b.WriteString(structuralText(asSlice(asMap(tocRaw)["content"])))
		}
	}
	return b.String()
}

func addDocSections(sections *[]DocsSection, content map[string]any, tabID, tabTitle *string) error { //allow:dynamic-map walks dynamic Google Docs REST API JSON trees
	bodyRaw, hasBody := content["body"]
	body, okB := bodyRaw.(map[string]any) //allow:dynamic-map walks dynamic Google Docs REST API JSON trees
	if !hasBody || !okB {
		return errors.New("body missing; fetch document content without a metadata-only field mask")
	}
	*sections = append(*sections, DocsSection{
		TabID:    tabID,
		TabTitle: tabTitle,
		Kind:     "body",
		ID:       "body",
		Text:     structuralText(asSlice(body["content"])),
	})
	for _, kind := range []string{"headers", "footers", "footnotes"} {
		group := asMap(content[kind])
		for _, id := range slices.Sorted(maps.Keys(group)) {
			*sections = append(*sections, DocsSection{
				TabID:    tabID,
				TabTitle: tabTitle,
				Kind:     kind,
				ID:       id,
				Text:     structuralText(asSlice(asMap(group[id])["content"])),
			})
		}
	}
	return nil
}

func requireMapField(m map[string]any, key string) (map[string]any, error) { //allow:dynamic-map walks dynamic Google Docs REST API JSON trees
	raw, has := m[key]
	if !has {
		return nil, fmt.Errorf("missing required Docs field %q; fetch full tab content", key)
	}
	out, ok := raw.(map[string]any) //allow:dynamic-map walks dynamic Google Docs REST API JSON trees
	if !ok {
		return nil, fmt.Errorf("invalid Docs field %q (expected object); fetch full tab content", key)
	}
	return out, nil
}

func visitDocsTabs(sections *[]DocsSection, tabs []any) error {
	for _, tRaw := range tabs {
		tab, okT := tRaw.(map[string]any) //allow:dynamic-map walks dynamic Google Docs REST API JSON trees
		if !okT {
			return errors.New("invalid Docs tab entry (expected object); fetch full tab content")
		}
		props, err := requireMapField(tab, "tabProperties")
		if err != nil {
			return err
		}
		tabIDRaw, hasID := props["tabId"]
		if !hasID {
			return errors.New(`missing required Docs field "tabProperties.tabId"; fetch full tab content`)
		}
		tabIDStr, okID := tabIDRaw.(string)
		if !okID {
			return errors.New(`invalid Docs field "tabProperties.tabId" (expected string); fetch full tab content`)
		}
		var titlePtr *string
		if tStr, okTS := props["title"].(string); okTS {
			titlePtr = &tStr
		}
		docTab, err := requireMapField(tab, "documentTab")
		if err != nil {
			return err
		}
		if err := addDocSections(sections, docTab, &tabIDStr, titlePtr); err != nil {
			return err
		}
		if err := visitDocsTabs(sections, asSlice(tab["childTabs"])); err != nil {
			return err
		}
	}
	return nil
}

// ExtractDocsText extracts labeled body, header, footer, and footnote sections from a Docs JSON object.
func ExtractDocsText(doc any) (DocsReport, error) {
	root, ok := doc.(map[string]any) //allow:dynamic-map walks dynamic Google Docs REST API JSON trees
	if !ok {
		return DocsReport{}, errors.New("expected a successful documents.get object")
	}
	if _, hasErr := root["error"]; hasErr {
		return DocsReport{}, errors.New("expected a successful documents.get object")
	}
	var sections []DocsSection
	tabs := asSlice(root["tabs"])
	coverage := "text-only; returned tabs"
	switch {
	case len(tabs) > 0:
		if err := visitDocsTabs(&sections, tabs); err != nil {
			return DocsReport{}, err
		}
	case root["body"] != nil:
		coverage = "text-only; legacy body covers only the first tab"
		if err := addDocSections(&sections, root, nil, nil); err != nil {
			return DocsReport{}, err
		}
	default:
		if _, hasBody := root["body"]; hasBody {
			return DocsReport{}, errors.New("body missing; fetch document content without a metadata-only field mask")
		}
		return DocsReport{}, errors.New("no body or tabs; fetch documents.get with includeTabsContent=true")
	}
	return DocsReport{
		DocumentID:          root["documentId"],
		Title:               root["title"],
		SuggestionsViewMode: root["suggestionsViewMode"],
		Coverage:            coverage,
		Sections:            sections,
	}, nil
}

func readBoundedDocsInput(stdin io.Reader, source string) ([]byte, error) {
	limit := int64(maxDocsInputBytes + 1)
	var data []byte
	var err error
	if source == "-" {
		data, err = io.ReadAll(io.LimitReader(stdin, limit))
	} else {
		var rerr error
		data, rerr = fsx.ReadRegularSafe(source, "input file", maxDocsInputBytes)
		if rerr != nil {
			if errors.Is(rerr, fsx.ErrSymlink) {
				return nil, rerr
			}
			return nil, fmt.Errorf("unreadable input file %s: %w", source, rerr)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("unreadable input file %s: %w", source, err)
	}
	if len(data) > maxDocsInputBytes {
		return nil, fmt.Errorf("input exceeds %d bytes limit", maxDocsInputBytes)
	}
	return data, nil
}

// RunDocsText executes `dot tool gws docs-text`.
func RunDocsText(state *app.State, source string) error {
	data, err := readBoundedDocsInput(state.Stdin, source)
	if err != nil {
		return err
	}
	if !utf8.Valid(data) {
		return errors.New("invalid UTF-8 in Docs input; fetch full tab content")
	}
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	var doc any
	if err := json.UnmarshalDecode(dec, &doc); err != nil {
		pos := utf8.RuneCount(data[:min(int(dec.InputOffset()), len(data))])
		return fmt.Errorf("invalid JSON near character %d", pos)
	}
	if strings.TrimSpace(string(data[min(int(dec.InputOffset()), len(data)):])) != "" {
		pos := utf8.RuneCount(data[:min(int(dec.InputOffset()), len(data))])
		return fmt.Errorf("invalid JSON near character %d", pos)
	}
	rep, err := ExtractDocsText(doc)
	if err != nil {
		return err
	}
	return report.WriteJSON(state.Stdout, rep)
}
