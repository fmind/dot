package gwstool

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

const maxChatBytes = 30_000

var (
	chatHeadingRE   = regexp.MustCompile(`^\s{0,3}#{1,6}\s`)
	mdDeepHeadingRE = regexp.MustCompile(`^\s{0,3}#{4,6}\s`)
	chatTableRE     = regexp.MustCompile(`^\s*\|?\s*:?-{3,}:?\s*\|`)
	chatBoldLinkRE  = regexp.MustCompile(`\*\*\S|\[[^\]]+\]\(`)
	chatThreadRE    = regexp.MustCompile(`^spaces/[A-Za-z0-9_-]+/threads/[A-Za-z0-9_.-]+$`)
)

// ChatOptions configures `dot tool gws chat-body`.
type ChatOptions struct {
	Input     string
	Syntax    string
	Thread    string
	HasThread bool
}

// ChatThread wraps the Google Chat thread resource name.
type ChatThread struct {
	Name string `json:"name"`
}

// ChatBody is the validated Google Chat request payload.
type ChatBody struct {
	Text         string      `json:"text"`
	MarkupSyntax string      `json:"markupSyntax"`
	Thread       *ChatThread `json:"thread,omitempty"`
}

func stripInlineBackticks(line string) string {
	var out strings.Builder
	i := 0
	for i < len(line) {
		if line[i] != '`' {
			out.WriteByte(line[i])
			i++
			continue
		}
		j := i
		for j < len(line) && line[j] == '`' {
			j++
		}
		ticks := line[i:j]
		end := strings.Index(line[j:], ticks)
		if end < 0 {
			out.WriteString(ticks)
			i = j
			continue
		}
		i = j + end + len(ticks)
	}
	return out.String()
}

func validateChatProseLine(line, syntax string) error {
	prose := stripInlineBackticks(line)
	if syntax == "chat" {
		if chatHeadingRE.MatchString(prose) {
			return errors.New("replace Markdown headings with a short bold label in native Chat syntax")
		}
		if chatTableRE.MatchString(prose) {
			return errors.New("replace the Markdown table with labeled bullets or link a Sheet")
		}
		if chatBoldLinkRE.MatchString(prose) {
			return errors.New("found Markdown bold/link: use --syntax markdown or author native Chat markup")
		}
		return nil
	}
	if mdDeepHeadingRE.MatchString(prose) {
		return errors.New("chat Markdown supports up to 3 heading levels (#, ##, ###)")
	}
	return nil
}

func validateChatLines(text, syntax string) error {
	fence := false
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		stripped := strings.TrimLeft(line, " \t")
		if !fence && strings.HasPrefix(stripped, "~~~") {
			return errors.New("use bare triple-backtick fences instead of tilde fences in Chat")
		}
		if strings.HasPrefix(stripped, "```") {
			if strings.TrimSpace(line) != "```" {
				if !fence {
					return errors.New("use bare triple-backtick fences without a language label in Chat")
				}
				return errors.New("close the triple-backtick code block with a bare closing fence")
			}
			fence = !fence
			continue
		}
		if !fence {
			if err := validateChatProseLine(line, syntax); err != nil {
				return err
			}
		}
	}
	if fence {
		return errors.New("close the triple-backtick code block before preparing the message")
	}
	return nil
}

// BuildChatBody validates message text and syntax and constructs a Google Chat payload.
func BuildChatBody(text, syntax, thread string, hasThread bool) (ChatBody, error) {
	if syntax != "chat" && syntax != "markdown" {
		return ChatBody{}, errors.New("syntax must be 'chat' or 'markdown'")
	}
	if strings.TrimSpace(text) == "" {
		return ChatBody{}, errors.New("message is empty; supply a non-empty UTF-8 text file")
	}
	if len(text) > maxChatBytes {
		return ChatBody{}, errors.New("text exceeds the helper's 30000-byte budget; shorten it or link a document")
	}
	if err := validateChatLines(text, syntax); err != nil {
		return ChatBody{}, err
	}
	markup := "MARKUP_SYNTAX_CHAT"
	if syntax == "markdown" {
		markup = "MARKUP_SYNTAX_MARKDOWN"
	}
	body := ChatBody{Text: text, MarkupSyntax: markup}
	if hasThread {
		last := thread[strings.LastIndex(thread, "/")+1:]
		if !chatThreadRE.MatchString(thread) || last == "." || last == ".." {
			return ChatBody{}, errs.NewUsage("thread must be an observed spaces/SPACE/threads/THREAD resource name")
		}
		body.Thread = &ChatThread{Name: thread}
	}
	return body, nil
}

func readBoundedUTF8Chat(stdin io.Reader, source string) (string, error) {
	limit := int64(maxChatBytes + 1)
	var data []byte
	var err error
	if source == "-" {
		data, err = io.ReadAll(io.LimitReader(stdin, limit))
	} else {
		//nolint:gosec // G304: source is a user-supplied message text file.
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
	if len(data) > maxChatBytes {
		return "", errors.New("text exceeds the helper's 30000-byte budget; shorten it or link a document")
	}
	if !utf8.Valid(data) {
		return "", errors.New("input is not valid UTF-8")
	}
	return string(data), nil
}

// RunChatBody executes `dot tool gws chat-body`.
func RunChatBody(state *dotcli.State, opts ChatOptions) error {
	syntax := opts.Syntax
	if syntax == "" {
		syntax = "chat"
	}
	if syntax != "chat" && syntax != "markdown" {
		return errs.NewUsage(fmt.Sprintf("invalid --syntax %q (expected chat or markdown)", syntax))
	}
	text, err := readBoundedUTF8Chat(state.Stdin, opts.Input)
	if err != nil {
		return err
	}
	body, err := BuildChatBody(text, syntax, opts.Thread, opts.HasThread)
	if err != nil {
		return err
	}
	return report.WriteJSON(state.Stdout, body)
}
