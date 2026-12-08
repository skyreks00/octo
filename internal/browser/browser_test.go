package browser

import "testing"

func TestOpenRefuses(t *testing.T) {
	t.Setenv("OCTO_NO_BROWSER", "1")
	for _, u := range []string{"file:///etc/passwd", "javascript:alert(1)", "-x", "https://"} {
		if err := Open(u); err == nil || err == ErrNoBrowser {
			t.Errorf("%q : adresse acceptée (%v)", u, err)
		}
	}
	if err := Open("https://github.com/login/device"); err != ErrNoBrowser {
		t.Errorf("OCTO_NO_BROWSER ignoré : %v", err)
	}
}
