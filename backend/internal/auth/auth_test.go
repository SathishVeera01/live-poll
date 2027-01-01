package auth

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPasswordBounds(t *testing.T) {
	for _, n := range []int{7, 8, 128, 129} {
		c := credentials{"  Ada@Example.com ", strings.Repeat("é", n)}
		if validate(&c) != (n >= 8 && n <= 128) || c.Email != "ada@example.com" {
			t.Fatal(n)
		}
	}
	c := credentials{"broken", "testpassword"}
	if validate(&c) {
		t.Fatal("malformed email accepted")
	}
}
func TestOrigin(t *testing.T) {
	const good = "http://127.0.0.1:5173"
	r := httptest.NewRequest("POST", "/api/auth/login", nil)
	if allowedOrigin(r, good) {
		t.Fatal("missing origin and referer")
	}
	r.Header.Set("Referer", good+"/login")
	if !allowedOrigin(r, good) {
		t.Fatal("valid referer")
	}
	r.Header.Set("Origin", "https://unrelated.example")
	if allowedOrigin(r, good) {
		t.Fatal("unexpected origin")
	}
}
func TestFallbackExpiry(t *testing.T) {
	var l limiter
	now := time.Now()
	for i := 0; i < attempts; i++ {
		if l.fallback("local", now) != 0 {
			t.Fatal("early block")
		}
	}
	if l.fallback("local", now) != 300 || l.fallback("other", now) != 0 || l.fallback("local", now.Add(window)) != 0 {
		t.Fatal("limit or expiry")
	}
}

func TestIdleTimeout(t *testing.T) {
	for _, tc := range []struct {
		input    string
		expected time.Duration
	}{
		{"1", time.Minute}, {"30", 30 * time.Minute}, {"", 0}, {"-1", 0}, {"0", 0}, {"1.5", 0}, {"10081", 0},
	} {
		t.Setenv("SESSION_IDLE_MINUTES", tc.input)
		got, err := idleTimeout()
		if got != tc.expected || (err != nil) != (tc.expected == 0) {
			t.Fatal(tc.input, got, err)
		}
	}
}
func TestDeadline(t *testing.T) {
	now := time.Now()
	s := session{Last: now, Minutes: 30, Absolute: now.Add(lifetime)}
	if !s.deadline().Equal(now.Add(30 * time.Minute)) {
		t.Fatal("idle deadline")
	}
	s.Last = s.Absolute.Add(-time.Minute)
	if !s.deadline().Equal(s.Absolute) {
		t.Fatal("absolute limit extended")
	}
}
