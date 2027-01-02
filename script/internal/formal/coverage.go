package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// A fault must break a safety invariant that the normal run actually
// checks. Conversely every configured safety invariant needs a fault.
func coverage(cfg string, cases []mutation) error {
	invariants := map[string]bool{}
	reading := false
	for line := range strings.Lines(cfg) {
		text, _, _ := strings.Cut(line, "\\*")
		for word := range strings.FieldsSeq(text) {
			switch word {
			case "INVARIANT", "INVARIANTS":
				reading = true
			case "SPECIFICATION", "INIT", "NEXT", "PROPERTY", "PROPERTIES", "CONSTANT", "CONSTANTS", "CHECK_DEADLOCK":
				reading = false
			default:
				if reading {
					invariants[word] = false
				}
			}
		}
	}
	if len(invariants) == 0 {
		return errors.New("no safety invariants")
	}
	seen := map[string]bool{"none": true, "witness": true}
	for _, m := range cases {
		if seen[m.fault] {
			return fmt.Errorf("duplicate or reserved fault %q", m.fault)
		}
		seen[m.fault] = true
		if _, ok := invariants[m.invariant]; !ok {
			return fmt.Errorf("fault %s targets unchecked invariant %s", m.fault, m.invariant)
		}
		invariants[m.invariant] = true
	}
	for name, covered := range invariants {
		if !covered {
			return fmt.Errorf("no fault exercises invariant %s", name)
		}
	}
	return nil
}

// go test can exit successfully when a test is skipped or the -run
// expression matches nothing. Require a pass for each named schedule.
func checkReplays(data io.Reader, want []string, runErr error) error {
	dec := json.NewDecoder(data)
	passed := map[string]bool{}
	for {
		var event struct{ Action, Test, Output string }
		err := dec.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("reading Go replay results: %w", err)
		}
		if event.Action == "pass" {
			passed[event.Test] = true
		}
		if event.Test == "" || runErr != nil {
			fmt.Print(event.Output)
		}
	}
	if runErr != nil {
		return runErr
	}
	for _, name := range want {
		if !passed["Test"+name] {
			return fmt.Errorf("missing or skipped Go replay Test%s", name)
		}
	}
	return nil
}
