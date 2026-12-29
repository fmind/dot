package gws

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/app"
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
	DocumentID          *string       `json:"documentId"`
	Title               *string       `json:"title"`
	SuggestionsViewMode *string       `json:"suggestionsViewMode"`
	Coverage            string        `json:"coverage"`
	Sections            []DocsSection `json:"sections"`
}

type docsSuggestionMeta struct {
	SuggestedInsertionIDs []string `json:"suggestedInsertionIds"`
	SuggestedDeletionIDs  []string `json:"suggestedDeletionIds"`
}

type docsTextRun struct {
	docsSuggestionMeta

	Content string `json:"content"`
}

type docsPerson struct {
	docsSuggestionMeta

	PersonProperties *struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"personProperties"`
}

type docsRichLink struct {
	docsSuggestionMeta

	RichLinkProperties *struct {
		Title string `json:"title"`
		URI   string `json:"uri"`
	} `json:"richLinkProperties"`
}

type docsDateElement struct {
	docsSuggestionMeta

	DateElementProperties *struct {
		DisplayText string `json:"displayText"`
	} `json:"dateElementProperties"`
}

type docsDropdown struct {
	docsSuggestionMeta

	DropdownProperties *struct {
		DisplayValue string `json:"displayValue"`
	} `json:"dropdownProperties"`
}

type docsFootnoteRef struct {
	docsSuggestionMeta

	FootnoteNumber string `json:"footnoteNumber"`
}

type docsParagraphElement struct {
	TextRun             *docsTextRun        `json:"textRun"`
	InlineObjectElement *docsSuggestionMeta `json:"inlineObjectElement"`
	Person              *docsPerson         `json:"person"`
	RichLink            *docsRichLink       `json:"richLink"`
	DateElement         *docsDateElement    `json:"dateElement"`
	Dropdown            *docsDropdown       `json:"dropdown"`
	FootnoteReference   *docsFootnoteRef    `json:"footnoteReference"`
}

type docsParagraph struct {
	Elements []docsParagraphElement `json:"elements"`
}

type docsTableCell struct {
	Content []docsStructuralElement `json:"content"`
}

type docsTableRow struct {
	TableCells []docsTableCell `json:"tableCells"`
}

type docsTable struct {
	TableRows []docsTableRow `json:"tableRows"`
}

type docsTOC struct {
	Content []docsStructuralElement `json:"content"`
}

type docsStructuralElement struct {
	Paragraph       *docsParagraph `json:"paragraph"`
	Table           *docsTable     `json:"table"`
	TableOfContents *docsTOC       `json:"tableOfContents"`
}

type docsSectionContent struct {
	Content []docsStructuralElement `json:"content"`
}

type docsBodyContainer struct {
	Body      jsontext.Value                `json:"body"`
	Headers   map[string]docsSectionContent `json:"headers"`
	Footers   map[string]docsSectionContent `json:"footers"`
	Footnotes map[string]docsSectionContent `json:"footnotes"`
}

type docsTab struct {
	TabProperties jsontext.Value `json:"tabProperties"`
	DocumentTab   jsontext.Value `json:"documentTab"`
	ChildTabs     []docsTab      `json:"childTabs"`
}

type docsTabProperties struct {
	TabID jsontext.Value `json:"tabId"`
	Title *string        `json:"title"`
}

type docsDocument struct {
	docsBodyContainer

	Error               jsontext.Value `json:"error"`
	DocumentID          *string        `json:"documentId"`
	Title               *string        `json:"title"`
	SuggestionsViewMode *string        `json:"suggestionsViewMode"`
	Tabs                []docsTab      `json:"tabs"`
}

func chipLabel(kind, label string) string {
	if label != "" {
		return "[" + kind + ": " + label + "]"
	}
	return "[" + kind + "]"
}

func annotateSuggestion(meta docsSuggestionMeta, text string) string {
	if text == "" {
		return text
	}
	if len(meta.SuggestedInsertionIDs) > 0 {
		text = "[ins: " + text + "]"
	}
	if len(meta.SuggestedDeletionIDs) > 0 {
		text = "[del: " + text + "]"
	}
	return text
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func paragraphRunText(run docsParagraphElement) string {
	switch {
	case run.TextRun != nil:
		return annotateSuggestion(run.TextRun.docsSuggestionMeta, run.TextRun.Content)
	case run.InlineObjectElement != nil:
		return annotateSuggestion(*run.InlineObjectElement, "[inline object]")
	case run.Person != nil:
		label := ""
		if p := run.Person.PersonProperties; p != nil {
			label = firstNonEmpty(p.Name, p.Email)
		}
		return annotateSuggestion(run.Person.docsSuggestionMeta, chipLabel("person", label))
	case run.RichLink != nil:
		label := ""
		if p := run.RichLink.RichLinkProperties; p != nil {
			label = firstNonEmpty(p.Title, p.URI)
		}
		return annotateSuggestion(run.RichLink.docsSuggestionMeta, chipLabel("link", label))
	case run.DateElement != nil:
		label := ""
		if p := run.DateElement.DateElementProperties; p != nil {
			label = p.DisplayText
		}
		return annotateSuggestion(run.DateElement.docsSuggestionMeta, chipLabel("date", label))
	case run.Dropdown != nil:
		label := ""
		if p := run.Dropdown.DropdownProperties; p != nil {
			label = p.DisplayValue
		}
		return annotateSuggestion(run.Dropdown.docsSuggestionMeta, chipLabel("dropdown", label))
	case run.FootnoteReference != nil:
		return annotateSuggestion(run.FootnoteReference.docsSuggestionMeta, chipLabel("footnote", run.FootnoteReference.FootnoteNumber))
	default:
		return ""
	}
}

func structuralText(elements []docsStructuralElement) string {
	var b strings.Builder
	for _, elem := range elements {
		switch {
		case elem.Paragraph != nil:
			for _, run := range elem.Paragraph.Elements {
				if piece := paragraphRunText(run); piece != "" {
					b.WriteString(piece)
				}
			}
		case elem.Table != nil:
			for _, row := range elem.Table.TableRows {
				cells := make([]string, 0, len(row.TableCells))
				for _, cell := range row.TableCells {
					txt := structuralText(cell.Content)
					cells = append(cells, strings.TrimRight(txt, "\n"))
				}
				b.WriteString(strings.Join(cells, "\t"))
				b.WriteByte('\n')
			}
		case elem.TableOfContents != nil:
			b.WriteString(structuralText(elem.TableOfContents.Content))
		}
	}
	return b.String()
}

func addDocSections(sections *[]DocsSection, content docsBodyContainer, tabID, tabTitle *string) error {
	if len(content.Body) == 0 || content.Body.Kind() != '{' {
		return errors.New("body missing; fetch document content without a metadata-only field mask")
	}
	var body docsSectionContent
	if err := json.Unmarshal(content.Body, &body); err != nil {
		return errors.New("body missing; fetch document content without a metadata-only field mask")
	}
	*sections = append(*sections, DocsSection{
		TabID:    tabID,
		TabTitle: tabTitle,
		Kind:     "body",
		ID:       "body",
		Text:     structuralText(body.Content),
	})
	for _, group := range []struct {
		kind  string
		items map[string]docsSectionContent
	}{
		{"headers", content.Headers},
		{"footers", content.Footers},
		{"footnotes", content.Footnotes},
	} {
		for _, id := range slices.Sorted(maps.Keys(group.items)) {
			*sections = append(*sections, DocsSection{
				TabID:    tabID,
				TabTitle: tabTitle,
				Kind:     group.kind,
				ID:       id,
				Text:     structuralText(group.items[id].Content),
			})
		}
	}
	return nil
}

func visitDocsTabs(sections *[]DocsSection, tabs []docsTab) error {
	for _, tab := range tabs {
		if len(tab.TabProperties) == 0 {
			return errors.New(`missing required Docs field "tabProperties"; fetch full tab content`)
		}
		if tab.TabProperties.Kind() != '{' {
			return errors.New(`invalid Docs field "tabProperties" (expected object); fetch full tab content`)
		}
		var props docsTabProperties
		if err := json.Unmarshal(tab.TabProperties, &props); err != nil {
			return errors.New(`invalid Docs field "tabProperties" (expected object); fetch full tab content`)
		}
		if len(props.TabID) == 0 {
			return errors.New(`missing required Docs field "tabProperties.tabId"; fetch full tab content`)
		}
		if props.TabID.Kind() != '"' {
			return errors.New(`invalid Docs field "tabProperties.tabId" (expected string); fetch full tab content`)
		}
		var tabIDStr string
		if err := json.Unmarshal(props.TabID, &tabIDStr); err != nil {
			return errors.New(`invalid Docs field "tabProperties.tabId" (expected string); fetch full tab content`)
		}
		if len(tab.DocumentTab) == 0 {
			return errors.New(`missing required Docs field "documentTab"; fetch full tab content`)
		}
		if tab.DocumentTab.Kind() != '{' {
			return errors.New(`invalid Docs field "documentTab" (expected object); fetch full tab content`)
		}
		var docTab docsBodyContainer
		if err := json.Unmarshal(tab.DocumentTab, &docTab); err != nil {
			return errors.New(`invalid Docs field "documentTab" (expected object); fetch full tab content`)
		}
		if err := addDocSections(sections, docTab, &tabIDStr, props.Title); err != nil {
			return err
		}
		if err := visitDocsTabs(sections, tab.ChildTabs); err != nil {
			return err
		}
	}
	return nil
}

// ExtractDocsTextRaw extracts labeled body, header, footer, and footnote sections from raw Docs JSON bytes.
func ExtractDocsTextRaw(raw jsontext.Value) (DocsReport, error) {
	if raw.Kind() != '{' {
		return DocsReport{}, errors.New("expected a successful documents.get object")
	}
	var root docsDocument
	if err := json.Unmarshal(raw, &root); err != nil {
		return DocsReport{}, fmt.Errorf("invalid Docs document JSON: %w", err)
	}
	if len(root.Error) > 0 {
		return DocsReport{}, errors.New("expected a successful documents.get object")
	}
	var sections []DocsSection
	coverage := "text-only; returned tabs"
	switch {
	case len(root.Tabs) > 0:
		if err := visitDocsTabs(&sections, root.Tabs); err != nil {
			return DocsReport{}, err
		}
	case len(root.Body) > 0 && root.Body.Kind() != 'n':
		coverage = "text-only; legacy body covers only the first tab"
		if err := addDocSections(&sections, root.docsBodyContainer, nil, nil); err != nil {
			return DocsReport{}, err
		}
	case len(root.Body) > 0:
		return DocsReport{}, errors.New("body missing; fetch document content without a metadata-only field mask")
	default:
		return DocsReport{}, errors.New("no body or tabs; fetch documents.get with includeTabsContent=true")
	}
	return DocsReport{
		DocumentID:          root.DocumentID,
		Title:               root.Title,
		SuggestionsViewMode: root.SuggestionsViewMode,
		Coverage:            coverage,
		Sections:            sections,
	}, nil
}

// RunDocsText executes `dot tool gws docs-text`.
func RunDocsText(state *app.State, source string) error {
	data, err := ReadBoundedUTF8(state.Stdin, source, maxDocsInputBytes, fmt.Sprintf("input exceeds %d bytes limit", maxDocsInputBytes))
	if err != nil {
		if err.Error() == "input is not valid UTF-8" {
			return errors.New("invalid UTF-8 in Docs input; fetch full tab content")
		}
		return err
	}
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	var raw jsontext.Value
	if err := json.UnmarshalDecode(dec, &raw); err != nil {
		offset := dec.InputOffset()
		if se, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
			offset = se.ByteOffset
		}
		pos := utf8.RuneCount(data[:min(max(int(offset), 0), len(data))])
		return fmt.Errorf("invalid JSON near character %d", pos)
	}
	if strings.TrimSpace(string(data[min(int(dec.InputOffset()), len(data)):])) != "" {
		pos := utf8.RuneCount(data[:min(int(dec.InputOffset()), len(data))])
		return fmt.Errorf("invalid JSON near character %d", pos)
	}
	rep, err := ExtractDocsTextRaw(raw)
	if err != nil {
		return err
	}
	return report.WriteJSON(state.Stdout, rep)
}
