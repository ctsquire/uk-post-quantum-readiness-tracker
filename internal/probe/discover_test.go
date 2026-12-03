package probe

import "testing"

func TestFindCandidates(t *testing.T) {
	page := []byte(`<html><body>
<a href="https://onlinebanking.bank.test/login">Log in</a>
<a class="x" href='https://www.bank.test/about'>Log in again on same host</a>
<a href="https://developer.bank.test/">Developers</a>
<a href="https://api.bank.test/v1">Docs</a>
<a href="/relative">Sign in</a>
<a href="http://insecure.bank.test/">Sign in</a>
<a href="https://news.test/"><span>Latest news</span></a>
<a href="https://secure.bank.test/"><strong>Internet&nbsp;Banking</strong></a>
</body></html>`)
	got := FindCandidates(page, "https://www.bank.test/")
	want := map[string]string{
		"api.bank.test": "api", "developer.bank.test": "api",
		"onlinebanking.bank.test": "login", "secure.bank.test": "login",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d candidates: %+v", len(got), got)
	}
	for _, c := range got {
		if want[c.Host] != c.Role {
			t.Errorf("%s: role %q, want %q", c.Host, c.Role, want[c.Host])
		}
	}
}
