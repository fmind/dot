package errs

import "errors"

// Stable machine-readable error codes emitted on stderr/JSON failures.
const (
	CodeUsage       = "usage_error"
	CodeConfig      = "config_error"
	CodeMissingTool = "missing_tool"
	CodeTimeout     = "timeout"
	CodeAuth        = "auth_error"
	CodePermission  = "permission_error"
	CodeNotGit      = "not_git_work_tree"
	CodeRuntime     = "runtime_error"
)

// DotError represents a redacted user-facing failure carrying a machine error_code.
type DotError struct {
	Code    string
	Message string
	Err     error
}

// New constructs a DotError with the given code and safe message.
func New(code, msg string) *DotError {
	return &DotError{Code: code, Message: msg}
}

// Wrap constructs a DotError preserving an underlying error for errors.Is/AsType.
func Wrap(code, msg string, err error) *DotError {
	return &DotError{Code: code, Message: msg, Err: err}
}

// Error returns the redacted user-facing message.
func (e *DotError) Error() string { return e.Message }

// Unwrap exposes the wrapped error.
func (e *DotError) Unwrap() error { return e.Err }

// UsageError marks invalid CLI arguments or flag combinations (exit code 2).
type UsageError struct {
	Message string
}

// NewUsage constructs a UsageError.
func NewUsage(msg string) *UsageError {
	return &UsageError{Message: msg}
}

// Error returns the usage error text.
func (e *UsageError) Error() string { return e.Message }

// TimeoutError marks a subprocess that exceeded its deadline and was terminated.
type TimeoutError struct {
	Command string
}

// Error returns a concise timeout diagnostic naming the executable.
func (e *TimeoutError) Error() string { return "command timed out: " + e.Command }

// NotGitWorkTreeError marks a path outside any Git working tree.
type NotGitWorkTreeError struct {
	Path string
}

// Error returns a concise diagnostic naming the path.
func (e *NotGitWorkTreeError) Error() string {
	return e.Path + " is not inside a git work tree"
}

// SilentExitError carries an exit code without printing an extra error line.
type SilentExitError struct {
	Code int
}

// Error returns an empty message since callers already emitted their report.
func (e *SilentExitError) Error() string { return "" }

// ExitCode returns the requested process exit code.
func (e *SilentExitError) ExitCode() int { return e.Code }

// CodeOf resolves the stable error_code for any error value.
func CodeOf(err error) string {
	if err == nil {
		return ""
	}
	if _, ok := errors.AsType[*UsageError](err); ok {
		return CodeUsage
	}
	if _, ok := errors.AsType[*TimeoutError](err); ok {
		return CodeTimeout
	}
	if _, ok := errors.AsType[*NotGitWorkTreeError](err); ok {
		return CodeNotGit
	}
	if de, ok := errors.AsType[*DotError](err); ok && de.Code != "" {
		return de.Code
	}
	return CodeRuntime
}
