//go:build integration

package auth

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/guvi-live-poll/backend/internal/storage"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Use a new database and an isolated counter, even if application settings are present.
func TestCreatorLifecycle(t *testing.T) {
	t.Setenv("SESSION_IDLE_MINUTES", "1")
	id := bson.NewObjectID().Hex()
	t.Setenv("MONGODB_DATABASE", "guvi_test_"+id)
	t.Setenv("MONGODB_URI", "mongodb://127.0.0.1:27017")
	t.Setenv("REDIS_URL", "redis://127.0.0.1:6379/0")
	s, err := storage.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	if err = s.EnsureIndexes(ctx); err != nil {
		t.Fatal(err)
	}
	defer s.DB.Drop(ctx)
	ip := "2001:db8:" + id[12:16] + ":" + id[16:20] + "::" + id[20:24]
	key := "guvi:auth:" + net.ParseIP(ip).String()
	defer s.Redis.Del(ctx, key)
	r := gin.New()
	r.SetTrustedProxies(nil)
	const origin = "http://127.0.0.1:5173"
	if err := Register(ctx, r, s, origin, func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	call := func(path string, expected int, body string) {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, "/api/"+path, strings.NewReader(body))
		req.RemoteAddr = "[" + ip + "]:1234"
		req.Header.Set("X-Poll-Request", "1")
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if path == "me/dashboard?session=1" && (!strings.Contains(w.Body.String(), "Expired") || strings.Contains(w.Body.String(), "session")) {
			t.Fatal("invalid account received session metadata")
		}
		if w.Code != expected || strings.Contains(w.Body.String(), "argon2") {
			t.Fatalf("%s returned %d, expected %d", path, w.Code, expected)
		}
		if cs := w.Result().Cookies(); len(cs) > 0 {
			cookie = cs[0]
		}
	}
	input := func(n int) string {
		return fmt.Sprintf(`{"email":"test@example.com","password":"%s"}`, strings.Repeat("e", n))
	}
	call("creator", 401, "")
	call("auth/signup", 422, input(7))
	call("auth/signup", 422, input(129))
	call("auth/signup", 201, input(8))
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("cookie flags")
	}
	first := cookie
	call("creator", 200, "")
	call("auth/signup", 409, input(8))
	call("auth/login", 401, input(9))
	call("auth/login", 200, input(8))
	second := cookie
	if first.Value == second.Value {
		t.Fatal("session was not rotated")
	}
	cookie = first
	call("creator", 401, "")
	cookie = second
	sessions := s.DB.Collection("sessions")
	match := bson.M{"_id": digest(second.Value)}
	read := func() session {
		var row session
		if err := sessions.FindOne(ctx, match).Decode(&row); err != nil {
			t.Fatal(err)
		}
		return row
	}
	change := func(update bson.M) {
		if result, e := sessions.UpdateOne(ctx, match, update); e != nil || result.MatchedCount != 1 {
			t.Fatal("test setup failed", e)
		}
	}
	before := read()
	// The real auth middleware must bootstrap My Polls without another request.
	func() {
		server := httptest.NewServer(r)
		defer server.Close()
		req, err := http.NewRequest("GET", server.URL+"/api/me/dashboard?session=1", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(second)
		client := &http.Client{Timeout: 5 * time.Second}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		line, err := bufio.NewReader(res.Body).ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		var msg struct {
			Session struct {
				User                     struct{ ID string }
				IdleMinutes, RemainingMs int64
			}
		}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &msg); err != nil {
			t.Fatal(err)
		}
		got := msg.Session
		if got.User.ID != before.UserID.Hex() || got.IdleMinutes != 1 || got.RemainingMs <= 0 || got.RemainingMs > 60000 {
			t.Fatal("missing or invalid dashboard session")
		}
		if strings.Contains(line, "@") || strings.Contains(line, "argon2") || strings.Contains(line, second.Value) || !before.Last.Equal(read().Last) {
			t.Fatal("dashboard must omit credentials and leave activity unchanged")
		}
	}()
	if before.Minutes != 1 || before.Last.IsZero() {
		t.Fatal("missing session fields")
	}
	call("auth/me", 200, "")
	call("creator", 200, "")
	if !read().Last.Equal(before.Last) {
		t.Fatal("passive reads changed lastActivityAt")
	}
	change(bson.M{"$set": bson.M{"lastActivityAt": time.Now().Add(-30 * time.Second)}})
	stale := read()
	call("auth/activity", 400, `{"ageMs":-1}`)
	call("auth/activity", 400, `{"ageMs":300001}`)
	call("auth/activity", 200, `{"ageMs":10000}`)
	batched := read()
	if !batched.Last.After(stale.Last) || time.Since(batched.Last) < 9*time.Second || !batched.Absolute.Equal(before.Absolute) {
		t.Fatal("batch must record the interaction time")
	}
	call("auth/activity", 200, `{"ageMs":20000}`)
	if !read().Last.Equal(batched.Last) {
		t.Fatal("older tab moved the timestamp backwards")
	}
	call("auth/activity", 200, "{}")
	after := read()
	if !after.Last.After(stale.Last) || !after.Absolute.Equal(before.Absolute) {
		t.Fatal("invalid refresh")
	}
	change(bson.M{"$set": bson.M{"lastActivityAt": time.Now().Add(-61 * time.Second)}})
	expired := read()
	call("auth/me", 200, "")
	call("creator", 401, "")
	call("auth/activity", 401, "{}")
	if !read().Last.Equal(expired.Last) {
		t.Fatal("revived idle session")
	}
	change(bson.M{"$unset": bson.M{"lastActivityAt": "", "idleMinutes": ""}})
	call("creator", 401, "")
	call("auth/activity", 401, "{}")
	change(bson.M{"$set": bson.M{"lastActivityAt": time.Now(), "idleMinutes": 1}})
	result, err := s.DB.Collection("sessions").UpdateOne(ctx, bson.M{"_id": digest(second.Value)}, bson.M{"$set": bson.M{"expiresAt": time.Now().Add(-time.Second)}})
	if err != nil || result.MatchedCount != 1 {
		t.Fatal("missing session digest")
	}
	call("auth/activity", 401, "{}")
	call("creator", 401, "")
	call("auth/login", 200, input(8))
	active := cookie
	call("auth/logout", 204, "{}")
	cookie = active
	call("creator", 401, "")
	for i := 0; i < 3; i++ {
		call("auth/login", 401, input(9))
	}
	call("auth/login", 429, input(8))
	if s.Redis.TTL(ctx, key).Val() <= 0 {
		t.Fatal("counter missing expiry")
	}
	if err := s.Redis.PExpire(ctx, key, 50*time.Millisecond).Err(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	call("auth/login", 200, input(8))
	// A still-valid session must stop working if its account disappears.
	if _, err := s.DB.Collection("users").DeleteOne(ctx, bson.M{"_id": before.UserID}); err != nil {
		t.Fatal(err)
	}
	call("creator", 401, "")
	call("me/dashboard?session=1", 200, "")
}
