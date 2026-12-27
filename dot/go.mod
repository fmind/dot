module github.com/fmind/dot/dot

go 1.27

ignore dist

ignore claims

require (
	github.com/fmind/go-claims v0.6.0
	github.com/google/go-cmp v0.7.0
	github.com/pelletier/go-toml/v2 v2.4.3
	github.com/tailscale/hujson v0.0.0-20261214173757-8cf2fc3ee7af
	github.com/urfave/cli/v3 v3.17.0
	go.yaml.in/yaml/v4 v4.0.0
	golang.org/x/net v0.65.0
	golang.org/x/sync v0.25.0
	golang.org/x/sys v0.51.0
	golang.org/x/term v0.49.0
	golang.org/x/text v0.45.0
)

tool github.com/fmind/go-claims/cmd/go-claims
