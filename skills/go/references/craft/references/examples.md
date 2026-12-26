# Go Craft Examples (Before / After)

## Errors and static messages (`perfsprint` + `errorlint`)

Before:

```go
if name == "" {
	return "", fmt.Errorf("greet: empty name")
}
if err != nil {
	return "", fmt.Errorf("load user: %v", err)
}
```

After:

```go
if name == "" {
	return "", errors.New("greet: empty name")
}
if err != nil {
	return "", fmt.Errorf("load user: %w", err)
}
```

## File confinement (`os.Root`)

Before:

```go
clean := filepath.Clean(filepath.Join(baseDir, userPath))
if !strings.HasPrefix(clean, baseDir) { // vulnerable to prefix & symlink escapes
	return nil, errors.New("escape")
}
return os.ReadFile(clean)
```

After:

```go
root, err := os.OpenRoot(baseDir)
if err != nil {
	return nil, fmt.Errorf("open root: %w", err)
}
defer root.Close()
return root.ReadFile(userPath)
```

## HTTP client timeouts and body close

Before:

```go
resp, err := http.Get(url) // uses http.DefaultClient with no timeout
if err != nil {
	return err
}
return json.UnmarshalRead(resp.Body, &out) // leaks body
```

After:

```go
req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
if err != nil {
	return fmt.Errorf("build request: %w", err)
}
resp, err := client.Do(req)
if err != nil {
	return fmt.Errorf("fetch %s: %w", req.URL.Host, err)
}
defer resp.Body.Close()
if resp.StatusCode < 200 || resp.StatusCode >= 300 {
	return fmt.Errorf("fetch %s: unexpected status %d", req.URL.Host, resp.StatusCode)
}
limited := &io.LimitedReader{R: resp.Body, N: maxBodyBytes + 1}
if err := json.UnmarshalRead(limited, &out); err != nil {
	return fmt.Errorf("decode %s: %w", req.URL.Host, err)
}
if limited.N == 0 {
	return fmt.Errorf("fetch %s: response body exceeds %d bytes", req.URL.Host, maxBodyBytes)
}
return nil
```

## Deterministic concurrency tests (`testing/synctest`)

Before:

```go
go worker(ctx)
time.Sleep(150 * time.Millisecond) // slow and flaky on loaded CI
```

After:

```go
synctest.Test(t, func(t *testing.T) {
	if err := WaitTick(t.Context(), 5*time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
})
```

## Closed sum types and validated constructors

Before:

```go
type Event interface{}

type StartEvent struct{}
type StopEvent struct{}

func handle(ev Event) string {
	switch ev.(type) {
	case StartEvent:
		return "start"
	}
	return "" // silently drops StopEvent
}

type Port struct{ Value int } // zero value 0 is invalid
```

After:

```go
//sumtype:decl
type Event interface{ isEvent() }

type StartEvent struct{}
type StopEvent struct{}

func (StartEvent) isEvent() {}
func (StopEvent) isEvent()  {}

func handle(ev Event) string {
	switch ev.(type) { // gochecksumtype enforces both cases
	case StartEvent:
		return "start"
	case StopEvent:
		return "stop"
	}
	return ""
}

type Port struct{ value int }

func NewPort(v int) (Port, error) {
	if v < 1 || v > 65535 {
		return Port{}, fmt.Errorf("invalid port %d", v)
	}
	return Port{value: v}, nil
}
```
