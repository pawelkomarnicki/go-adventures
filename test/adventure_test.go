package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"go-adventures/app/adventure"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAdventureFromDraftToRecap(t *testing.T) {
	config := adventure.Config{DataFile: filepath.Join(t.TempDir(), "adventures.json"), OllamaURL: "http://ollama:11434", OllamaModel: "qwen2.5:1.5b", HTTPClient: &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var payload struct{ Model, Prompt string }
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if r.URL.Path != "/api/generate" || payload.Model != "qwen2.5:1.5b" ||
				!strings.Contains(payload.Prompt, "Climb the wall") || !strings.Contains(payload.Prompt, "The ruined keep") {
				t.Fatalf("Unexpected Ollama request: %s %+v", r.URL, payload)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"response":"A lantern flickers."}`))}, nil
		}),
	}}
	app, err := adventure.New(config)
	if err != nil {
		t.Fatal(err)
	}
	handler := app.Handler()
	request := func(method, path string, cookie *http.Cookie, fields url.Values, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(fields.Encode()))
		if fields != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if want == http.StatusNoContent {
			req.Header.Set("Accept", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != want {
			t.Fatalf("%s %s: got %d, want %d\n%s", method, path, response.Code, want, response.Body.String())
		}
		return response
	}
	post := func(path string, cookie *http.Cookie, values ...string) *httptest.ResponseRecorder {
		t.Helper()
		fields := url.Values{}
		for i := 0; i < len(values); i += 2 {
			fields.Set(values[i], values[i+1])
		}
		return request("POST", path, cookie, fields, 303)
	}
	get := func(path string, cookie *http.Cookie, want int) string {
		t.Helper()
		return request("GET", path, cookie, nil, want).Body.String()
	}
	contains := func(body string, values ...string) {
		t.Helper()
		for _, value := range values {
			if !strings.Contains(body, value) {
				t.Fatalf("Missing %q in response:\n%s", value, body)
			}
		}
	}
	excludes := func(body string, values ...string) {
		t.Helper()
		for _, value := range values {
			if strings.Contains(body, value) {
				t.Fatalf("Unexpected %q in response", value)
			}
		}
	}

	contains(get("/", nil, 200), "Create an account")
	contains(get("/style.css", nil, 200), "color-scheme")
	contains(get("/app.js", nil, 200), "EventSource")
	contains(get("/notifications.js", nil, 200), "notificationclick")
	gm := post("/auth/register", nil, "name", "Keeper", "password", "a-gm-password").Result().Cookies()[0]
	player := post("/auth/register", nil, "name", "Wanderer", "password", "a-player-password").Result().Cookies()[0]
	another := post("/auth/register", nil, "name", "gm-only", "password", "a-visitor-password").Result().Cookies()[0]
	base := post("/campaigns", gm, "title", "Beneath the Keep", "system", "Mörk BORG").Header().Get("Location")
	id := strings.TrimPrefix(base, "/campaign/")
	watch := "/watch/" + id
	get(base, player, 404)
	get(watch, nil, 404)
	contains(get(base, gm, 200), "Campaign draft", "Start round 1")
	draft := "# The ruined keep\n\n"
	triggerFile := "```triggers\n" + `[{"name":"Bell","text":"The bell rings.","every_rounds":2},{"name":"Mist","text":"Mist arrives.","every_seconds":5,"damage":2,"target":"Ash"}]` + "\n```"
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, file := range []struct{ name, text string }{{"keep.md", draft}, {"events.md", triggerFile}} {
		part, err := writer.CreateFormFile("markdown", file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, file.text); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	upload := httptest.NewRequest("POST", base+"/draft", &body)
	upload.AddCookie(gm)
	upload.Header.Set("Content-Type", writer.FormDataContentType())
	upload.Header.Set("Accept", "application/json")
	uploaded := httptest.NewRecorder()
	handler.ServeHTTP(uploaded, upload)
	if uploaded.Code != http.StatusNoContent || uploaded.Body.Len() != 0 {
		t.Fatal(uploaded.Body.String())
	}
	contains(get(base+"/download/draft.md", gm, 200), draft, triggerFile)
	get(base+"/download/draft.md", player, 404)

	inviteLink := regexp.MustCompile(`/\?invite=([a-f0-9]{48})#join`)
	match := inviteLink.FindStringSubmatch(get(base, gm, 200))
	if len(match) != 2 {
		t.Fatal("Campaign did not provide an invite link")
	}
	invite := match[1]
	post("/join", player, "invite", invite, "character", "Ash")
	post("/join", another, "invite", invite, "character", "Flint")
	post(base+"/sheet", gm, "target", "wanderer", "max_hp", "16", "modifier", "3")
	post(base+"/intro", gm, "target", "wanderer", "text", "A masked traveler.")
	post(base+"/intro", player, "text", "Never without a torch.")
	post(base+"/spectate", gm, "enabled", "yes")
	contains(get(watch, nil, 200), "A masked traveler.", "Never without a torch.")
	request("POST", base+"/start", player, url.Values{"text": {"Attempt to start"}}, 422)
	start := time.Now()
	request("POST", base+"/start", gm, url.Values{"text": {"The gates open."}}, http.StatusNoContent)
	post(base+"/act", player, "text", "Climb the wall")
	post(base+"/roll", gm, "dice", "1", "sides", "20", "modifier", "0", "private", "yes", "text", "Secret roll")
	request("POST", base+"/suggest", gm, url.Values{"prompt": {"A complication"}}, http.StatusNoContent)
	contents := get(base, gm, 200)
	contains(contents, "Climb the wall", "A lantern flickers.", "Secret roll", "Resolve action", "Use, edit, or discard")
	excludes(get(base, player, 200), "A lantern flickers.", "Secret roll")
	excludes(get(watch, nil, 200), "Climb the wall", "A lantern flickers.", "Secret roll", "Publish outcome")
	var actionID, suggestionID string
	for _, entry := range readAudit(t, get(base+"/download/audit.json", gm, 200)) {
		if entry.Kind == "action" {
			actionID = entry.ID
		}
		if entry.Kind == "suggestion" {
			suggestionID = entry.ID
		}
	}
	post(base+"/publish", gm, "reference", suggestionID, "text", "A blue lantern flickers.")
	post(base+"/resolve", gm, "reference", actionID, "text", "Ash reaches the parapet.", "target", "wanderer", "dice", "2", "sides", "6", "hp", "-1")
	duplicate := httptest.NewRequest("POST", base+"/resolve", strings.NewReader(url.Values{
		"text": {"Duplicate"}, "reference": {actionID},
	}.Encode()))
	duplicate.AddCookie(gm)
	duplicate.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	duplicate.Header.Set("Accept", "application/json")
	rejected := httptest.NewRecorder()
	handler.ServeHTTP(rejected, duplicate)
	if rejected.Code != http.StatusUnprocessableEntity {
		t.Fatalf("Expected form error, got %d", rejected.Code)
	}
	contains(rejected.Body.String(), "choose an unresolved player action")
	post(base+"/override", gm, "target", "wanderer", "hp", "0", "item", "Silver key")
	contains(get(base, player, 200), "15 / 16 HP", "Silver key", "&#43;3", "Ash reaches the parapet.")
	excludes(get(base, another, 200), "Silver key", "15 / 16 HP", "Secret roll", "A lantern flickers.")
	request("POST", base+"/round", gm, url.Values{"text": {"The watch changes."}}, http.StatusNoContent)
	ticks := make(chan time.Time, 1)
	ticks <- start.Add(11 * time.Second)
	close(ticks)
	app.RunTriggerScheduler(t.Context(), ticks)
	contains(get(base, player, 200), "11 / 16 HP", "Round 2")
	contains(get(watch, nil, 200), "Mist arrives.", "The bell rings.", "A blue lantern flickers.")
	post(base+"/finish", gm, "text", "They return at dawn.")
	contains(get(watch+"/story", nil, 200), "They return at dawn.", "Download Markdown")
	story := get(watch+"/download/story.md", nil, 200)
	contains(story, "## Prologue", "## Round 2", "Ash reaches the parapet.", "They return at dawn.")
	excludes(story, "Secret roll", "Silver key", "Climb the wall")
	entries := readAudit(t, get(base+"/download/audit.json", gm, 200))
	timed := 0
	resolvedRoll := false
	for i, e := range entries {
		if i > 0 && e.At.Before(entries[i-1].At) {
			t.Fatal("Audit is out of order")
		}
		if !e.ScheduledAt.IsZero() {
			timed++
		}
		if e.Kind == "roll" && e.Reference == actionID {
			resolvedRoll = true
			if len(e.Rolls) != 2 || e.Modifier != 3 || e.Total != e.Rolls[0]+e.Rolls[1]+3 {
				t.Fatalf("Incorrect dice audit: %+v", e)
			}
		}
	}
	if !resolvedRoll {
		t.Fatal("Missing resolution roll")
	}
	if timed != 2 {
		t.Fatalf("Got %d timed executions, want 2", timed)
	}
	post(base+"/spectate", gm, "enabled", "no")
	get(watch+"/story", nil, 404)
	post("/logout", player)
	get(base, player, 404)
	reopened, err := adventure.New(config)
	if err != nil {
		t.Fatal(err)
	}
	handler = reopened.Handler()
	player = post("/auth/login", nil, "name", "Wanderer", "password", "a-player-password").Result().Cookies()[0]
	contains(get(base, player, 200), "Complete", "11 / 16 HP")
}

type streamRecorder struct {
	*httptest.ResponseRecorder
	flushed chan struct{}
}

func (r streamRecorder) Flush() {
	r.ResponseRecorder.Flush()
	r.flushed <- struct{}{}
}

func TestSpectatorStreamUpdatesAndRevokesAccess(t *testing.T) {
	app, err := adventure.New(adventure.Config{DataFile: filepath.Join(t.TempDir(), "adventures.json")})
	if err != nil {
		t.Fatal(err)
	}
	handler := app.Handler()
	post := func(path string, cookie *http.Cookie, form url.Values) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if cookie != nil {
			request.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusSeeOther {
			t.Fatalf("%s: %d %s", path, response.Code, response.Body.String())
		}
		return response
	}
	gm := post("/auth/register", nil, url.Values{"name": {"Keeper"}, "password": {"a-gm-password"}}).Result().Cookies()[0]
	base := post("/campaigns", gm, url.Values{"title": {"The Gate"}, "system": {"Daggerheart"}}).Header().Get("Location")
	post(base+"/spectate", gm, url.Values{"enabled": {"yes"}})
	watch := strings.Replace(base, "/campaign/", "/watch/", 1)
	req := httptest.NewRequest("GET", watch+"/events", nil)
	ctx, cancel := context.WithCancel(req.Context())
	defer cancel()
	response := streamRecorder{httptest.NewRecorder(), make(chan struct{}, 5)}
	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(response, req.WithContext(ctx))
		close(done)
	}()
	wait := func(ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(3 * time.Second):
			t.Fatal("Timed out waiting for spectator stream")
		}
	}
	wait(response.flushed)
	post(base+"/start", gm, url.Values{"text": {"The gate opens."}})
	wait(response.flushed)
	post(base+"/spectate", gm, url.Values{"enabled": {"no"}})
	wait(done)
	if got := response.Body.String(); got != "event: refresh\ndata: 1\n\nevent: refresh\ndata: 1\n\nevent: closed\ndata: 1\n\n" {
		t.Fatalf("Unexpected stream output: %q", got)
	}
}

// auditEntry contains the parts of the public audit format used by these tests.
type auditEntry struct {
	ID, Kind, Reference string
	At, ScheduledAt     time.Time
	Rolls               []int
	Modifier, Total     int
}

func readAudit(t *testing.T, body string) []auditEntry {
	t.Helper()
	var audit struct{ Entries []auditEntry }
	if err := json.Unmarshal([]byte(body), &audit); err != nil {
		t.Fatal(err)
	}
	return audit.Entries
}
