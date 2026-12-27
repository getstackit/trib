package adapter

import "context"

// ObstaclesRequest asks what on the forge would keep trib from landing work on Target, with
// the login that the adapter has.
type ObstaclesRequest struct {
	Version int    `json:"version"`
	Ask     string `json:"ask"`
	Remote  string `json:"remote"`
	Target  string `json:"target"`
}

type ObstaclesAnswer struct {
	Obstacles []Obstacle `json:"obstacles"` // empty if there are none
}

// Obstacle is a setting of the forge that gets in the way.
type Obstacle struct {
	What string `json:"what"`          // for a person, such as "main requires a pull request"
	URL  string `json:"url,omitempty"` // where to change that
	// Refuses says that the forge won't take what trib lands. Others only compete with it.
	Refuses bool `json:"refuses,omitempty"`
}

func (ObstaclesAnswer) needs() string { return "obstacles" }
func (ObstaclesAnswer) check() error  { return nil }

// ForgeWithObstacles adds that question to ForgeWithStatus.
func ForgeWithObstacles(pulls func(context.Context, PullsRequest) (PullsAnswer, error), news func(context.Context, NewsRequest) (NewsAnswer, error), status func(context.Context, StatusRequest) (StatusAnswer, error), obstacles func(context.Context, ObstaclesRequest) (ObstaclesAnswer, error)) {
	run(func(ctx context.Context) error {
		return oneOf(ctx, on("pulls", pulls), on("news", news), on("status", status), on("obstacles", obstacles))
	})
}
