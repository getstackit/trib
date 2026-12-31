package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/setup"
)

var errInitCanceled = errors.New("setup canceled")

type initPrompts struct {
	ctx context.Context
	in  *bufio.Reader
	out io.Writer
}

func (p initPrompts) ask(question string) (string, error) {
	fmt.Fprint(p.out, question)
	// Main catches Ctrl-C. Leave a blocked terminal read when the command exits.
	done := make(chan struct{})
	var answer string
	var err error
	go func() {
		answer, err = p.in.ReadString('\n')
		close(done)
	}()
	select {
	case <-p.ctx.Done():
		return "", p.ctx.Err()
	case <-done:
	}
	answer = strings.TrimSpace(answer)
	if errors.Is(err, io.EOF) || strings.EqualFold(answer, "q") {
		return "", errInitCanceled
	}
	return answer, err
}

func (p initPrompts) destination(root string) (local, shared bool, err error) {
	if _, err := os.Lstat(filepath.Join(root, config.File)); !os.IsNotExist(err) {
		return false, false, err // only missing project skills can be added
	}
	fmt.Fprintf(p.out, "Set up TRIB in %s\n\n", filepath.Base(root))
	fmt.Fprintln(p.out, "  1  Just me         Keep checks private to this clone and its worktrees.")
	fmt.Fprintln(p.out, "  2  Project         Add trib.yaml and instructions for coding agents.")
	fmt.Fprintln(p.out, "  3  Shared workers  Also prepare tools for an existing TRIB service.")
	for {
		answer, err := p.ask("\nChoose a setup [1] or q to quit: ")
		if err != nil {
			return false, false, err
		}
		switch answer {
		case "", "1":
			return true, false, nil
		case "2":
			return false, false, nil
		case "3":
			return false, true, nil
		}
		fmt.Fprintln(p.out, "Enter 1, 2 or 3.")
	}
}

func (p initPrompts) checks(found []setup.Check) ([]setup.Check, error) {
	if len(found) == 0 {
		fmt.Fprintln(p.out, "\nNo checks detected. Enter the command you use to test this project.")
	} else {
		fmt.Fprintln(p.out, "\nDetected checks")
		for i, c := range found {
			fmt.Fprintf(p.out, "  %d  %-12s %s\n", i+1, c.Name, setup.FirstLine(c.Run))
		}
		for {
			answer, err := p.ask("\nWhich checks? Comma-separated numbers or c for a custom command [all]: ")
			if err != nil {
				return nil, err
			}
			if answer == "" || answer == "all" {
				return found, nil
			}
			if answer == "c" {
				break
			}
			if checks := selectChecks(found, answer); len(checks) > 0 {
				return checks, nil
			}
			fmt.Fprintln(p.out, "Use the numbers shown above, each at most once.")
		}
	}
	for {
		command, err := p.ask("Test command (q to quit): ")
		if err != nil {
			return nil, err
		}
		if command != "" {
			return []setup.Check{{Name: "test", Run: command}}, nil
		}
	}
}

func selectChecks(found []setup.Check, answer string) []setup.Check {
	var selected []setup.Check
	seen := make(map[int]bool)
	for field := range strings.SplitSeq(answer, ",") {
		i, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil || i < 1 || i > len(found) || seen[i] {
			return nil
		}
		seen[i] = true
		selected = append(selected, found[i-1])
	}
	return selected
}

func (p initPrompts) confirm(names []string, yaml []byte) error {
	fmt.Fprintln(p.out, "\nFiles to create")
	for _, name := range names {
		fmt.Fprintln(p.out, " ", name)
	}
	if len(yaml) > 0 {
		fmt.Fprintf(p.out, "\n%s", yaml)
	}
	question := "\nCreate these files? [Y/n] "
	if len(names) == 1 {
		question = "\nCreate this file? [Y/n] "
	}
	for {
		answer, err := p.ask(question)
		if err != nil {
			return err
		}
		switch strings.ToLower(answer) {
		case "", "yes", "y":
			return p.ctx.Err()
		case "no", "n":
			return errInitCanceled
		}
		fmt.Fprintln(p.out, "Enter y or n.")
	}
}
