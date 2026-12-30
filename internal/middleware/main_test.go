package middleware

import (
	"testing"

	"github.com/XYZ1024-alt/Sparrow/internal/testenv"
)

// The tests run in a home of their own, never the user's real files.
func TestMain(m *testing.M) { testenv.Main(m) }
