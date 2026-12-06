package store

import (
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	rl := newRateLimiter()
	for i := 0; i < 3; i++ {
		if !rl.allow("a", 3, time.Minute) {
			t.Fatalf("request %d should be allowed", i)
		}
	}
	if rl.allow("a", 3, time.Minute) {
		t.Fatal("4th request should be blocked")
	}
}
