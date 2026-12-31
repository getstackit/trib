package server

import "testing"

func TestPeopleOnlyComeBackToThePage(t *testing.T) {
	for address, want := range map[string]string{
		"/": "/", "/?find=a+b": "/?find=a+b", "/landing": "/landing", "/finding-the-cause": "/finding-the-cause", "/workers": "/workers", "/releases": "/releases", "/environments": "/environments", "/promote/production/74d9?me=ann": "/promote/production/74d9?me=ann",
		"/workers/a%20b/c": "/workers/a%20b/c",
		"":                 "", "/promote": "", "/landing/x": "", "/status.json": "", "landing": "", "//evil.example/landing": "", "//landing": "",
		"https://evil.example/landing": "", `/\evil.example`: "", "/sign-in": "", "javascript:alert(1)": "",
	} {
		if got := viewOf(address, IsView); got != want {
			t.Errorf("%q leads to %q, want %q", address, got, want)
		}
	}
}

func TestThePageFindsItsFiles(t *testing.T) {
	for path, want := range map[string]string{"/": "./", "/landing": "./", "/stages/fast": "../", "/promote/production/74d9": "../../"} {
		if got := toRoot(path); got != want {
			t.Errorf("from %s it is %q, want %q", path, got, want)
		}
	}
}
