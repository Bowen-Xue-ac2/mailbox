package config

import (
	"testing"

	"github.com/floatpane/matcha/internal/testhome"
)

// Windows resolves the home directory via USERPROFILE even when a test sets HOME.
func TestMain(m *testing.M) {
	testhome.Main(m)
}