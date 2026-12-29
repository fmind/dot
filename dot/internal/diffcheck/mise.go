package diffcheck

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type miseGateConfig struct {
	Settings struct {
		Locked                    *bool    `toml:"locked"`
		LockedRequireChecksum     *bool    `toml:"locked_require_checksum"`
		MinimumReleaseAge         any      `toml:"minimum_release_age"`
		MinimumReleaseAgeExcludes []string `toml:"minimum_release_age_excludes"`
		TrustPolicyExcludes       []string `toml:"trust_policy_excludes"`
		DisableBackends           []string `toml:"disable_backends"`
	} `toml:"settings"`
	ToolConfig struct {
		Locked *bool `toml:"locked"`
	} `toml:"tool_config"`
}

func parseMiseGateTOML(data []byte) (miseGateConfig, error) {
	var cfg miseGateConfig
	if len(data) == 0 {
		return cfg, nil
	}
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// parseReleaseAgeSeconds converts mise minimum_release_age strings or integer minutes to seconds.
func parseReleaseAgeSeconds(v any) (secs int64, set, ok bool) {
	if v == nil {
		return 0, false, true
	}
	switch x := v.(type) {
	case int64:
		if x < 0 || x > math.MaxInt64/60 {
			return 0, true, false
		}
		return x * 60, true, true
	case uint64:
		if x > math.MaxInt64/60 {
			return 0, true, false
		}
		return int64(x) * 60, true, true
	case string:
		return parseDurationStringSeconds(strings.TrimSpace(x))
	default:
		return 0, true, false
	}
}

func mulSeconds(n, mult int64) (secs int64, set, ok bool) {
	if n < 0 || n > math.MaxInt64/mult {
		return 0, true, false
	}
	return n * mult, true, true
}

func parseDurationStringSeconds(s string) (secs int64, set, ok bool) {
	if s == "" {
		return 0, true, false
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return mulSeconds(n, 60)
	}
	unit := s[len(s)-1]
	numStr := s[:len(s)-1]
	n, err := strconv.ParseInt(numStr, 10, 64)
	if err != nil || n < 0 {
		return 0, true, false
	}
	switch unit {
	case 's':
		return n, true, true
	case 'm':
		return mulSeconds(n, 60)
	case 'h':
		return mulSeconds(n, 3600)
	case 'd':
		return mulSeconds(n, 86400)
	case 'w':
		return mulSeconds(n, 604800)
	default:
		return 0, true, false
	}
}

func checkMiseBoolLocks(base, cur miseGateConfig, add func(string)) {
	if cur.ToolConfig.Locked != nil && !*cur.ToolConfig.Locked {
		add("tool_config.locked set to false")
	} else if cur.Settings.Locked != nil && !*cur.Settings.Locked {
		add("settings.locked set to false")
	} else {
		baseLocked := boolVal(base.ToolConfig.Locked, false) || boolVal(base.Settings.Locked, false)
		curLocked := boolVal(cur.ToolConfig.Locked, false) || boolVal(cur.Settings.Locked, false)
		if baseLocked && !curLocked {
			add("removed locked = true")
		}
	}
	if cur.Settings.LockedRequireChecksum != nil && !*cur.Settings.LockedRequireChecksum {
		add("settings.locked_require_checksum set to false")
	} else if boolVal(base.Settings.LockedRequireChecksum, false) && !boolVal(cur.Settings.LockedRequireChecksum, false) {
		add("removed locked_require_checksum = true")
	}
}

func checkMiseReleaseAge(base, cur miseGateConfig, add func(string)) {
	baseSecs, baseSet, baseOK := parseReleaseAgeSeconds(base.Settings.MinimumReleaseAge)
	curSecs, curSet, curOK := parseReleaseAgeSeconds(cur.Settings.MinimumReleaseAge)
	if curSet && !curOK {
		add(fmt.Sprintf("invalid settings.minimum_release_age: %v", cur.Settings.MinimumReleaseAge))
		return
	}
	if curSet && curSecs == 0 {
		add(fmt.Sprintf("settings.minimum_release_age set to %v", cur.Settings.MinimumReleaseAge))
		return
	}
	if baseSet && baseOK && baseSecs > 0 {
		if !curSet {
			add("removed settings.minimum_release_age")
			return
		}
		if curSecs < baseSecs {
			add(fmt.Sprintf("settings.minimum_release_age shortened (%v -> %v)", base.Settings.MinimumReleaseAge, cur.Settings.MinimumReleaseAge))
		}
	}
}

// CompareMiseTOML structurally compares base and current mise configs for supply-chain gate weakening.
func CompareMiseTOML(path string, baseBytes, curBytes []byte) []Finding {
	cur, err := parseMiseGateTOML(curBytes)
	if err != nil {
		return []Finding{{Path: path, Kind: "gate_weakening", Detail: "invalid TOML: " + err.Error()}}
	}
	base, err := parseMiseGateTOML(baseBytes)
	if err != nil {
		return []Finding{{Path: path, Kind: "gate_weakening", Detail: "invalid base TOML: " + err.Error()}}
	}
	var out []Finding
	add := func(detail string) {
		out = append(out, Finding{Path: path, Kind: "gate_weakening", Detail: detail})
	}
	checkMiseBoolLocks(base, cur, add)
	checkMiseReleaseAge(base, cur, add)
	compareAddedStrings("settings.minimum_release_age_excludes", base.Settings.MinimumReleaseAgeExcludes, cur.Settings.MinimumReleaseAgeExcludes, add)
	compareAddedStrings("settings.trust_policy_excludes", base.Settings.TrustPolicyExcludes, cur.Settings.TrustPolicyExcludes, add)
	for _, b := range base.Settings.DisableBackends {
		if !slices.Contains(cur.Settings.DisableBackends, b) {
			add("removed settings.disable_backends: " + b)
		}
	}
	return out
}
