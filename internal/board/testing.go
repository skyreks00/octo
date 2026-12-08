package board

import (
	"testing"
	"time"
)

// SetPollUnitForTest accélère le device flow le temps d'un test.
func SetPollUnitForTest(t testing.TB, d time.Duration) {
	old := pollUnit
	pollUnit = d
	t.Cleanup(func() { pollUnit = old })
}
