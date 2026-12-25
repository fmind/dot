package privacy

// WorkstationTokens exposes loadWorkstationTokens with env fallback for tests.
func WorkstationTokens(home string, includeHostname bool, configPath string) ([]string, error) {
	return loadWorkstationTokens(home, includeHostname, configPath, true)
}
