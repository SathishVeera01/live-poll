//go:build integration

package polls_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/guvi-live-poll/backend/internal/auth"
	"example.com/guvi-live-poll/backend/internal/storage"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestPollOwnership(t *testing.T) {
	id := bson.NewObjectID().Hex()
	t.Setenv("MONGODB_DATABASE", "guvi_poll_test_"+id)
	t.Setenv("MONGODB_URI", "mongodb://127.0.0.1:27017")
	t.Setenv("REDIS_URL", "redis://127.0.0.1:6379/0")
	s, err := storage.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if err = s.EnsureIndexes(ctx); err != nil {
		t.Fatal(err)
	}
	defer s.DB.Drop(ctx)
	ip := "2001:db8:" + id[12:16] + ":" + id[16:20] + "::" + id[20:24]
	defer s.Redis.Del(ctx, "guvi:auth:"+ip)
	r := gin.New()
	r.SetTrustedProxies(nil)
	const origin = "http://127.0.0.1:5173"
	if err := auth.Register(ctx, r, s, origin, func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	run := func(path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		method := "GET"
		if body != "" {
			method = "POST"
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
		return w
	}
	type response struct {
		Poll struct {
			ID, State      string
			Version, Total int
			Options        []struct{ Count int }
		}
		MyChoice, Revision string
		IsOwner            bool
		Polls              []struct{ ID string }
		NextCursor         string
	}
	check := func(w *httptest.ResponseRecorder, want int) response {
		t.Helper()
		if w.Code != want {
			t.Fatalf("want %d, got %d %s", want, w.Code, w.Body.String())
		}
		var out response
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	signup := func(name string) *http.Cookie {
		w := run("auth/signup", fmt.Sprintf(`{"email":"%s@example.com","password":"test-only-password"}`, name), nil)
		check(w, 201)
		return w.Result().Cookies()[0]
	}
	a, b := signup("alice"), signup("bob")
	const body = `{"question":"When?","options":["Today","Tomorrow"]}`
	check(run("polls", body, nil), 401)
	check(run("me/polls", "", nil), 401)
	check(run("polls", `{"question":"Q","options":["A","a "]}`, a), 422)
	check(run("polls", `{"question":"Q","options":["A","B"],"ownerId":"x"}`, a), 400)
	poll := check(run("polls", body, a), 201)
	if !poll.IsOwner || poll.Poll.State != "open" || poll.Poll.Version != 0 {
		t.Fatal("invalid creation")
	}
	path := "polls/" + poll.Poll.ID
	w := run(path, "", nil)
	if check(w, 200).IsOwner || strings.Contains(w.Body.String(), "ownerId") || strings.Contains(w.Body.String(), "voters") || strings.Contains(w.Body.String(), "@") {
		t.Fatal("private field leaked")
	}
	if check(run(path, "", b), 200).IsOwner || len(check(run("me/polls", "", b), 200).Polls) != 0 {
		t.Fatal("wrong owner")
	}
	check(run(path+"/close", "{}", nil), 401)
	check(run(path+"/close", "{}", b), 403)
	if check(run(path, "", a), 200).Poll.State != "open" {
		t.Fatal("changed without permission")
	}
	done := make(chan *httptest.ResponseRecorder, 2)
	for i := 0; i < 2; i++ {
		go func() { done <- run(path+"/close", "{}", a) }()
	}
	for i := 0; i < 2; i++ {
		if check(<-done, 200).Poll.Version != 1 {
			t.Fatal("closure not idempotent")
		}
	}
	if check(run(path, "", nil), 200).Poll.State != "closed" {
		t.Fatal("final state missing")
	}
	for i := 0; i < 20; i++ {
		check(run("polls", body, a), 201)
	}
	first := check(run("me/polls", "", a), 200)
	if len(first.Polls) != 20 || first.NextCursor == "" {
		t.Fatal("first page")
	}
	more := "me/polls?cursor=" + first.NextCursor
	check(run(more, "", b), 400)
	last := check(run(more, "", a), 200)
	if len(last.Polls) != 1 || last.NextCursor != "" {
		t.Fatal("last page")
	}
	for _, item := range first.Polls {
		if item.ID == last.Polls[0].ID {
			t.Fatal("overlapping pages")
		}
	}
	t.Run("Voting", func(t *testing.T) {
		const yes = `{"optionId":"A"}`
		const no = `{"optionId":"B"}`
		create := func() string { return "polls/" + check(run("polls", body, a), 201).Poll.ID }
		path := create()
		cookies := make([]*http.Cookie, 101)
		for i := range cookies {
			w := run(path, "", nil)
			check(w, 200)
			cookies[i] = w.Result().Cookies()[0]
			if !cookies[i].HttpOnly || cookies[i].Name != "poll_voter" {
				t.Fatal("cookie flags")
			}
		}
		vote := func(i int) *httptest.ResponseRecorder { return run(path+"/votes", yes, cookies[i]) }
		check(run(path+"/votes", yes, nil), 400)
		bad := *cookies[0]
		bad.Value = "bad." + bad.Value
		check(run(path+"/votes", yes, &bad), 400)
		check(run(path+"/votes", `{"optionId":"J"}`, cookies[0]), 422)
		check(run(path+"/votes", `{"optionId":"A","count":123}`, cookies[0]), 400)
		// Launch all requests together, then wait for every response.
		race := func(n int, fn func(int) *httptest.ResponseRecorder) map[int]int {
			barrier := make(chan struct{})
			replies := make(chan *httptest.ResponseRecorder, n)
			for i := 0; i < n; i++ {
				go func() { <-barrier; replies <- fn(i) }()
			}
			close(barrier)
			codes := map[int]int{}
			for range n {
				w := <-replies
				codes[w.Code]++
				if w.Code >= 500 {
					t.Errorf("server error %s", w.Body.String())
				}
			}
			return codes
		}
		verify := func(total, version int, state string) {
			w := run(path, "", cookies[0])
			out := check(w, 200)
			p := out.Poll
			if p.Total != total || p.Version != version || p.State != state || len(p.Options) != 2 || p.Options[0].Count != total || p.Options[1].Count != 0 || strings.Contains(w.Body.String(), "voterKey") {
				t.Fatalf("bad snapshot %s", w.Body.String())
			}
			var doc struct{ Voters bson.A }
			if err := s.DB.Collection("polls").FindOne(ctx, bson.M{"_id": p.ID}).Decode(&doc); err != nil || len(doc.Voters) != total {
				t.Fatalf("ballots %d err %v", len(doc.Voters), err)
			}
		}
		if codes := race(100, vote); codes[201] != 100 {
			t.Fatal(codes)
		}
		verify(100, 100, "open")
		if check(run(path, "", cookies[0]), 200).MyChoice != "A" || check(run(path, "", cookies[100]), 200).MyChoice != "" {
			t.Fatal("wrong private receipt")
		}
		path = create()
		if codes := race(20, func(int) *httptest.ResponseRecorder { return vote(0) }); codes[201] != 1 || codes[200] != 19 {
			t.Fatal(codes)
		}
		check(run(path+"/votes", no, cookies[0]), 409)
		verify(1, 1, "open")
		check(run(path+"/close", "{}", a), 200)
		check(vote(0), 200)
		check(vote(1), 409)
		verify(1, 2, "closed")
		path = create()
		records := bson.A{}
		for i := 0; i < 999; i++ {
			records = append(records, bson.M{"voterKey": fmt.Sprint(i), "optionId": "A"})
		}
		_, err := s.DB.Collection("polls").UpdateOne(ctx, bson.M{"_id": strings.TrimPrefix(path, "polls/")}, bson.M{"$set": bson.M{"voters": records, "options.0.count": 999, "version": 999}})
		if err != nil {
			t.Fatal(err)
		}
		if codes := race(10, vote); codes[201] != 1 || codes[409] != 9 {
			t.Fatal(codes)
		}
		verify(1000, 1000, "full")
		// The last remaining place was taken by one of cookies 0..9.
		var winner *http.Cookie
		for _, cookie := range cookies[:10] {
			if check(run(path, "", cookie), 200).MyChoice == "A" {
				winner = cookie
				break
			}
		}
		if winner == nil {
			t.Fatal("no winning ballot")
		}
		editBody := func(prev, revision, next string) string {
			return fmt.Sprintf(`{"previous":"%s","revision":"%s","optionId":"%s"}`, prev, revision, next)
		}
		read := func(cookie *http.Cookie) response { return check(run(path, "", cookie), 200) }
		change := func(payload string, cookie *http.Cookie) *httptest.ResponseRecorder {
			return run(path+"/votes/change", payload, cookie)
		}
		withdraw := func(payload string, cookie *http.Cookie) *httptest.ResponseRecorder {
			return run(path+"/votes/withdraw", payload, cookie)
		}
		rev := read(winner).Revision
		move := editBody("A", rev, "B")
		check(change(move, nil), 400)
		check(change(move, cookies[100]), 409)
		check(change(editBody("A", rev, "J"), winner), 422)
		if codes := race(10, func(int) *httptest.ResponseRecorder { return change(move, winner) }); codes[200] != 1 || codes[409] != 9 {
			t.Fatal(codes)
		}
		out := read(winner)
		if out.Poll.Total != 1000 || out.Poll.Options[0].Count != 999 || out.Poll.Options[1].Count != 1 || out.MyChoice != "B" || out.Poll.State != "full" || out.Poll.Version != 1001 {
			t.Fatal("change broke totals")
		}
		remove := editBody("B", out.Revision, "")
		if codes := race(10, func(int) *httptest.ResponseRecorder { return withdraw(remove, winner) }); codes[200] != 1 || codes[409] != 9 {
			t.Fatal(codes)
		}
		verify(999, 1002, "open")
		check(run(path+"/votes", yes, winner), 201)
		check(change(move, winner), 409)
		verify(1000, 1003, "full")
		check(run(path+"/close", "{}", a), 200)
		verify(1000, 1004, "closed")
		rev = read(winner).Revision
		check(withdraw(editBody("A", rev, ""), winner), 409)
		check(change(editBody("A", rev, "B"), winner), 409)
		verify(1000, 1004, "closed")
		// Competing change and withdrawal against a legacy M5 ballot.
		path = create()
		check(vote(0), 201)
		_, err = s.DB.Collection("polls").UpdateOne(ctx, bson.M{"_id": strings.TrimPrefix(path, "polls/")}, bson.M{"$unset": bson.M{"voters.0.revision": ""}})
		if err != nil {
			t.Fatal(err)
		}
		if read(cookies[0]).Revision != "legacy" {
			t.Fatal("legacy receipt missing")
		}
		edits := race(2, func(i int) *httptest.ResponseRecorder {
			if i == 0 {
				return change(editBody("A", "legacy", "B"), cookies[0])
			}
			return withdraw(editBody("A", "legacy", ""), cookies[0])
		})
		if edits[200] != 1 || edits[409] != 1 || read(cookies[0]).Poll.Version != 2 {
			t.Fatal(edits)
		}
		path = create()
		check(vote(0), 201)
		rev = read(cookies[0]).Revision
		edits = race(2, func(i int) *httptest.ResponseRecorder {
			if i == 0 {
				return run(path+"/close", "{}", a)
			}
			return withdraw(editBody("A", rev, ""), cookies[0])
		})
		verify(edits[409], 2+edits[200]-1, "closed")
		path = create()
		codes := race(21, func(i int) *httptest.ResponseRecorder {
			if i == 10 {
				return run(path+"/close", "{}", a)
			}
			return vote(i)
		})
		if codes[200] != 1 || codes[409]+codes[201] != 20 {
			t.Fatal(codes)
		}
		verify(codes[201], codes[201]+1, "closed")
		check(vote(100), 409)
	})
	t.Run("LiveStream", func(t *testing.T) {
		path := "polls/" + check(run("polls", body, a), 201).Poll.ID
		guest := run(path, "", nil).Result().Cookies()[0]
		server := httptest.NewServer(r)
		defer server.Close()
		client := &http.Client{Timeout: 12 * time.Second}
		res, err := client.Get(server.URL + "/api/" + path + "/events")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatal(res.Status)
		}
		scan := bufio.NewScanner(res.Body)
		expect := func(status string, version, total int) {
			t.Helper()
			for scan.Scan() {
				line := scan.Text()
				if !strings.HasPrefix(line, "data: ") {
					continue
				}
				for _, private := range []string{"voterKey", "ownerId", "myChoice", "isOwner", "revision", "voters", "shareUrl"} {
					if strings.Contains(line, private) {
						t.Fatalf("private field on SSE: %s", private)
					}
				}
				var event struct {
					Status string
					Poll   *struct{ Version, Total int }
				}
				if err := json.Unmarshal([]byte(line[6:]), &event); err != nil {
					t.Fatal(err)
				}
				if event.Status == status && event.Poll != nil && event.Poll.Version == version && event.Poll.Total == total {
					return
				}
			}
			t.Fatalf("stream ended waiting for %s v%d: %v", status, version, scan.Err())
		}
		// Test deadline is shorter than the 15s fallback. Redis must deliver.
		expect("Live", 0, 0)
		receipt := check(run(path+"/votes", `{"optionId":"A"}`, guest), 201)
		expect("Live", 1, 1)
		receipt = check(run(path+"/votes/change", fmt.Sprintf(`{"optionId":"B","previous":"A","revision":"%s"}`, receipt.Revision), guest), 200)
		expect("Live", 2, 1)
		check(run(path+"/votes/withdraw", fmt.Sprintf(`{"previous":"B","revision":"%s"}`, receipt.Revision), guest), 200)
		expect("Live", 3, 0)
		check(run(path+"/close", "{}", a), 200)
		expect("Closed", 4, 0)
	})
	t.Run("TwoLiveViewers100Voters", func(t *testing.T) {
		path := "polls/" + check(run("polls", `{"question":"Choose","options":["First","Second","Third"]}`, a), 201).Poll.ID
		server := httptest.NewServer(r)
		defer server.Close()
		client := http.Client{Timeout: 14 * time.Second}
		next := func(scan *bufio.Scanner, count int) response {
			t.Helper()
			for scan.Scan() {
				line := scan.Text()
				if !strings.HasPrefix(line, "data: ") {
					continue
				}
				var event struct {
					response
					Status string
				}
				if err := json.Unmarshal([]byte(line[6:]), &event); err != nil {
					t.Fatal(err)
				}
				if event.Status == "Live" && len(event.Poll.Options) == 3 && event.Poll.Total == count {
					return event.response
				}
			}
			t.Fatalf("stream ended before %d: %v", count, scan.Err())
			return response{}
		}
		var viewers []*bufio.Scanner
		for range 2 {
			res, err := client.Get(server.URL + "/api/" + path + "/events")
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			scan := bufio.NewScanner(res.Body)
			next(scan, 0)
			viewers = append(viewers, scan)
		}
		start := make(chan struct{})
		replies := make(chan int, 100)
		for i := range 100 {
			cookie := run(path, "", nil).Result().Cookies()[0]
			choice := "A"
			if i >= 80 {
				choice = "C"
			} else if i >= 50 {
				choice = "B"
			}
			go func() { <-start; replies <- run(path+"/votes", fmt.Sprintf(`{"optionId":"%s"}`, choice), cookie).Code }()
		}
		begin := time.Now()
		close(start)
		for range 100 {
			if code := <-replies; code != 201 {
				t.Errorf("expected 201, got %d", code)
			}
		}
		verify := func(out response) {
			p := out.Poll
			if p.Total != 100 || p.Version != 100 || len(p.Options) != 3 || p.Options[0].Count != 50 || p.Options[1].Count != 30 || p.Options[2].Count != 20 {
				t.Fatalf("bad totals: %+v", p)
			}
		}
		for _, scan := range viewers {
			verify(next(scan, 100))
		}
		t.Logf("both viewers at 50/30/20 after %v", time.Since(begin))
		verify(check(run(path, "", nil), 200))
		var saved struct {
			Voters  bson.A
			Options []struct{ Count int }
		}
		if err := s.DB.Collection("polls").FindOne(ctx, bson.M{"_id": strings.TrimPrefix(path, "polls/")}).Decode(&saved); err != nil || len(saved.Voters) != 100 || len(saved.Options) != 3 || saved.Options[0].Count != 50 || saved.Options[1].Count != 30 || saved.Options[2].Count != 20 {
			t.Fatal("stored result mismatch", err)
		}
	})

	t.Run("New ballots and sharing", func(t *testing.T) {
		for _, tc := range []struct {
			kind, limits, first, change string
			before, after               []int
		}{
			{"choice", `"min":2,"max":2`, "BA", "BC", []int{1, 1, 0}, []int{0, 1, 1}},
			{"ranking", `"min":1,"max":1`, "BAC", "CAB", []int{2, 3, 1}, []int{2, 1, 3}},
		} {
			body := fmt.Sprintf(`{"question":"Pick","options":["One","Two","Three"],"rules":{"kind":"%s",%s}}`, tc.kind, tc.limits)
			path := "polls/" + check(run("polls", body, a), 201).Poll.ID
			for _, guest := range []*http.Cookie{nil, b} {
				w := run(path+"/share", "", guest)
				if check(w, 200).IsOwner {
					t.Fatal("sharing granted ownership")
				}
				for _, field := range []string{"ownerId", "voters", "myChoice", "revision", "voterKey"} {
					if strings.Contains(w.Body.String(), field) {
						t.Fatal(field)
					}
				}
			}
			if !check(run(path+"/share", "", a), 200).IsOwner {
				t.Fatal("missing owner")
			}

			c := run(path, "", nil).Result().Cookies()[0]
			vote := func(s string) *httptest.ResponseRecorder {
				return run(path+"/votes", fmt.Sprintf(`{"optionId":"%s"}`, s), c)
			}
			for _, bad := range []string{"A", "AA", "ACD"} {
				check(vote(bad), 422)
			}
			first := check(vote(tc.first), 201)
			again := check(vote(tc.first), 200)
			if again.Revision != first.Revision || again.Poll.Version != 1 || first.Poll.Total != 1 {
				t.Fatal("retry changed ballot")
			}
			change := fmt.Sprintf(`{"optionId":"%s","previous":"%s","revision":"%s"}`, tc.change, first.MyChoice, again.Revision)
			next := check(run(path+"/votes/change", change, c), 200)
			check(run(path+"/votes/change", change, c), 409)
			remove := fmt.Sprintf(`{"previous":"%s","revision":"%s"}`, next.MyChoice, next.Revision)
			end := check(run(path+"/votes/withdraw", remove, c), 200)
			if next.Poll.Total != 1 || end.Poll.Total != 0 || end.Poll.Version != 3 {
				t.Fatal("wrong participant total or version")
			}
			for i := range tc.before {
				if first.Poll.Options[i].Count != tc.before[i] || next.Poll.Options[i].Count != tc.after[i] || end.Poll.Options[i].Count != 0 {
					t.Fatal("wrong tally", tc.kind)
				}
			}
		}
	})

	t.Run("Join by code", func(t *testing.T) {
		id := check(run("polls", body, a), 201).Poll.ID
		path := "polls/" + id + "/code"
		check(run(path, `{"code":"ZZZZZZZZ"}`, nil), 400)
		responses := make(chan *httptest.ResponseRecorder, 10)
		for i := 0; i < 10; i++ {
			go func(viewer *http.Cookie) { responses <- run(path, "{}", viewer) }([]*http.Cookie{nil, b, a}[i%3])
		}
		code := ""
		for i := 0; i < 10; i++ {
			w := <-responses
			var result struct{ Code string }
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Code) != 8 || (code != "" && code != result.Code) {
				t.Fatal(w.Body.String())
			}
			code = result.Code
		}
		for _, viewer := range []*http.Cookie{nil, b, a} {
			if run(path, "{}", viewer).Body.String() != fmt.Sprintf(`{"code":"%s"}`, code) {
				t.Fatal("inconsistent code")
			}
		}
		check(run("polls/"+id+"/close", "{}", nil), 401)
		check(run("polls/"+id+"/close", "{}", b), 403)
		check(run("join", `{"code":"123"}`, nil), 422)
		join := func() {
			w := run("join", fmt.Sprintf(`{"code":"%s %s"}`, strings.ToLower(code[:4]), code[4:]), nil)
			if w.Code != 200 || w.Body.String() != fmt.Sprintf(`{"id":"%s"}`, id) {
				t.Fatal(w.Body.String())
			}
		}
		join()
		if strings.Contains(run("polls/"+id, "", nil).Body.String(), code) {
			t.Fatal("code leaked")
		}
		check(run("polls/"+id+"/close", "{}", a), 200)
		join()
	})
	t.Run("Scheduled", func(t *testing.T) {
		makePoll := func(extra string, want int) response {
			return check(run("polls", `{"question":"Schedule","options":["A","B"],`+extra+"}", a), want)
		}
		for _, bad := range []string{`"durationMinutes":0`, `"durationMinutes":525601`, `"endsAt":"2020-01-01T00:00:00Z"`, `"durationMinutes":1,"endsAt":"2020-01-01T00:00:00Z"`} {
			makePoll(bad, 422)
		}
		p := makePoll(`"durationMinutes":1`, 201)
		path := "polls/" + p.Poll.ID
		voter := run(path, "", nil).Result().Cookies()[0]
		receipt := check(run(path+"/votes", `{"optionId":"A"}`, voter), 201)
		// Simulate a missed deadline while the scheduler is asleep.
		_, err := s.DB.Collection("polls").UpdateOne(ctx, bson.M{"_id": p.Poll.ID}, bson.M{"$set": bson.M{"endsAt": time.Now().Add(-time.Minute)}})
		if err != nil {
			t.Fatal(err)
		}
		other := run(path, "", nil).Result().Cookies()[0]
		check(run(path+"/votes", `{"optionId":"A"}`, other), 409)
		check(run(path+"/votes/change", fmt.Sprintf(`{"optionId":"B","previous":"A","revision":"%s"}`, receipt.Revision), voter), 409)
		check(run(path+"/votes/withdraw", fmt.Sprintf(`{"previous":"A","revision":"%s"}`, receipt.Revision), voter), 409)
		if result := check(run(path, "", voter), 200).Poll; result.State != "closed" || result.Total != 1 || result.Version != 2 {
			t.Fatal(result)
		}
		at := time.Now().Add(1100 * time.Millisecond).UTC().Format(time.RFC3339Nano)
		target := makePoll(fmt.Sprintf(`"endsAt":"%s"`, at), 201)
		for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(80 * time.Millisecond) {
			if s.DB.Collection("polls").FindOne(ctx, bson.M{"_id": target.Poll.ID, "status": "closed", "version": 1}).Err() == nil {
				if check(run("polls/"+target.Poll.ID+"/close", "{}", a), 200).Poll.Version != 1 {
					t.Fatal("double close")
				}
				return
			}
		}
		t.Fatal("deadline not persisted")
	})
	t.Run("Dashboard", func(t *testing.T) {
		other := check(run("polls", `{"question":"Other owner secret","options":["A","B"]}`, b), 201)
		check(run("me/dashboard?sort=invalid", "", a), 400)
		guest := run("me/dashboard", "", nil)
		if !strings.Contains(guest.Body.String(), "Expired") || strings.Contains(guest.Body.String(), "items") {
			t.Fatal("unsigned access")
		}
		path := "polls/" + check(run("polls", `{"question":"Unique [X] dashboard","options":["A","B"],"rules":{"max":2,"min":1}}`, a), 201).Poll.ID
		voter := run(path, "", nil).Result().Cookies()[0]
		server := httptest.NewServer(r)
		defer server.Close()
		client := http.Client{Timeout: 16 * time.Second}
		req, _ := http.NewRequest("GET", server.URL+"/api/me/dashboard?q=%5Bx%5D&type=multi&sort=most", nil)
		req.AddCookie(a)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		scan := bufio.NewScanner(res.Body)
		wait := func(total int) {
			t.Helper()
			for scan.Scan() {
				line := scan.Text()
				if !strings.HasPrefix(line, "data: ") {
					continue
				}
				for _, secret := range []string{"voters", "voterKey", "ownerId", "revision", "myChoice", other.Poll.ID} {
					if strings.Contains(line, secret) {
						t.Fatal("dashboard exposed private field", secret)
					}
				}
				var d struct {
					Status  string
					Matches int
					Items   []struct {
						ID    string
						Total int
					}
				}
				if err := json.Unmarshal([]byte(line[6:]), &d); err != nil {
					t.Fatal(err)
				}
				if d.Status != "Live" {
					continue
				}
				if len(d.Items) != 1 || d.Matches != 1 || "polls/"+d.Items[0].ID != path {
					t.Fatal("invalid search", line)
				}
				if d.Items[0].Total == total {
					return
				}
			}
			t.Fatal("dashboard stream missed update", scan.Err())
		}
		wait(0)
		time.Sleep(6500 * time.Millisecond) // Same stream must survive the ordinary request timeout.
		check(run(path+"/votes", `{"optionId":"AB"}`, voter), 201)
		wait(1)
	})
}
