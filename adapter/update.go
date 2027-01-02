package adapter

import (
	"context"
	"os"
)

// UpdateRequest checks the host's own release. Only a nonempty Apply authorizes
// a deployment, and then only of that exact version.
type UpdateRequest struct {
	Version int    `json:"version"`
	Ask     string `json:"ask"`
	Current string `json:"current"`
	Apply   string `json:"apply,omitempty"`
}

// UpdateAnswer has an empty Latest when there is no newer stable release.
type UpdateAnswer struct {
	Latest   string `json:"latest"`
	Notes    string `json:"notes,omitempty"`
	Guide    string `json:"guide,omitempty"`
	CanApply bool   `json:"can_apply,omitempty"`
}

func (UpdateAnswer) needs() string { return "latest" }
func (a UpdateAnswer) check() error {
	if a.Latest == "" {
		return nil
	}
	if err := checkWeb(a.Notes); err != nil {
		return err
	}
	return checkWeb(a.Guide)
}

// Update runs a host update adapter.
func Update(answer func(context.Context, UpdateRequest) (UpdateAnswer, error)) {
	run(func(ctx context.Context) error { return serve(ctx, os.Stdin, os.Stdout, "update", answer) })
}
