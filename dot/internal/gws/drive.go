package gws

import (
	"context"
	"crypto/md5" //nolint:gosec // G501: Drive API exposes md5Checksum for read-back integrity verification.
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runctx"
)

const (
	googleDocMIME = "application/vnd.google-apps.document"
	maxListPages  = 100
)

var (
	driveIDRE    = regexp.MustCompile(`^[A-Za-z0-9_-]{8,128}$`)
	mimeTypeRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,126}/[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,126}$`)
	safeSuffixRE = regexp.MustCompile(`^\.[A-Za-z0-9]{1,10}$`)
)

// DriveUploadOptions configures `dot gws drive-upload`.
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

// DriveUploadReport is the output payload of `dot gws drive-upload`.
type DriveUploadReport struct {
	OK                bool    `json:"ok"`
	DryRun            bool    `json:"dry_run,omitempty"`
	Action            string  `json:"action,omitempty"`
	ID                string  `json:"id,omitempty"`
	Name              string  `json:"name,omitempty"`
	MIMEType          string  `json:"mimeType,omitempty"`
	WebViewLink       string  `json:"webViewLink,omitempty"`
	Source            string  `json:"source,omitempty"`
	RemoteName        string  `json:"remote_name,omitempty"`
	UploadContentType string  `json:"upload_content_type,omitempty"`
	TargetMIME        string  `json:"target_mime,omitempty"`
	DriveFolder       *string `json:"drive_folder,omitempty"`
	FileID            *string `json:"file_id,omitempty"`
	Size              int64   `json:"size,omitempty"`
	ProtectCopy       bool    `json:"protect_copy,omitempty"`
}

type driveFile struct {
	ID                           string         `json:"id"`
	Name                         string         `json:"name"`
	MIMEType                     string         `json:"mimeType"`
	WebViewLink                  string         `json:"webViewLink"`
	Trashed                      bool           `json:"trashed"`
	MD5Checksum                  string         `json:"md5Checksum"`
	Size                         jsontext.Value `json:"size"`
	CopyRequiresWriterPermission bool           `json:"copyRequiresWriterPermission"`
}

type driveListResponse struct {
	Files            []driveFile    `json:"files"`
	IncompleteSearch bool           `json:"incompleteSearch"`
	NextPageToken    jsontext.Value `json:"nextPageToken"`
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
	if cleaned == "" || cleaned == "." || cleaned == ".." || strings.ContainsAny(cleaned, `/\`) || report.HasASCIIControl(cleaned) {
		return "", errs.NewUsage(fmt.Sprintf("invalid %s: must be a single filename without slashes or control characters", label))
	}
	return cleaned, nil
}

func escapeDriveQuery(val string) string {
	return strings.ReplaceAll(strings.ReplaceAll(val, `\`, `\\`), `'`, `\'`)
}

type driveListParams struct {
	Q                         string `json:"q"`
	Fields                    string `json:"fields"`
	PageSize                  int    `json:"pageSize"`
	SupportsAllDrives         bool   `json:"supportsAllDrives"`
	IncludeItemsFromAllDrives bool   `json:"includeItemsFromAllDrives"`
	PageToken                 string `json:"pageToken,omitempty"`
}

type driveGetParams struct {
	FileID            string `json:"fileId,omitempty"`
	SupportsAllDrives bool   `json:"supportsAllDrives"`
	Fields            string `json:"fields"`
}

type driveFileMeta struct {
	Name                         string   `json:"name,omitempty"`
	Parents                      []string `json:"parents,omitempty"`
	MIMEType                     string   `json:"mimeType,omitempty"`
	CopyRequiresWriterPermission bool     `json:"copyRequiresWriterPermission,omitempty"`
}

func marshalJSONString(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func findExistingDriveFile(ctx context.Context, state *runctx.State, cwd string, env map[string]string, folderID, name, targetMIME string) (driveFile, bool, error) {
	clauses := []string{
		"'" + folderID + "' in parents",
		"name = '" + escapeDriveQuery(name) + "'",
		"trashed = false",
	}
	if targetMIME != "" {
		clauses = append(clauses, "mimeType = '"+escapeDriveQuery(targetMIME)+"'")
	}
	query := strings.Join(clauses, " and ")
	var matches []driveFile
	seenTokens := make(map[string]bool)
	pageToken := ""
	for range maxListPages {
		params := driveListParams{
			Q:                         query,
			Fields:                    "nextPageToken,incompleteSearch,files(id,name,mimeType,webViewLink)",
			PageSize:                  20,
			SupportsAllDrives:         true,
			IncludeItemsFromAllDrives: true,
			PageToken:                 pageToken,
		}
		paramStr, perr := marshalJSONString(params)
		if perr != nil {
			return driveFile{}, false, perr
		}
		data, err := RunJSON[driveListResponse](ctx, state.Runner, []string{"drive", "files", "list", "--params", paramStr}, RunOptions{
			Dir:            cwd,
			Env:            env,
			Timeout:        state.Timeout,
			RetryTransient: true,
		})
		if err != nil {
			return driveFile{}, false, err
		}
		if data.IncompleteSearch {
			return driveFile{}, false, fmt.Errorf("drive search for '%s' in folder %s was incomplete; specify --file-id", name, folderID)
		}
		matches = append(matches, data.Files...)
		if len(matches) > 1 {
			return driveFile{}, false, fmt.Errorf("multiple Drive files (%d+) match '%s' in folder %s; specify --file-id", len(matches), name, folderID)
		}
		if len(data.NextPageToken) == 0 || data.NextPageToken.Kind() == 'n' {
			if len(matches) == 1 {
				return matches[0], true, nil
			}
			return driveFile{}, false, nil
		}
		var nextTok string
		if err := json.Unmarshal(data.NextPageToken, &nextTok); err != nil {
			return driveFile{}, false, fmt.Errorf("drive pagination failed for '%s' in folder %s; specify --file-id", name, folderID)
		}
		if nextTok == "" {
			if len(matches) == 1 {
				return matches[0], true, nil
			}
			return driveFile{}, false, nil
		}
		if seenTokens[nextTok] {
			return driveFile{}, false, fmt.Errorf("drive pagination failed for '%s' in folder %s; specify --file-id", name, folderID)
		}
		seenTokens[nextTok] = true
		pageToken = nextTok
	}
	return driveFile{}, false, fmt.Errorf("drive pagination exceeded %d pages for '%s' in folder %s; specify --file-id", maxListPages, name, folderID)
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

func resolveExistingByID(ctx context.Context, state *runctx.State, cwd string, env map[string]string, existingID, finalMIME, targetMIME string) (string, error) {
	paramStr, err := marshalJSONString(driveGetParams{FileID: existingID, SupportsAllDrives: true, Fields: "id,mimeType,trashed"})
	if err != nil {
		return "", err
	}
	cur, err := RunJSON[driveFile](ctx, state.Runner, []string{"drive", "files", "get", "--params", paramStr}, RunOptions{
		Dir:            cwd,
		Env:            env,
		Timeout:        state.Timeout,
		RetryTransient: true,
	})
	if err != nil {
		return "", err
	}
	if cur.Trashed {
		return "", fmt.Errorf("refusing drive.files.update on trashed file %s", existingID)
	}
	if cur.MIMEType == "" {
		return "", fmt.Errorf("existing file %s metadata missing mimeType", existingID)
	}
	if cur.MIMEType == googleDocMIME {
		return "", fmt.Errorf("refusing drive.files.update on existing Google Doc %s (drops comments/suggestions); patch via documents.batchUpdate or create a new sibling file", existingID)
	}
	if targetMIME == "" && strings.HasPrefix(cur.MIMEType, "application/vnd.google-apps.") {
		return "", fmt.Errorf("existing file %s is Google-native ('%s'); pass matching --target-mime", existingID, cur.MIMEType)
	}
	if cur.MIMEType != finalMIME {
		return "", fmt.Errorf("existing file %s has mimeType '%s', expected '%s'", existingID, cur.MIMEType, finalMIME)
	}
	return existingID, nil
}

func resolveUploadTarget(ctx context.Context, state *runctx.State, cwd string, env map[string]string, existingID, folderID, derivedName, finalMIME, targetMIME string) (string, error) {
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
	if found.ID == "" {
		return "", fmt.Errorf("existing Drive match for '%s' is missing a valid file id", derivedName)
	}
	if finalMIME == googleDocMIME {
		return "", fmt.Errorf("google Doc '%s' already exists (id=%s); refusing drive.files.update (drops comments/suggestions): patch via documents.batchUpdate or choose a distinct --name", derivedName, found.ID)
	}
	return found.ID, nil
}

func parseRemoteSize(raw jsontext.Value) int64 {
	if len(raw) == 0 || raw.Kind() == 'n' {
		return -1
	}
	if raw.Kind() == '0' {
		var n int64
		if err := json.Unmarshal(raw, &n); err == nil {
			return n
		}
		var f float64
		if err := json.Unmarshal(raw, &f); err == nil {
			if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < 0 || f >= float64(1<<63) {
				return -1
			}
			return int64(f)
		}
		return -1
	}
	if raw.Kind() == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return -1
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return -1
		}
		return n
	}
	return -1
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
		p.uploadMIME = GuessMIME(src)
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

func runUpload(ctx context.Context, state *runctx.State, opts DriveUploadOptions) (DriveUploadReport, error) {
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
	sess, sessEnv, err := OpenSession(ctx, state, "gws-upload-")
	if err != nil {
		return DriveUploadReport{}, err
	}
	defer sess.Close()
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

func verifyUploadedReadback(verified driveFile, uploadedID, localMD5 string, localSize int64, p uploadPlan, protectCopy bool) error {
	if verified.Trashed {
		return fmt.Errorf("read-back failed: file %s is trashed", uploadedID)
	}
	if verified.MIMEType != p.finalMIME {
		return fmt.Errorf("read-back mimeType mismatch: expected %s, got %s", p.finalMIME, verified.MIMEType)
	}
	if protectCopy && !verified.CopyRequiresWriterPermission {
		return fmt.Errorf("read-back failed: copyRequiresWriterPermission not enabled for %s", uploadedID)
	}
	if p.isNative {
		return nil
	}
	if verified.MD5Checksum != localMD5 {
		return fmt.Errorf("read-back MD5 missing or mismatch for %s", uploadedID)
	}
	if parseRemoteSize(verified.Size) != localSize {
		return fmt.Errorf("read-back size missing or mismatch for %s", uploadedID)
	}
	return nil
}

func executeAndVerifyUpload(ctx context.Context, state *runctx.State, cwd string, env map[string]string, staged, targetID, localMD5 string, localSize int64, p uploadPlan, opts DriveUploadOptions) (DriveUploadReport, error) {
	fields := "id,name,mimeType,webViewLink,trashed,md5Checksum,size"
	if opts.ProtectCopy {
		fields += ",copyRequiresWriterPermission"
	}
	var meta driveFileMeta
	hasMeta := false
	if targetID == "" {
		meta.Name = p.derivedName
		meta.Parents = []string{p.folderID}
		meta.MIMEType = p.valTM
		hasMeta = true
	} else if opts.HasName {
		meta.Name = p.explicitName
		hasMeta = true
	}
	if opts.ProtectCopy {
		meta.CopyRequiresWriterPermission = true
		hasMeta = true
	}
	params := driveGetParams{SupportsAllDrives: true, Fields: fields}
	op := "create"
	if targetID != "" {
		op = "update"
		params.FileID = targetID
	}
	paramStr, err := marshalJSONString(params)
	if err != nil {
		return DriveUploadReport{}, err
	}
	cmd := []string{"drive", "files", op, "--params", paramStr}
	if hasMeta {
		metaStr, merr := marshalJSONString(meta)
		if merr != nil {
			return DriveUploadReport{}, merr
		}
		cmd = append(cmd, "--json", metaStr)
	}
	cmd = append(cmd, "--upload", filepath.Base(staged), "--upload-content-type", p.uploadMIME)
	uploaded, err := RunJSON[driveFile](ctx, state.Runner, cmd, RunOptions{Dir: cwd, Env: env, Timeout: state.Timeout})
	if err != nil {
		return DriveUploadReport{}, err
	}
	if uploaded.ID == "" {
		return DriveUploadReport{}, errors.New("drive upload response missing file id")
	}
	action := "created"
	if targetID != "" {
		action = "updated"
	}
	getParams, err := marshalJSONString(driveGetParams{FileID: uploaded.ID, SupportsAllDrives: true, Fields: fields})
	if err != nil {
		return DriveUploadReport{}, err
	}
	verified, err := RunJSON[driveFile](ctx, state.Runner, []string{"drive", "files", "get", "--params", getParams}, RunOptions{Dir: cwd, Env: env, Timeout: state.Timeout, RetryTransient: true})
	if err != nil {
		return DriveUploadReport{}, fmt.Errorf("drive file %s was %s, but read-back failed: %w", uploaded.ID, action, err)
	}
	if err := verifyUploadedReadback(verified, uploaded.ID, localMD5, localSize, p, opts.ProtectCopy); err != nil {
		return DriveUploadReport{}, fmt.Errorf("drive file %s was %s, but read-back verification failed: %w", uploaded.ID, action, err)
	}
	reportedSize := parseRemoteSize(verified.Size)
	if reportedSize < 0 && !p.isNative {
		reportedSize = localSize
	}
	if reportedSize < 0 {
		reportedSize = 0
	}
	return DriveUploadReport{
		OK:          true,
		Action:      action,
		ID:          uploaded.ID,
		Name:        verified.Name,
		MIMEType:    verified.MIMEType,
		WebViewLink: verified.WebViewLink,
		Size:        reportedSize,
		ProtectCopy: verified.CopyRequiresWriterPermission,
	}, nil
}

// RunDriveUpload executes `dot gws drive-upload`.
func RunDriveUpload(ctx context.Context, state *runctx.State, opts DriveUploadOptions) error {
	rep, err := runUpload(ctx, state, opts)
	if err != nil {
		return err
	}
	if opts.AsJSON {
		return report.WriteJSON(state.Stdout, rep)
	}
	if rep.DryRun {
		var b strings.Builder
		fmt.Fprintf(&b, "ok: true\ndry_run: true\nsource: %s\nremote_name: %s\nupload_content_type: %s\ntarget_mime: %s\n",
			rep.Source, rep.RemoteName, rep.UploadContentType, rep.TargetMIME)
		if rep.DriveFolder != nil {
			fmt.Fprintf(&b, "drive_folder: %s\n", *rep.DriveFolder)
		}
		if rep.FileID != nil {
			fmt.Fprintf(&b, "file_id: %s\n", *rep.FileID)
		}
		fmt.Fprintf(&b, "size: %d\nprotect_copy: %t\n", rep.Size, rep.ProtectCopy)
		_, err = io.WriteString(state.Stdout, b.String())
		return err
	}
	_, err = fmt.Fprintf(state.Stdout, "ok: true\naction: %s\nid: %s\nname: %s\nmimeType: %s\nwebViewLink: %s\n",
		rep.Action, rep.ID, rep.Name, rep.MIMEType, rep.WebViewLink)
	return err
}
