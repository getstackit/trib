package adapter

import "context"

// StatusRequest publishes a short summary for a branch tip. It cannot approve work.
type StatusRequest struct {
	Version     int    `json:"version"`
	Ask         string `json:"ask"`
	Remote      string `json:"remote"`
	Target      string `json:"target"`
	Commit      string `json:"commit"`
	State       string `json:"state"`
	Description string `json:"description"`
	URL         string `json:"url"`
}

type StatusAnswer struct {
	Sent bool `json:"sent"`
}

func (StatusAnswer) needs() string { return "sent" }
func (StatusAnswer) check() error  { return nil }

// ForgeWithStatus adds optional progress reports to ForgeWithNews.
func ForgeWithStatus(pulls func(context.Context, PullsRequest) (PullsAnswer, error), news func(context.Context, NewsRequest) (NewsAnswer, error), status func(context.Context, StatusRequest) (StatusAnswer, error)) {
	run(func(ctx context.Context) error {
		return oneOf(ctx, on("pulls", pulls), on("news", news), on("status", status))
	})
}
