package skills_test

import (
	"os"
	"testing"
)

var sharedTrivyCache string

func TestMain(m *testing.M) {
	if dir, err := os.MkdirTemp("", "dot-trivy-cache-*"); err == nil {
		sharedTrivyCache = dir
		defer func() { _ = os.RemoveAll(dir) }()
	}
	m.Run()
}
