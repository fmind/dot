package maildraft

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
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
	MessageID           string   `json:"messageId,omitempty"`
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
	raw, err := gws.ReadBoundedUTF8(state.Stdin, opts.Input, MaxBodyBytes, fmt.Sprintf("input body exceeds %d bytes limit", MaxBodyBytes))
	if err != nil {
		if err.Error() == "input is not valid UTF-8" {
			return "", errors.New("input body is not valid UTF-8")
		}
		return "", err
	}
	validated, err := ValidateHTMLFragment(string(raw))
	if err != nil {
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
	return validated, nil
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

type gmailParams struct {
	UserID      string `json:"userId"`
	ID          string `json:"id,omitempty"`
	Format      string `json:"format,omitempty"`
	SendAsEmail string `json:"sendAsEmail,omitempty"`
}

type gmailDraftMeta struct {
	ID      string `json:"id,omitempty"`
	Message *struct {
		ThreadID string `json:"threadId,omitempty"`
	} `json:"message,omitempty"`
}

type sendAsListResp struct {
	SendAs []SendAsProfile `json:"sendAs"`
}

type gmailDraftResp struct {
	ID      string        `json:"id"`
	Message *GmailMessage `json:"message"`
}

func runGmail[T any](ctx context.Context, r runner.Runner, dir string, env map[string]string, timeout time.Duration, endpoint []string, params gmailParams, label string, extra ...string) (T, error) {
	var zero T
	paramsBytes, err := json.Marshal(params)
	if err != nil {
		return zero, err
	}
	args := make([]string, 0, len(endpoint)+len(extra)+6)
	args = append(args, "gmail", "users")
	args = append(args, endpoint...)
	args = append(args, "--params", string(paramsBytes))
	args = append(args, extra...)
	args = append(args, "--format", "json")
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return gws.RunJSON[T](ctx, r, args, gws.RunOptions{
		Dir:            dir,
		Env:            env,
		Context:        label,
		Timeout:        timeout,
		RetryTransient: label != "drafts.create",
	})
}

func pickDefaultSendAs(entries []SendAsProfile) string {
	var fallback string
	for _, e := range entries {
		email := strings.TrimSpace(e.SendAsEmail)
		if fallback == "" {
			fallback = email
		}
		if e.IsDefault && email != "" {
			return email
		}
	}
	return fallback
}

func resolveSendAs(ctx context.Context, r runner.Runner, dir string, env map[string]string, timeout time.Duration, fromEmail string) (SendAsProfile, error) {
	sender := strings.TrimSpace(fromEmail)
	if sender == "" {
		listing, err := runGmail[sendAsListResp](ctx, r, dir, env, timeout, []string{"settings", "sendAs", "list"}, gmailParams{UserID: "me"}, "sendAs.list")
		if err != nil {
			return SendAsProfile{}, err
		}
		sender = pickDefaultSendAs(listing.SendAs)
		if sender == "" {
			return SendAsProfile{}, errors.New("could not resolve a default sendAs address for userId=me")
		}
	}
	return runGmail[SendAsProfile](ctx, r, dir, env, timeout, []string{"settings", "sendAs", "get"}, gmailParams{UserID: "me", SendAsEmail: sender}, "sendAs.get")
}

func uploadAndReadback(ctx context.Context, r runner.Runner, sess *gws.Session, env map[string]string, timeout time.Duration, threadID, draftIDArg string, rawBytes []byte) (string, gmailDraftResp, error) {
	op := "create"
	params := gmailParams{UserID: "me"}
	var metadata gmailDraftMeta
	if threadID != "" {
		metadata.Message = &struct {
			ThreadID string `json:"threadId,omitempty"`
		}{ThreadID: threadID}
	}
	if draftIDArg != "" {
		op = "update"
		params.ID = draftIDArg
		metadata.ID = draftIDArg
	}
	metaBytes, err := json.Marshal(metadata)
	if err != nil {
		return "", gmailDraftResp{}, err
	}
	f, err := sess.Root.OpenFile("message.eml", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", gmailDraftResp{}, err
	}
	if _, err := f.Write(rawBytes); err != nil {
		_ = f.Close()
		return "", gmailDraftResp{}, err
	}
	if err := f.Close(); err != nil {
		return "", gmailDraftResp{}, err
	}
	created, err := runGmail[gmailDraftResp](ctx, r, sess.Dir, env, timeout, []string{"drafts", op}, params, "drafts."+op,
		"--json", string(metaBytes), "--upload", "message.eml", "--upload-content-type", "message/rfc822")
	if err != nil {
		return "", gmailDraftResp{}, err
	}
	draftID := strings.TrimSpace(created.ID)
	if draftID == "" {
		return "", gmailDraftResp{}, fmt.Errorf("drafts.%s returned no draft id; do not create the draft again: find it with `gws gmail users drafts list` and rerun with --draft-id <id>", op)
	}
	readback, err := runGmail[gmailDraftResp](ctx, r, sess.Dir, env, timeout, []string{"drafts", "get"}, gmailParams{UserID: "me", ID: draftID, Format: "full"}, "drafts.get")
	if err != nil {
		return "", gmailDraftResp{}, fmt.Errorf("draft %s was saved, but its read-back failed (%w); do not create it again: rerun with --draft-id %s to update and verify it in place", draftID, err, draftID)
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

	sendAs, err := resolveSendAs(ctx, state.Runner, sess.Dir, sessEnv, state.Timeout, opts.From)
	if err != nil {
		return err
	}
	var parentMsg *GmailMessage
	if opts.ReplyTo != "" {
		msg, gerr := runGmail[GmailMessage](ctx, state.Runner, sess.Dir, sessEnv, state.Timeout, []string{"messages", "get"}, gmailParams{UserID: "me", ID: opts.ReplyTo, Format: "full"}, "messages.get")
		if gerr != nil {
			return gerr
		}
		parentMsg = &msg
	}
	built, err := ComposeDraftPayload(ComposeInput{
		BodyHTML:         bodyHTML,
		BodyPrevalidated: true,
		SendAs:           sendAs,
		To:               opts.To,
		Cc:               opts.Cc,
		Bcc:              opts.Bcc,
		Remove:           opts.Remove,
		Subject:          opts.Subject,
		ParentMsg:        parentMsg,
		ReplyAll:         opts.ReplyAll,
		Attachments:      opts.Attach,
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
	draftID, readback, err := uploadAndReadback(ctx, state.Runner, sess, sessEnv, state.Timeout, built.ThreadID, opts.DraftID, built.RawBytes)
	if err != nil {
		return err
	}
	out.DraftID = &draftID
	if msg := readback.Message; msg != nil {
		out.MessageID = msg.ID
		if tid := strings.TrimSpace(msg.ThreadID); tid != "" {
			out.ThreadID = &tid
		}
		if p := msg.Payload; p != nil {
			if p.MIMEType != "" {
				out.MIMEType = p.MIMEType
			}
			out.PartMIMETypes = CollectPartMIMETypes(p)
			out.ReadbackAttachments = ExtractAttachmentNames(p)
		}
	}
	return report.WriteJSON(state.Stdout, out)
}
