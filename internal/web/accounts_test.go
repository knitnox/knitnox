package web

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"knitnox/internal/store"
)

func (a *app) anon() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (a *app) login(c *http.Client, user, pass string) int {
	r, err := c.PostForm(a.srv.URL+"/login", url.Values{"username": {user}, "password": {pass}})
	if err != nil {
		a.t.Fatal(err)
	}
	r.Body.Close()
	return r.StatusCode
}

// The set-up asks for the password twice and refuses when they differ.
func TestSetupNeedsThePasswordTwice(t *testing.T) {
	a := newApp(t)
	c := a.anon()
	for _, second := range []string{"", "password124"} {
		r, _ := c.PostForm(a.srv.URL+"/setup", url.Values{"username": {"alice"}, "password": {"password123"}, "password2": {second}})
		r.Body.Close()
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("second password %q: status %d", second, r.StatusCode)
		}
	}
	if n, _ := a.st.CountUsers(); n != 0 {
		t.Fatalf("%d accounts were created", n)
	}
	a.owner() // the helper types it twice
	if page := a.anon(); a.login(page, "alice", "password123") != http.StatusSeeOther {
		t.Fatal("alice cannot sign in")
	}
}

// A fresh Knitnox sends everyone to the set-up page. Once the account exists
// the set-up is closed for good: there is one account and no way to add another.
func TestSetupHappensOnce(t *testing.T) {
	a := newApp(t)
	v := a.visitor()
	location := func(path string) string {
		r, err := v.http.Get(a.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.Header.Get("Location")
	}
	if loc := location("/login"); loc != "/setup" {
		t.Fatalf("/login on a fresh install goes to %q, want /setup", loc)
	}
	if page := v.get("/setup"); !strings.Contains(page, `action="/setup"`) || !strings.Contains(page, `name="password2"`) {
		t.Fatal("the set-up page has no form")
	}

	alice := a.owner()
	if u, err := a.st.Owner(); err != nil || u.ID != alice.id || u.Username != "alice" {
		t.Fatalf("owner = %+v, %v", u, err)
	}
	if loc := location("/setup"); loc != "/login" {
		t.Fatalf("/setup after the set-up goes to %q, want /login", loc)
	}
	if page := v.get("/login"); !strings.Contains(page, `action="/login"`) || strings.Contains(page, "/setup") || strings.Contains(page, "/register") {
		t.Fatal("the sign-in page is wrong or still offers an account")
	}
	for _, path := range []string{"/setup", "/register"} {
		r, err := v.http.PostForm(a.srv.URL+path, url.Values{"username": {"mallory"}, "password": {"password123"}, "password2": {"password123"}})
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode == http.StatusSeeOther || r.StatusCode == http.StatusOK {
			t.Fatalf("POST %s made a second account: %d", path, r.StatusCode)
		}
	}
	if _, _, err := a.st.UserAuth("mallory"); err == nil {
		t.Fatal("mallory has an account")
	}
	if n, _ := a.st.CountUsers(); n != 1 {
		t.Fatalf("%d accounts", n)
	}
}

// Without signing in nothing of the owner's can be read or changed.
func TestNothingWithoutSigningIn(t *testing.T) {
	a := newApp(t)
	llm := fakeLLM(t)
	mid := a.addModel(llm.URL)
	alice := a.owner()
	_, _, h := alice.post("/t", url.Values{"content": {"my secret plan"}, "model_id": {itoa(mid)}})
	tid := threadIDFromLocation(t, h)
	a.waitDone(tid)
	before, _ := a.st.AllMessages(tid)

	v := a.visitor()
	for _, path := range []string{"/", "/t/" + itoa(tid), "/t/" + itoa(tid) + "/messages", "/t/" + itoa(tid) + "/export", "/t/" + itoa(tid) + "/memory",
		"/t/" + itoa(tid) + "/events", "/search?q=secret", "/settings", "/admin", "/admin/usage", "/admin/settings", "/issues", "/help"} {
		r, err := v.http.Get(a.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode == http.StatusOK || strings.Contains(string(body), "secret plan") {
			t.Errorf("GET %s without a session = %d", path, r.StatusCode)
		}
	}
	v.csrf = alice.csrf // even with the owner's token, without the owner's session
	for _, path := range []string{"/t", "/t/" + itoa(tid) + "/messages", "/t/" + itoa(tid) + "/rename", "/t/" + itoa(tid) + "/delete",
		"/admin/settings", "/admin/budget", "/admin/providers", "/settings/mcp", "/settings/password"} {
		if code, _, _ := v.post(path, url.Values{"content": {"x"}, "title": {"x"}, "name": {"x"}}); code != http.StatusUnauthorized {
			t.Errorf("POST %s without a session = %d", path, code)
		}
	}
	if th, err := a.st.ThreadByID(tid); err != nil || th.Title == "x" {
		t.Fatalf("the chat was changed or deleted without a session: %+v, %v", th, err)
	}
	if msgs, _ := a.st.AllMessages(tid); len(msgs) != len(before) {
		t.Fatalf("%d messages in the chat, want %d", len(msgs), len(before))
	}
}

func TestChangeUsername(t *testing.T) {
	a := newApp(t)
	alice := a.owner()

	if code, body, _ := alice.hxPost("/settings/username", url.Values{"username": {"alicia"}, "current": {"wrong-password"}}); code != 200 || !strings.Contains(body, "password is wrong") {
		t.Fatalf("wrong password: %d %q", code, body)
	}
	if code, body, _ := alice.hxPost("/settings/username", url.Values{"username": {"x"}, "current": {"password123"}}); code != 200 || !strings.Contains(body, "3 to 32") {
		t.Fatalf("bad name: %d %q", code, body)
	}
	if u, _ := a.st.UserByID(alice.id); u.Username != "alice" {
		t.Fatalf("alice was renamed to %q by a refused request", u.Username)
	}
	alice.hxPost("/settings/username", url.Values{"username": {"alicia"}, "current": {"password123"}})
	if u, _ := a.st.UserByID(alice.id); u.Username != "alicia" {
		t.Fatalf("username = %q", u.Username)
	}
	if !strings.Contains(alice.get("/settings"), "alicia") {
		t.Fatal("the session did not survive the rename")
	}
	if a.login(a.anon(), "alicia", "password123") != http.StatusSeeOther {
		t.Fatal("cannot sign in with the new name")
	}
	if a.login(a.anon(), "alice", "password123") != http.StatusUnauthorized {
		t.Fatal("the old name still signs in")
	}
}

// Changing a password needs it twice and signs the other devices out.
func TestChangePasswordSignsOtherDevicesOut(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	other := a.anon() // alice on a second device
	a.login(other, "alice", "password123")
	otherGet := func() int {
		r, _ := other.Get(a.srv.URL + "/settings")
		r.Body.Close()
		return r.StatusCode
	}
	if otherGet() != 200 {
		t.Fatal("second device is not signed in")
	}
	if _, body, _ := alice.hxPost("/settings/password", url.Values{"current": {"password123"}, "new": {"new-password-1"}, "new2": {"new-password-2"}}); !strings.Contains(body, "not the same") {
		t.Fatalf("mismatch accepted: %q", body)
	}
	if a.login(a.anon(), "alice", "password123") != http.StatusSeeOther {
		t.Fatal("the password changed although the two did not match")
	}
	if _, body, _ := alice.hxPost("/settings/password", url.Values{"current": {"password123"}, "new": {"new-password-1"}, "new2": {"new-password-1"}}); !strings.Contains(body, "Password changed") {
		t.Fatalf("change refused: %q", body)
	}
	if !strings.Contains(alice.get("/settings"), "alice") {
		t.Fatal("the device that changed the password was signed out")
	}
	if otherGet() == 200 {
		t.Fatal("the second device is still signed in")
	}
	if a.login(a.anon(), "alice", "new-password-1") != http.StatusSeeOther {
		t.Fatal("cannot sign in with the new password")
	}
}

// "Back up now" writes a backup that opens, keeps only the newest ones, and
// shows its state on the settings page.
func TestBackupNow(t *testing.T) {
	a := newApp(t)
	dir := t.TempDir()
	a.web.backupDir, a.web.dataDir = dir, filepath.Dir(a.st.UploadDir)
	alice := a.owner()

	if code, _, _ := a.visitor().hxPost("/admin/backup", url.Values{}); code != http.StatusUnauthorized {
		t.Fatalf("a visitor started a backup: %d", code)
	}
	if names, _ := store.ListBackups(dir); len(names) != 0 {
		t.Fatalf("a visitor's request wrote a backup: %v", names)
	}
	old := filepath.Join(dir, "knitnox-20200101-000000")
	os.MkdirAll(old, 0o700)
	st, _ := a.st.LoadSettings()
	st.BackupKeep = 1
	a.st.SaveSettings(st)

	if code, body, _ := alice.hxPost("/admin/backup", url.Values{}); code != 200 || !strings.Contains(body, "Backup written") {
		t.Fatalf("backup: %d %q", code, body)
	}
	names, _ := store.ListBackups(dir)
	if len(names) != 1 || names[0] == "knitnox-20200101-000000" {
		t.Fatalf("backups after pruning: %v", names)
	}
	if err := store.CheckDatabaseFile(filepath.Join(dir, names[0], "knitnox.db")); err != nil {
		t.Fatal(err)
	}
	if page := alice.get("/admin/settings"); !strings.Contains(page, "Last backup:") {
		t.Fatal("the settings page does not show the backup")
	}

	// Automatic: nothing is due right after a backup; one is once the last is old.
	a.web.autoBackup()
	if names, _ := store.ListBackups(dir); len(names) != 1 {
		t.Fatalf("a second backup ran at once: %v", names)
	}
	a.st.SetValue(kvBackupAt, "2020-01-01 00:00:00")
	os.Rename(filepath.Join(dir, names[0]), filepath.Join(dir, "knitnox-20200102-000000")) // free this second's name
	a.web.autoBackup()
	if got, _ := store.ListBackups(dir); len(got) != 1 || got[0] == "knitnox-20200102-000000" {
		t.Fatalf("the due backup did not run: %v", got)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// hxPost sends a form the way htmx does: the answer is a message, not a redirect.
func (c *client) hxPost(path string, form url.Values) (int, string, http.Header) {
	req, _ := http.NewRequest(http.MethodPost, c.a.srv.URL+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-CSRF-Token", c.csrf)
	req.Header.Set("HX-Request", "true")
	r, err := c.http.Do(req)
	if err != nil {
		c.a.t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, strings.TrimSpace(string(b)), r.Header
}
