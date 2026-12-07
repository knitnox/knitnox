package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// A stranger failing on purpose locks only themselves out of an account, not
// its owner on another address; one address trying many names is stopped; and
// many addresses hammering one name are stopped in the end too.
func TestLoginLimiterKeys(t *testing.T) {
	l := newLoginLimiter()
	attacker, owner := loginKeys("203.0.113.9", "Alice"), loginKeys("198.51.100.4", "alice")
	for i := 0; i < 10; i++ {
		l.fail(attacker...)
	}
	if locked, _ := l.blocked(attacker...); !locked {
		t.Fatal("ten wrong passwords from one address were not stopped")
	}
	if locked, _ := l.blocked(owner...); locked {
		t.Fatal("the owner is locked out by someone else's wrong guesses")
	}

	l = newLoginLimiter()
	for i := 0; i < 30; i++ {
		l.fail(loginKeys("203.0.113.9", "name"+string(rune('a'+i)))...)
	}
	if locked, _ := l.blocked(loginKeys("203.0.113.9", "someone-new")...); !locked {
		t.Fatal("one address trying thirty names was not stopped")
	}

	l = newLoginLimiter()
	for i := 0; i < 100; i++ {
		l.fail(loginKeys("203.0.113."+string(rune('0'+i%10))+string(rune('0'+i/10)), "alice")...)
	}
	if locked, _ := l.blocked(owner...); !locked {
		t.Fatal("a hundred guesses at one name from many addresses were not stopped")
	}
}

// Behind a proxy on this machine the caller is the last address in
// X-Forwarded-For; what the caller put in front of it is ignored.
func TestClientIP(t *testing.T) {
	cases := []struct{ remote, xff, want string }{
		{"127.0.0.1:5000", "203.0.113.7", "203.0.113.7"},
		{"127.0.0.1:5000", "1.2.3.4, 203.0.113.7", "203.0.113.7"}, // 1.2.3.4 was typed by the caller
		{"[::1]:5000", "203.0.113.7", "203.0.113.7"},
		{"127.0.0.1:5000", "", "127.0.0.1"},
		{"127.0.0.1:5000", "not an address", "127.0.0.1"},
		{"198.51.100.4:5000", "203.0.113.7", "198.51.100.4"}, // not from a local proxy: the header is not believed
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := clientIP(r); got != c.want {
			t.Errorf("remote %s, header %q: %s, want %s", c.remote, c.xff, got, c.want)
		}
	}
}

// A wrong name and a wrong password get the same answer: the page does not
// tell a stranger what the account is called.
func TestLoginSaysNothingAboutTheAccount(t *testing.T) {
	a := newApp(t)
	a.owner()

	page := func(user, pass string) (int, string) {
		r, err := a.anon().PostForm(a.srv.URL+"/login", url.Values{"username": {user}, "password": {pass}})
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var b strings.Builder
		buf := make([]byte, 64<<10)
		for {
			n, err := r.Body.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		return r.StatusCode, b.String()
	}
	codeUnknown, unknown := page("nobody", "password123")
	codeWrong, wrong := page("alice", "wrong-password")
	for name, body := range map[string]string{"unknown name": unknown, "wrong password": wrong} {
		if !strings.Contains(body, "Wrong username or password.") {
			t.Errorf("%s: the page says something else", name)
		}
	}
	if codeUnknown != http.StatusUnauthorized || codeWrong != http.StatusUnauthorized {
		t.Errorf("status: unknown name %d, wrong password %d", codeUnknown, codeWrong)
	}
	if strings.Replace(unknown, "nobody", "alice", -1) != wrong {
		t.Error("the two pages differ in more than the name that was typed")
	}
}

// The health check answers "ok" while the database does, and says so when it does not.
func TestHealthCheckLooksAtTheDatabase(t *testing.T) {
	a := newApp(t)
	get := func() int {
		r, err := http.Get(a.srv.URL + "/healthz")
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if code := get(); code != 200 {
		t.Fatalf("healthy: %d", code)
	}
	a.st.Close()
	if code := get(); code != http.StatusServiceUnavailable {
		t.Fatalf("database closed: %d, want 503", code)
	}
}
