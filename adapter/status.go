package adapter

import "context"

// StatusRequest publishes a short summary for the tip of a pull request. It cannot approve work.
type StatusRequest struct {
	Version     int    `json:"version"`
	Ask         string `json:"ask"`
	Remote      string `json:"remote"`
	Target      string `json:"target"`
	Commit      string `json:"commit"`
	State       string `json:"state"`
	Description string `json:"description"`
	URL         string `json:"url"`
	// Number identifies the pull request when known. ApprovedBy names its approvers for display.
	Number     int    `json:"number,omitempty"`
	ApprovedBy string `json:"approved_by,omitempty"`
	// Place is where the work is, if the forge can show more than State.
	Place string `json:"place,omitempty"`
	// Details are for whoever wants to know more than Description says, in plain lines.
	Details string `json:"details,omitempty"`
}

// The places that work can be in.
const (
	PlaceOutside  = "outside"  // nobody has queued it
	PlaceApproval = "approval" // it waits for a person, in the queue or outside
	PlaceLine     = "line"     // it waits for its turn, or for other work
	PlaceChecks   = "checks"   // its checks are running
	PlaceBack     = "back"     // trib handed it back
	PlaceLanded   = "landed"
)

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
