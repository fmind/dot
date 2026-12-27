package maildraft

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/tool/gws"
)

var gmailIDRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Options configures `dot tool gws mail-draft`.
type Options struct {
	Input      string
	To         []string
	Cc         []string
	Bcc        []string
	Remove     []string
	Subject    string
	HasSubject bool
	From       string
	HasFrom    bool
	ReplyTo    string
	HasReplyTo bool
	ReplyAll   bool
	DraftID    string
	HasDraftID bool
	Attach     []string
	DryRun     bool
}

type draftOutput struct {
	DryRun              bool     `json:"dry_run,omitempty"`
	Operation           string   `json:"operation,omitempty"`
	DraftID             *string  `json:"draftId"`
	MessageID           any      `json:"messageId,omitempty"`
	From                string   `json:"from"`
	To                  []string `json:"to"`
	Cc                  []string `json:"cc"`
	Bcc                 []string `json:"bcc"`
	Subject             string   `json:"subject"`
	ThreadID            *string  `json:"threadId"`
	InReplyTo           *string  `json:"inReplyTo"`
	References          *string  `json:"references"`
	MIMEType            string   `json:"mimeType"`
	HasSignature        bool     `json:"hasSignature"`
	HasQuote            bool     `json:"hasQuote"`
	Attachments         []string `json:"attachments"`
	RawLength           int      `json:"rawLength,omitempty"`
	PartMIMETypes       []string `json:"partMimeTypes,omitempty"`
	ReadbackAttachments []string `json:"readbackAttachments,omitempty"`
}

func validateInputs(state *app.State, opts *Options) (string, error) {
	limit := int64(MaxBodyBytes + 1)
	var raw []byte
	var err error
	if opts.Input == "-" {
		raw, err = io.ReadAll(io.LimitReader(state.Stdin, limit))
	} else {
		raw, err = fsx.ReadRegularSafe(opts.Input, "input file", MaxBodyBytes)
	}
	if err != nil {
		return "", err
	}
	if len(raw) > MaxBodyBytes {
		return "", fmt.Errorf("input body exceeds %d bytes limit", MaxBodyBytes)
	}
	if !utf8.Valid(raw) {
		return "", errors.New("input body is not valid UTF-8")
	}
	bodyHTML := string(raw)
	if _, err := ValidateHTMLFragment(bodyHTML); err != nil {
		return "", err
	}
	if err := validateIDsAndRecipients(opts); err != nil {
		return "", err
	}
	if opts.HasSubject && controlCharRE.MatchString(opts.Subject) {
		return "", errs.NewUsage("--subject must not contain control characters")
	}
	if opts.ReplyTo == "" {
		if strings.TrimSpace(opts.Subject) == "" {
			return "", errs.NewUsage("--subject is required when creating a new thread")
		}
		toPairs := parseAddrValuesLenient(opts.To)
		removed := toLowerSet(parseAddrValuesLenient(opts.Remove))
		if len(dedupePairs(toPairs, removed)) == 0 {
			return "", errs.NewUsage("--to is required when creating a new thread")
		}
	}
	for _, p := range opts.Attach {
		if _, _, err := validateAttachment(p); err != nil {
			return "", err
		}
	}
	return bodyHTML, nil
}

func validateIDsAndRecipients(opts *Options) error {
	if opts.HasDraftID {
		cleaned := strings.TrimSpace(opts.DraftID)
		if !gmailIDRE.MatchString(cleaned) {
			return errs.NewUsage("--draft-id must be a valid Gmail draft ID")
		}
		opts.DraftID = cleaned
	}
	if opts.HasReplyTo {
		cleaned := strings.TrimSpace(opts.ReplyTo)
		if !gmailIDRE.MatchString(cleaned) {
			return errs.NewUsage("--reply-to must be a valid Gmail message ID")
		}
		opts.ReplyTo = cleaned
	}
	if opts.HasFrom {
		cleaned := strings.TrimSpace(opts.From)
		if !isValidEmailAddr(cleaned) {
			return errs.NewUsage("--from must be a valid email address")
		}
		opts.From = cleaned
	}
	for _, pair := range []struct {
		flag   string
		values []string
	}{
		{"--to", opts.To},
		{"--cc", opts.Cc},
		{"--bcc", opts.Bcc},
		{"--remove", opts.Remove},
	} {
		if len(pair.values) > 0 {
			if _, err := parseAddrValuesStrict(pair.values, pair.flag); err != nil {
				return errs.NewUsage(err.Error())
			}
		}
	}
	return nil
}

func runGmail(ctx context.Context, r runner.Runner, dir string, env map[string]string, endpoint []string, params map[string]any, label string, extra ...string) (map[string]any, error) { //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
	paramsBytes, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, len(endpoint)+len(extra)+6)
	args = append(args, "gmail", "users")
	args = append(args, endpoint...)
	args = append(args, "--params", string(paramsBytes))
	args = append(args, extra...)
	args = append(args, "--format", "json")
	return gws.Run(ctx, r, args, gws.RunOptions{
		Dir:            dir,
		Env:            env,
		Context:        label,
		Timeout:        60 * time.Second,
		RetryTransient: label != "drafts.create",
	})
}

func pickDefaultSendAs(entries []any) string {
	var fallback string
	for _, raw := range entries {
		e, ok := raw.(map[string]any) //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
		if !ok {
			continue
		}
		email := strings.TrimSpace(asString(e["sendAsEmail"]))
		if fallback == "" {
			fallback = email
		}
		if def, _ := e["isDefault"].(bool); def && email != "" {
			return email
		}
	}
	return fallback
}

func resolveSendAs(ctx context.Context, r runner.Runner, dir string, env map[string]string, fromEmail string) (map[string]any, error) { //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
	sender := strings.TrimSpace(fromEmail)
	if sender == "" {
		listing, err := runGmail(ctx, r, dir, env, []string{"settings", "sendAs", "list"}, map[string]any{"userId": "me"}, "sendAs.list") //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
		if err != nil {
			return nil, err
		}
		entries, _ := listing["sendAs"].([]any)
		sender = pickDefaultSendAs(entries)
		if sender == "" {
			return nil, errors.New("could not resolve a default sendAs address for userId=me")
		}
	}
	return runGmail(ctx, r, dir, env, []string{"settings", "sendAs", "get"}, map[string]any{"userId": "me", "sendAsEmail": sender}, "sendAs.get") //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
}

func uploadAndReadback(ctx context.Context, r runner.Runner, gwsDir string, env map[string]string, threadID, draftIDArg string, rawBytes []byte) (string, map[string]any, error) { //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
	op := "create"
	params := map[string]any{"userId": "me"} //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
	metadata := map[string]any{}             //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
	if threadID != "" {
		metadata["message"] = map[string]any{"threadId": threadID} //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
	}
	if draftIDArg != "" {
		op = "update"
		params["id"] = draftIDArg
		metadata["id"] = draftIDArg
	}
	metaBytes, err := json.Marshal(metadata)
	if err != nil {
		return "", nil, err
	}
	emlPath := filepath.Join(gwsDir, "message.eml")
	if err := os.WriteFile(emlPath, rawBytes, 0o600); err != nil {
		return "", nil, err
	}
	created, err := runGmail(ctx, r, gwsDir, env, []string{"drafts", op}, params, "drafts."+op,
		"--json", string(metaBytes), "--upload", "message.eml", "--upload-content-type", "message/rfc822")
	if err != nil {
		return "", nil, err
	}
	draftID := strings.TrimSpace(asString(created["id"]))
	if draftID == "" {
		return "", nil, fmt.Errorf("drafts.%s returned no draft id; do not create the draft again: find it with `gws gmail users drafts list` and rerun with --draft-id <id>", op)
	}
	readback, err := runGmail(ctx, r, gwsDir, env, []string{"drafts", "get"}, map[string]any{"userId": "me", "id": draftID, "format": "full"}, "drafts.get") //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
	if err != nil {
		return "", nil, fmt.Errorf("draft %s was saved, but its read-back failed (%w); do not create it again: rerun with --draft-id %s to update and verify it in place", draftID, err, draftID)
	}
	return draftID, readback, nil
}

// Run validates inputs, composes an HTML multipart MIME message, and creates or updates a Gmail draft.
func Run(ctx context.Context, state *app.State, opts Options) error {
	bodyHTML, err := validateInputs(state, &opts)
	if err != nil {
		return err
	}
	sess, err := gws.NewSession("draft-mail-")
	if err != nil {
		return err
	}
	defer sess.Close()
	sessEnv, err := sess.ResolveEnv(ctx, state.Runner)
	if err != nil {
		return err
	}

	sendAs, err := resolveSendAs(ctx, state.Runner, sess.Dir, sessEnv, opts.From)
	if err != nil {
		return err
	}
	var parentMsg map[string]any //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
	if opts.ReplyTo != "" {
		parentMsg, err = runGmail(ctx, state.Runner, sess.Dir, sessEnv, []string{"messages", "get"}, map[string]any{"userId": "me", "id": opts.ReplyTo, "format": "full"}, "messages.get") //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
		if err != nil {
			return err
		}
	}
	built, err := ComposeDraftPayload(ComposeInput{
		BodyHTML:    bodyHTML,
		SendAs:      sendAs,
		To:          opts.To,
		Cc:          opts.Cc,
		Bcc:         opts.Bcc,
		Remove:      opts.Remove,
		Subject:     opts.Subject,
		ParentMsg:   parentMsg,
		ReplyAll:    opts.ReplyAll,
		Attachments: opts.Attach,
	})
	if err != nil {
		return err
	}
	out := draftOutput{
		From:         built.Summary.From,
		To:           built.Summary.To,
		Cc:           built.Summary.Cc,
		Bcc:          built.Summary.Bcc,
		Subject:      built.Summary.Subject,
		ThreadID:     built.Summary.ThreadID,
		InReplyTo:    built.Summary.InReplyTo,
		References:   built.Summary.References,
		MIMEType:     built.Summary.MIMEType,
		HasSignature: built.Summary.HasSignature,
		HasQuote:     built.Summary.HasQuote,
		Attachments:  built.Summary.Attachments,
	}
	if opts.DryRun {
		op := "users.drafts.create"
		if opts.DraftID != "" {
			op = "users.drafts.update"
		}
		out.DryRun = true
		out.Operation = op
		out.DraftID = optStringPtr(opts.DraftID)
		out.RawLength = built.RawLength
		return report.WriteJSON(state.Stdout, out)
	}
	draftID, readback, err := uploadAndReadback(ctx, state.Runner, sess.Dir, sessEnv, built.ThreadID, opts.DraftID, built.RawBytes)
	if err != nil {
		return err
	}
	msgObj, _ := readback["message"].(map[string]any)   //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
	payloadObj, _ := msgObj["payload"].(map[string]any) //allow:dynamic-map passes dynamic Gmail API JSON params and payloads
	out.DraftID = &draftID
	out.MessageID = msgObj["id"]
	if tid := asString(msgObj["threadId"]); tid != "" {
		out.ThreadID = &tid
	}
	if mt := asString(payloadObj["mimeType"]); mt != "" {
		out.MIMEType = mt
	}
	out.PartMIMETypes = CollectPartMIMETypes(payloadObj)
	out.ReadbackAttachments = ExtractAttachmentNames(payloadObj)
	return report.WriteJSON(state.Stdout, out)
}
