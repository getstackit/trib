package main

import (
	"errors"
	"strings"
	"testing"
)

func TestMutationCoverage(t *testing.T) {
	const cfg = "SPECIFICATION Spec\nINVARIANTS Once\n Ordered \\* delivery\nINVARIANT Durable\nPROPERTY Progress\n"
	all := []mutation{{"repeat", "Once"}, {"retry", "Once"}, {"early", "Ordered"}, {"lose", "Durable"}}
	if err := coverage(cfg, all); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		cases []mutation
		want  string
	}{
		{all[:3], "Durable"},
		{all[2:], "Once"},
		{append(all, mutation{"unknown", "Missing"}), "Missing"},
		{append(all, mutation{"retry", "Once"}), "retry"},
		{append(all, mutation{"none", "Once"}), "none"},
	} {
		if err := coverage(cfg, test.cases); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("expected %q in %v", test.want, err)
		}
	}
}

func TestReplayRequiresIndividualPasses(t *testing.T) {
	const parent = "{\"Action\":\"pass\",\"Test\":\"TestModelCounterexamples\"}\n"
	const child = "{\"Action\":\"pass\",\"Test\":\"TestModelCounterexamples/early\"}\n"
	want := []string{"ModelCounterexamples", "ModelCounterexamples/early"}
	if err := checkReplays(strings.NewReader(child+parent), want, nil); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"", parent, child, strings.Replace(child, "pass", "skip", 1) + parent, parent + "{"} {
		if err := checkReplays(strings.NewReader(data), want, nil); err == nil {
			t.Errorf("accepted incomplete replay %q", data)
		}
	}
	failed := errors.New("go test failed")
	if err := checkReplays(strings.NewReader(child+parent), want, failed); !errors.Is(err, failed) {
		t.Fatalf("lost test failure: %v", err)
	}
}
