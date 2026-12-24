package errs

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

// CodedError attaches a stable snake_case error_code and optional recovery hint.
type CodedError struct {
	Code    string
	Message string
	Hint    string
	Err     error
}

// NewCoded constructs a CodedError.
func NewCoded(code, msg, hint string) *CodedError {
	return &CodedError{Code: code, Message: msg, Hint: hint}
}

// NewNotFound constructs a CodedError with error_code "not_found".
func NewNotFound(msg, hint string) *CodedError {
	return NewCoded("not_found", msg, hint)
}

// NewAuthRequired constructs a CodedError with error_code "auth_required".
func NewAuthRequired(msg, hint string) *CodedError {
	return NewCoded("auth_required", msg, hint)
}

// NewConflict constructs a CodedError with error_code "conflict".
func NewConflict(msg, hint string) *CodedError {
	return NewCoded("conflict", msg, hint)
}

// Error returns the error message.
func (e *CodedError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Code
}

// Unwrap returns the wrapped error, if any.
func (e *CodedError) Unwrap() error { return e.Err }

// SilentExitError carries an exit code without printing an extra error line.
type SilentExitError struct {
	Code int
}

// Error returns an empty message since callers already emitted their report.
func (e *SilentExitError) Error() string { return "" }

// ExitCode returns the requested process exit code.
func (e *SilentExitError) ExitCode() int { return e.Code }
