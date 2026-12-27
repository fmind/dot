package gws

import (
	"context"
	"crypto/md5" //nolint:gosec // G501: Drive API exposes md5Checksum for read-back integrity verification.
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	googleDocMIME = "application/vnd.google-apps.document"
	maxListPages  = 100
)

var (
	driveIDRE     = regexp.MustCompile(`^[A-Za-z0-9_-]{8,128}$`)
	mimeTypeRE    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,126}/[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,126}$`)
	controlCharRE = regexp.MustCompile(`[\x00-\x1f\x7f]`)
	safeSuffixRE  = regexp.MustCompile(`^\.[A-Za-z0-9]{1,10}$`)
	mimeOverrides = map[string]string{
		".md":   "text/markdown",
		".html": "text/html",
		".htm":  "text/html",
		".pdf":  "application/pdf",
		".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		".csv":  "text/csv",
	}
)

// DriveUploadOptions configures `dot tool gws drive-upload`.
type DriveUploadOptions struct {
	Source         string
	DriveFolder    string
	HasDriveFolder bool
	FileID         string
	HasFileID      bool
	Name           string
	HasName        bool
	ContentType    string
	HasContentType bool
	TargetMIME     string
	HasTargetMIME  bool
	ProtectCopy    bool
	DryRun         bool
	AsJSON         bool
}

// DriveUploadReport is the output payload of `dot tool gws drive-upload`.
type DriveUploadReport struct {
	OK                bool    `json:"ok"`
	DryRun            bool    `json:"dry_run,omitempty"`
	Action            string  `json:"action,omitempty"`
	ID                string  `json:"id,omitempty"`
	Name              any     `json:"name,omitempty"`
	MIMEType          any     `json:"mimeType,omitempty"`
	WebViewLink       any     `json:"webViewLink,omitempty"`
	Source            string  `json:"source,omitempty"`
	RemoteName        string  `json:"remote_name,omitempty"`
	UploadContentType string  `json:"upload_content_type,omitempty"`
	TargetMIME        string  `json:"target_mime,omitempty"`
	DriveFolder       *string `json:"drive_folder,omitempty"`
	FileID            *string `json:"file_id,omitempty"`
	Size              int64   `json:"size,omitempty"`
	ProtectCopy       bool    `json:"protect_copy,omitempty"`
}

func validateDriveID(val, label string) (string, error) {
	cleaned := strings.TrimSpace(val)
	if !driveIDRE.MatchString(cleaned) {
		return "", errs.NewUsage(fmt.Sprintf("invalid %s: expected 8-128 characters from [A-Za-z0-9_-]", label))
	}
	return cleaned, nil
}

func validateMIMEType(val, label string) (string, error) {
	cleaned := strings.TrimSpace(val)
	if !mimeTypeRE.MatchString(cleaned) {
		return "", errs.NewUsage(fmt.Sprintf("invalid %s: expected a valid RFC 6838 type/subtype", label))
	}
	return cleaned, nil
}

func validateDriveName(val, label string) (string, error) {
	cleaned := strings.TrimSpace(val)
	if cleaned == "" || cleaned == "." || cleaned == ".." || strings.ContainsAny(cleaned, `/\`) || controlCharRE.MatchString(cleaned) {
		return "", errs.NewUsage(fmt.Sprintf("invalid %s: must be a single filename without slashes or control characters", label))
	}
	return cleaned, nil
}

func escapeDriveQuery(val string) string {
	return strings.ReplaceAll(strings.ReplaceAll(val, `\`, `\\`), `'`, `\'`)
}

func mustParamsJSON(m map[string]any) (string, error) { //allow:dynamic-map passes dynamic Google Drive API JSON params and metadata
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func findExistingDriveFile(ctx context.Context, state *app.State, cwd string, env map[string]string, folderID, name, targetMIME string) (map[string]any, bool, error) { //allow:dynamic-map passes dynamic Google Drive API JSON params and metadata
	clauses := []string{
		"'" + folderID + "' in parents",
		"name = '" + escapeDriveQuery(name) + "'",
		"trashed = false",
	}
	if targetMIME != "" {
		clauses = append(clauses, "mimeType = '"+escapeDriveQuery(targetMIME)+"'")
	}
	query := strings.Join(clauses, " and ")
	var matches []map[string]any //allow:dynamic-map passes dynamic Google Drive API JSON params and metadata
	seenTokens := make(map[string]bool)
	pageToken := ""
	for range maxListPages {
		params := map[string]any{ //allow:dynamic-map passes dynamic Google Drive API JSON params and metadata
			"q":                         query,
			"fields":                    "nextPageToken,incompleteSearch,files(id,name,mimeType,webViewLink)",
			"pageSize":                  20,
			"supportsAllDrives":         true,
			"includeItemsFromAllDrives": true,
		}
		if pageToken != "" {
			params["pageToken"] = pageToken
		}
		paramStr, perr := mustParamsJSON(params)
		if perr != nil {
			return nil, false, perr
		}
		data, err := Run(ctx, state.Runner, []string{"drive", "files", "list", "--params", paramStr}, RunOptions{
			Dir:            cwd,
			Env:            env,
			RetryTransient: true,
		})
		if err != nil {
			return nil, false, err
		}
		if inc, _ := data["incompleteSearch"].(bool); inc {
			return nil, false, fmt.Errorf("drive search for '%s' in folder %s was incomplete; specify --file-id", name, folderID)
		}
		matches = appendDriveMatches(matches, data["files"])
		if len(matches) > 1 {
			return nil, false, fmt.Errorf("multiple Drive files (%d+) match '%s' in folder %s; specify --file-id", len(matches), name, folderID)
		}
		rawNext, hasNext := data["nextPageToken"]
		if !hasNext || rawNext == nil || rawNext == "" {
			if len(matches) == 1 {
				return matches[0], true, nil
			}
			return nil, false, nil
		}
		nextTok, ok := rawNext.(string)
		if !ok || seenTokens[nextTok] {
			return nil, false, fmt.Errorf("drive pagination failed for '%s' in folder %s; specify --file-id", name, folderID)
		}
		seenTokens[nextTok] = true
		pageToken = nextTok
	}
	return nil, false, fmt.Errorf("drive pagination exceeded %d pages for '%s' in folder %s; specify --file-id", maxListPages, name, folderID)
}

func appendDriveMatches(matches []map[string]any, rawFiles any) []map[string]any { //allow:dynamic-map passes dynamic Google Drive API JSON params and metadata
	files, ok := rawFiles.([]any)
	if !ok {
		return matches
	}
	for _, f := range files {
		if m, okM := f.(map[string]any); okM { //allow:dynamic-map passes dynamic Google Drive API JSON params and metadata
			matches = append(matches, m)
		}
	}
	return matches
}

func stageAndHashFile(src string, dstRoot *os.Root, dstName string) (md5Hex string, size int64, err error) {
	in, err := fsx.OpenRegularNoFollow(src, "source")
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = in.Close() }()
	out, err := dstRoot.OpenFile(dstName, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", 0, err
	}
	h := md5.New() //nolint:gosec // G401: Drive API md5Checksum comparison, not cryptographic security.
	n, err := io.Copy(io.MultiWriter(out, h), in)
	if err != nil {
		_ = out.Close()
		return "", 0, err
	}
	if err := out.Close(); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func resolveExistingByID(ctx context.Context, state *app.State, cwd string, env map[string]string, existingID, finalMIME, targetMIME string) (string, error) {
	paramStr, err := mustParamsJSON(map[string]any{"fileId": existingID, "supportsAllDrives": true, "fields": "id,mimeType,trashed"}) //allow:dynamic-map passes dynamic Google Drive API JSON params and metadata
	if err != nil {
		return "", err
	}
	cur, err := Run(ctx, state.Runner, []string{"drive", "files", "get", "--params", paramStr}, RunOptions{
		Dir:            cwd,
		Env:            env,
		RetryTransient: true,
	})
	if err != nil {
		return "", err
	}
	if trashed, _ := cur["trashed"].(bool); trashed {
		return "", fmt.Errorf("refusing drive.files.update on trashed file %s", existingID)
	}
	curMIME, _ := cur["mimeType"].(string)
	if curMIME == "" {
		return "", fmt.Errorf("existing file %s metadata missing mimeType", existingID)
	}
	if curMIME == googleDocMIME {
		return "", fmt.Errorf("refusing drive.files.update on existing Google Doc %s (drops comments/suggestions); patch via documents.batchUpdate or create a new sibling file", existingID)
	}
	if targetMIME == "" && strings.HasPrefix(curMIME, "application/vnd.google-apps.") {
		return "", fmt.Errorf("existing file %s is Google-native ('%s'); pass matching --target-mime", existingID, curMIME)
	}
	if curMIME != finalMIME {
		return "", fmt.Errorf("existing file %s has mimeType '%s', expected '%s'", existingID, curMIME, finalMIME)
	}
	return existingID, nil
}

func resolveUploadTarget(ctx context.Context, state *app.State, cwd string, env map[string]string, existingID, folderID, derivedName, finalMIME, targetMIME string) (string, error) {
	if existingID != "" {
		return resolveExistingByID(ctx, state, cwd, env, existingID, finalMIME, targetMIME)
	}
	if folderID == "" {
		return "", nil
	}
	found, ok, err := findExistingDriveFile(ctx, state, cwd, env, folderID, derivedName, finalMIME)
	if err != nil || !ok {
		return "", err
	}
	foundID, _ := found["id"].(string)
	if foundID == "" {
		return "", fmt.Errorf("existing Drive match for '%s' is missing a valid file id", derivedName)
	}
	if finalMIME == googleDocMIME {
		return "", fmt.Errorf("google Doc '%s' already exists (id=%s); refusing drive.files.update (drops comments/suggestions): patch via documents.batchUpdate or choose a distinct --name", derivedName, foundID)
	}
	return foundID, nil
}

func guessMIME(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if m, ok := mimeOverrides[ext]; ok {
		return m
	}
	if m := mime.TypeByExtension(ext); m != "" {
		if media, _, err := mime.ParseMediaType(m); err == nil && media != "" {
			return media
		}
		return m
	}
	return "application/octet-stream"
}

func parseRemoteSize(raw any) int64 {
	switch v := raw.(type) {
	case float64:
		return int64(v)
	case string:
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return -1
		}
		return n
	default:
		return -1
	}
}

type uploadPlan struct {
	src          string
	size         int64
	folderID     string
	existingID   string
	valTM        string
	uploadMIME   string
	finalMIME    string
	isNative     bool
	explicitName string
	derivedName  string
}

func validateOptFlag(has bool, val, label string, fn func(string, string) (string, error)) (string, error) {
	if !has {
		return "", nil
	}
	return fn(val, label)
}

func buildUploadPlan(opts DriveUploadOptions) (uploadPlan, error) {
	src, err := fsx.RejectSymlinkChain(opts.Source, "source file")
	if err != nil {
		return uploadPlan{}, err
	}
	f, err := fsx.OpenRegularNoFollow(src, "source file")
	if err != nil {
		return uploadPlan{}, fmt.Errorf("source file must exist and be non-empty: %s (%w)", opts.Source, err)
	}
	info, err := f.Stat()
	_ = f.Close()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return uploadPlan{}, fmt.Errorf("source file must exist and be non-empty: %s", opts.Source)
	}
	if opts.HasDriveFolder == opts.HasFileID {
		return uploadPlan{}, errs.NewUsage("provide exactly one of --drive-folder or --file-id")
	}
	p := uploadPlan{src: src, size: info.Size()}
	if p.folderID, err = validateOptFlag(opts.HasDriveFolder, opts.DriveFolder, "--drive-folder", validateDriveID); err != nil {
		return uploadPlan{}, err
	}
	if p.existingID, err = validateOptFlag(opts.HasFileID, opts.FileID, "--file-id", validateDriveID); err != nil {
		return uploadPlan{}, err
	}
	valCT, err := validateOptFlag(opts.HasContentType, opts.ContentType, "--content-type", validateMIMEType)
	if err != nil {
		return uploadPlan{}, err
	}
	if p.valTM, err = validateOptFlag(opts.HasTargetMIME, opts.TargetMIME, "--target-mime", validateMIMEType); err != nil {
		return uploadPlan{}, err
	}
	if p.explicitName, err = validateOptFlag(opts.HasName, opts.Name, "--name", validateDriveName); err != nil {
		return uploadPlan{}, err
	}
	p.uploadMIME = valCT
	if p.uploadMIME == "" {
		p.uploadMIME = guessMIME(src)
	}
	p.finalMIME = p.valTM
	if p.finalMIME == "" {
		p.finalMIME = p.uploadMIME
	}
	p.isNative = strings.HasPrefix(p.finalMIME, "application/vnd.google-apps.")
	p.derivedName = p.explicitName
	if p.derivedName == "" {
		base := filepath.Base(src)
		if p.isNative {
			base = strings.TrimSuffix(base, filepath.Ext(base))
		}
		if p.derivedName, err = validateDriveName(base, "--name"); err != nil {
			return uploadPlan{}, err
		}
	}
	if p.existingID != "" && p.finalMIME == googleDocMIME {
		return uploadPlan{}, errors.New("refusing drive.files.update on an existing Google Doc (drops comments/suggestions); patch via documents.batchUpdate or create a new sibling file")
	}
	return p, nil
}

func runUpload(ctx context.Context, state *app.State, opts DriveUploadOptions) (DriveUploadReport, error) {
	p, err := buildUploadPlan(opts)
	if err != nil {
		return DriveUploadReport{}, err
	}
	if opts.DryRun {
		remoteName := p.derivedName
		if p.existingID != "" {
			remoteName = p.explicitName
		}
		var fPtr, ePtr *string
		if p.folderID != "" {
			fPtr = &p.folderID
		}
		if p.existingID != "" {
			ePtr = &p.existingID
		}
		return DriveUploadReport{
			OK:                true,
			DryRun:            true,
			Source:            p.src,
			RemoteName:        remoteName,
			UploadContentType: p.uploadMIME,
			TargetMIME:        p.finalMIME,
			DriveFolder:       fPtr,
			FileID:            ePtr,
			Size:              p.size,
			ProtectCopy:       opts.ProtectCopy,
		}, nil
	}
	sess, err := NewSession("gws-upload-")
	if err != nil {
		return DriveUploadReport{}, err
	}
	defer sess.Close()
	sessEnv, err := sess.ResolveEnv(ctx, state.Runner)
	if err != nil {
		return DriveUploadReport{}, err
	}
	ext := filepath.Ext(p.src)
	safeSuffix := ""
	if safeSuffixRE.MatchString(ext) {
		safeSuffix = ext
	}
	stagedName := "upload" + safeSuffix
	staged := filepath.Join(sess.Dir, stagedName)
	localMD5, localSize, err := stageAndHashFile(p.src, sess.Root, stagedName)
	if err != nil {
		return DriveUploadReport{}, err
	}
	if localSize == 0 {
		return DriveUploadReport{}, fmt.Errorf("source file must exist and be non-empty: %s", opts.Source)
	}
	targetID, err := resolveUploadTarget(ctx, state, sess.Dir, sessEnv, p.existingID, p.folderID, p.derivedName, p.finalMIME, p.valTM)
	if err != nil {
		return DriveUploadReport{}, err
	}
	return executeAndVerifyUpload(ctx, state, sess.Dir, sessEnv, staged, targetID, localMD5, localSize, p, opts)
}

func verifyUploadedReadback(verified map[string]any, uploadedID, localMD5 string, localSize int64, p uploadPlan, protectCopy bool) error { //allow:dynamic-map passes dynamic Google Drive API JSON params and metadata
	if trashed, _ := verified["trashed"].(bool); trashed {
		return fmt.Errorf("read-back failed: file %s is trashed", uploadedID)
	}
	if gotMIME, _ := verified["mimeType"].(string); gotMIME != p.finalMIME {
		return fmt.Errorf("read-back mimeType mismatch: expected %s, got %s", p.finalMIME, gotMIME)
	}
	if protectCopy {
		if ok, _ := verified["copyRequiresWriterPermission"].(bool); !ok {
			return fmt.Errorf("read-back failed: copyRequiresWriterPermission not enabled for %s", uploadedID)
		}
	}
	if p.isNative {
		return nil
	}
	if gotMD5, _ := verified["md5Checksum"].(string); gotMD5 != localMD5 {
		return fmt.Errorf("read-back MD5 missing or mismatch for %s", uploadedID)
	}
	if parseRemoteSize(verified["size"]) != localSize {
		return fmt.Errorf("read-back size missing or mismatch for %s", uploadedID)
	}
	return nil
}

func executeAndVerifyUpload(ctx context.Context, state *app.State, cwd string, env map[string]string, staged, targetID, localMD5 string, localSize int64, p uploadPlan, opts DriveUploadOptions) (DriveUploadReport, error) {
	fields := "id,name,mimeType,webViewLink,trashed,md5Checksum,size"
	if opts.ProtectCopy {
		fields += ",copyRequiresWriterPermission"
	}
	meta := make(map[string]any) //allow:dynamic-map passes dynamic Google Drive API JSON params and metadata
	if targetID == "" {
		meta["name"] = p.derivedName
		meta["parents"] = []string{p.folderID}
		if p.valTM != "" {
			meta["mimeType"] = p.valTM
		}
	} else if opts.HasName {
		meta["name"] = p.explicitName
	}
	if opts.ProtectCopy {
		meta["copyRequiresWriterPermission"] = true
	}
	params := map[string]any{"supportsAllDrives": true, "fields": fields} //allow:dynamic-map passes dynamic Google Drive API JSON params and metadata
	op := "create"
	if targetID != "" {
		op = "update"
		params["fileId"] = targetID
	}
	paramStr, err := mustParamsJSON(params)
	if err != nil {
		return DriveUploadReport{}, err
	}
	cmd := []string{"drive", "files", op, "--params", paramStr}
	if len(meta) > 0 {
		metaStr, merr := mustParamsJSON(meta)
		if merr != nil {
			return DriveUploadReport{}, merr
		}
		cmd = append(cmd, "--json", metaStr)
	}
	cmd = append(cmd, "--upload", filepath.Base(staged), "--upload-content-type", p.uploadMIME)
	uploaded, err := Run(ctx, state.Runner, cmd, RunOptions{Dir: cwd, Env: env})
	if err != nil {
		return DriveUploadReport{}, err
	}
	uploadedID, _ := uploaded["id"].(string)
	if uploadedID == "" {
		return DriveUploadReport{}, errors.New("drive upload response missing file id")
	}
	action := "created"
	if targetID != "" {
		action = "updated"
	}
	getParams, err := mustParamsJSON(map[string]any{"fileId": uploadedID, "supportsAllDrives": true, "fields": fields}) //allow:dynamic-map passes dynamic Google Drive API JSON params and metadata
	if err != nil {
		return DriveUploadReport{}, err
	}
	verified, err := Run(ctx, state.Runner, []string{"drive", "files", "get", "--params", getParams}, RunOptions{Dir: cwd, Env: env, RetryTransient: true})
	if err != nil {
		return DriveUploadReport{}, fmt.Errorf("drive file %s was %s, but read-back failed: %w", uploadedID, action, err)
	}
	if err := verifyUploadedReadback(verified, uploadedID, localMD5, localSize, p, opts.ProtectCopy); err != nil {
		return DriveUploadReport{}, fmt.Errorf("drive file %s was %s, but read-back verification failed: %w", uploadedID, action, err)
	}
	return DriveUploadReport{
		OK:          true,
		Action:      action,
		ID:          uploadedID,
		Name:        verified["name"],
		MIMEType:    verified["mimeType"],
		WebViewLink: verified["webViewLink"],
	}, nil
}

// RunDriveUpload executes `dot tool gws drive-upload`.
func RunDriveUpload(ctx context.Context, state *app.State, opts DriveUploadOptions) error {
	rep, err := runUpload(ctx, state, opts)
	if err != nil {
		return err
	}
	if opts.AsJSON {
		return report.WriteJSON(state.Stdout, rep)
	}
	if rep.DryRun {
		_, err = fmt.Fprintf(state.Stdout, "ok: true\ndry_run: true\nsource: %s\nremote_name: %s\nupload_content_type: %s\ntarget_mime: %s\nsize: %d\nprotect_copy: %t\n",
			rep.Source, rep.RemoteName, rep.UploadContentType, rep.TargetMIME, rep.Size, rep.ProtectCopy)
		return err
	}
	_, err = fmt.Fprintf(state.Stdout, "ok: true\naction: %s\nid: %s\nname: %v\nmimeType: %v\nwebViewLink: %v\n",
		rep.Action, rep.ID, rep.Name, rep.MIMEType, rep.WebViewLink)
	return err
}
