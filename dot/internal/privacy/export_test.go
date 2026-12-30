package privacy

import "os"

// WorkstationTokens exposes loadWorkstationPolicy with env fallback for tests.
func WorkstationTokens(home string, includeHostname bool, configPath string) ([]string, error) {
	tokens, _, err := loadWorkstationPolicy(home, includeHostname, configPath, true, os.Getenv)
	return tokens, err
}
