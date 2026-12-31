package config

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

const plain = "checks: {a: b}\nstages: [{name: x, checks: [a]}]\n"

func TestOptionalSettingsAreSkipped(t *testing.T) {
	for data, want := range map[string]string{
		plain: "",
		plain + "optional: [ignore]\nignore: [docs]":                                                                            "",
		plain + "optional: [someday]\nsomeday: {deep: [1]}":                                                                     "someday",
		plain + "optional: [someday, other]\nsomeday: 1\nother: 2":                                                              "other someday",
		plain + "optional: [hooks.someday]\nhooks: {someday: x, broken: y}":                                                     "hooks.someday",
		plain + "optional: [adapters.someday]\nadapters: {someday: x}":                                                          "adapters.someday",
		"optional: [checks.someday]\nchecks: {a: {run: b, someday: 1}, c: d}\nstages: [{name: x, checks: [a]}]":                 "checks.someday",
		"optional: [stages.someday]\nchecks: {a: b}\nstages: [{name: x, checks: [a]}, {name: y, checks: [a], someday: 1}]":      "stages.someday",
		"optional: [checks.someday]\nchecks: {someday: b, a: &a {run: b, someday: 1}, c: *a}\nstages: [{name: x, checks: [a]}]": "checks.someday",
		"optional: [stages.someday]\nchecks: {a: b}\nstages: [&x {name: x, checks: [a], someday: 1}, {<<: *x, name: y}]":        "stages.someday",
	} {
		c, err := Parse([]byte(data))
		if err != nil {
			t.Errorf("%s\n%v", data, err)
			continue
		}
		if got := strings.Join(c.Skipped, " "); got != want {
			t.Errorf("%s\nskipped %q, want %q", data, got, want)
		}
		if c.Checks["a"].Run != "b" || c.Stages[0].Name != "x" {
			t.Errorf("%s\nlost something else: %+v", data, c)
		}
	}
}

func TestOnlyOptionalSettingsAreSkipped(t *testing.T) {
	for data, want := range map[string]string{
		plain + "someday: 1": `line 3: this version of trib doesn't know the setting "someday"`,
		plain + "optional: [someday]\nsomeday: 1\nother: 1":                                      `doesn't know the setting "other"`,
		plain + "optional: [someday]\nsomeday: 1\nhooks: {someday: x}":                           `"hooks.someday"`,
		plain + "optional: [someday.deep]\nsomeday: {deep: 1}":                                   `doesn't know the setting "someday"`,
		plain + "optional: [ignroe]\nignore: [docs]":                                             "nothing here sets that",
		plain + "optional: [hooks.broken]\nhooks: {mended: x}":                                   "nothing here sets that",
		plain + "optional: [approval]\napproval: [deploy]":                                       "must not go on without it",
		plain + "optional: [adapters.forge]\nadapters: {forge: x}":                               "must not go on without it",
		plain + "optional: [checks]":                                                             "must not go on without it",
		plain + "optional: someday\nsomeday: 1":                                                  "cannot unmarshal",
		"checks: {a: b}\nstages: [&x {name: x, checks: [a]}, {<<: [*x, {someday: 1}], name: y}]": `"stages.someday"`,
		plain + "optional: [hooks.risk]\nhooks: {risk: {use: x, required: true}}":                "can't be optional",
		plain + "hooks: {broken: {use: x, required: true}}":                                      "can't be required",
		plain + "hooks: {risk: {use: x, requird: true}}":                                         `doesn't know the setting "hooks.risk.requird"`,
		plain + "hooks: {risk: {required: true}}":                                                "must be a name",
		plain + "checks: {a: c}":                                                                 "already defined",
		"a: &a {b: *a}\noptional: [a.b.b.b.b]\n" + plain:                                         "a",
	} {
		if _, err := Parse([]byte(data)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s\nerr = %v, want %s", data, err, want)
		}
	}
}

// Whoever adds a setting has to say whether older versions may go without it.
func TestEverySettingIsListed(t *testing.T) {
	var names []string
	add := func(prefix string, of any) {
		for _, f := range reflect.VisibleFields(reflect.TypeOf(of)) {
			name, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
			if name == "" {
				name = strings.ToLower(f.Name)
			}
			if name != "-" {
				names = append(names, prefix+name)
			}
		}
	}
	add("", Config{})
	add("checks.", Check{})
	add("stages.", Stage{})
	add("stages.promotion.", PromotionHooks{})
	add("stages.hotfix.", HotfixRules{})
	add("adapters.", Config{}.Adapters)
	add("dials.", Config{}.Dials)
	add("hooks.risk.", Hook{})
	for _, event := range append(HookEvents, RiskHook) {
		names = append(names, "hooks."+event)
	}
	for _, name := range names {
		if _, ok := settings[name]; !ok {
			t.Errorf("settings.go doesn't have %s. Add it, and say whether a version that doesn't know it may go on without it", name)
		}
	}
	for name := range settings {
		if !slices.Contains(names, name) {
			t.Errorf("settings.go has %s, which nothing reads", name)
		}
	}
}

func TestWatchMissesOnlyWhatItUses(t *testing.T) {
	for _, name := range commandsOnly {
		if !settings[name] {
			t.Errorf("%s is only for commands, but isn't a setting that trib watch may go without", name)
		}
	}
	if got := MissedByWatch([]string{"announce"}); len(got) != 0 {
		t.Errorf("missed %q, want nothing", got)
	}
}

func TestGraphDriverNames(t *testing.T) {
	for setting, want := range map[string]string{"one": "one", "[one, two]": "one two", "[]": ""} {
		c, err := Parse([]byte(plain + "adapters: {graph: " + setting + "}\n"))
		if err != nil || strings.Join(c.Adapters.Graph, " ") != want {
			t.Fatalf("%s: %+v, %v", setting, c, err)
		}
	}
	for _, bad := range []string{"[one, one]", "[one, ../two]", "[one, '']", "[one, {two: x}]"} {
		if _, err := Parse([]byte(plain + "adapters: {graph: " + bad + "}\n")); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
