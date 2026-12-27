package engine

import (
	"context"
	"os"
	"slices"
	"strings"
)

// AttachPasses runs inside Git's commit-msg hook. Match the index Git chose
// for this commit, even for pathspec commits, before Git signs the message.
func (t *Trib) AttachPasses(ctx context.Context, branch, file string) error {
	history, err := t.repo.remembered()
	if err != nil || len(history.passed) == 0 {
		return nil
	}
	repo := t.repo.commands()
	tree, err := repo.WriteTree(ctx)
	if err != nil {
		return err
	}
	if tree == os.Getenv("TRIB_COMMIT_TREE") {
		return nil
	}
	cfg, err := t.repo.config(tree)
	if err != nil || cfg.Stages[0].Environment != "" {
		return nil
	}
	head, err := t.repo.commit("HEAD")
	if err != nil {
		return nil
	}
	candidate, err := repo.Run(ctx, "-c", "commit.gpgSign=false", "commit-tree", tree, "-p", head, "-m", "trib: staged files")
	if err != nil {
		return err
	}
	t.mutes.of(branch)
	proofs := t.cachedTrailers(cfg, cfg.Stages[0], history, candidate, "")
	if len(proofs) == 0 {
		return nil
	}
	message, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	content, err := repo.Input(ctx, string(message), "stripspace", "--strip-comments")
	if err != nil || strings.TrimSpace(content) == "" {
		return err
	}
	have := parseTrailers(content)
	args := []string{"interpret-trailers", "--in-place"}
	for _, line := range proofs {
		e := parseTrailers(line)
		if len(e) != 1 || slices.ContainsFunc(have, func(p evidence) bool {
			return p.key == e[0].key && p.check == e[0].check && p.on == e[0].on && slices.Equal(p.muted, e[0].muted)
		}) {
			continue
		}
		args = append(args, "--trailer", line)
	}
	if len(args) == 2 {
		return nil
	}
	_, err = repo.Run(ctx, append(args, "--", file)...)
	return err
}
