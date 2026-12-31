package privacy

import "github.com/fmind/dot/dot/internal/config"

// WorkstationTokens loads dot.yaml (or defaults) and returns resolved privacy tokens for tests.
func WorkstationTokens(home string, includeHostname bool, configPath string) ([]string, error) {
	res, err := config.LoadInHome(configPath, home)
	if err != nil {
		return nil, err
	}
	tokens, _, err := loadWorkstationPolicy(home, includeHostname, res.Config)
	return tokens, err
}
