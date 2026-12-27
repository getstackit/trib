package config

import (
	"slices"
	"testing"
)

func TestTasksOfAMonorepo(t *testing.T) {
	for name, fine := range map[string]bool{
		"check:web": true, "//apps/web:test": true, "//apps/Orders.Api:unit:fast": true, "//:test": true, "//.tools/x:test": true,
		"//...:test": false, "//apps/...:test": false, "//../x:test": false, "//apps//web:test": false, "//apps/web/:test": false,
		"//apps/*:test": false, "apps/web:test": false, ":test": false, "//apps/web": false, "//a b:test": false, "//$x:test": false, "/x:test": false,
	} {
		_, err := Parse([]byte("checks: {web: {mise: \"" + name + "\"}}\nstages: [{name: fast, checks: [web]}]"))
		if (err == nil) != fine {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestToolsOfOtherProjectsDontCount(t *testing.T) {
	web := Check{Mise: []string{"//apps/web:test"}}
	for file, want := range map[string]bool{
		"mise.toml": true, "apps/mise.lock": true, "apps/web/**/mise.toml": true,
		"**/mise.toml": false, "apps/**/mise.toml": false, "apps/api/mise.toml": false,
	} {
		if slices.Contains(web.Always(), file) != want {
			t.Errorf("%s: want %v", file, want)
		}
	}
	for _, c := range []Check{{Mise: []string{"//apps/web:test", "lint"}}, {Mise: []string{"lint"}}} {
		if !slices.Equal(c.Always(), miseFiles) {
			t.Errorf("%v gets %v", c.Mise, c.Always())
		}
	}
	c := Config{Checks: map[string]Check{"web": web, "all": {Mise: []string{"lint"}}, "top": {Mise: []string{"//:x"}}}}
	if got := c.MiseFolders(); !slices.Equal(got, []string{"", "apps", "apps/web"}) {
		t.Errorf("folders = %q", got)
	}
}
