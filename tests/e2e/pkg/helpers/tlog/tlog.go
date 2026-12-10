package tlog

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

var starts sync.Map

// Prefix returns the time elapsed since the first log of t. Parallel subtests log right
// after t.Parallel() releases them, so this approximates the time since the subtest started running.
func Prefix(t testing.TB) string {
	v, loaded := starts.LoadOrStore(t, time.Now())
	if !loaded {
		t.Cleanup(func() { starts.Delete(t) })
	}
	return fmt.Sprintf("[+%6.1fs]", time.Since(v.(time.Time)).Seconds())
}

func Log(t testing.TB, args ...any) {
	t.Helper()
	t.Log(append([]any{Prefix(t)}, args...)...)
}

func Logf(t testing.TB, format string, args ...any) {
	t.Helper()
	t.Logf("%s "+format, append([]any{Prefix(t)}, args...)...)
}
