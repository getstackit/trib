package engine

import (
	"encoding/json"
	"errors"

	"github.com/getstackit/trib/internal/protocol"
)

// SentJob is a job on its way to a worker.
type SentJob struct {
	Previous string             `json:"previous,omitempty"`
	ID       string             `json:"id"`
	Since    string             `json:"since,omitempty"`
	Doubts   bool               `json:"doubts,omitempty"`
	Prints   bool               `json:"prints,omitempty"` // somebody may want to see what it prints
	Calls    bool               `json:"calls,omitempty"`  // the worker can say how it goes in several calls
	Job      protocol.WorkerJob `json:"job"`
	// Question is there instead of a job, only for workers that offer a merge tool.
	Question *SentQuestion `json:"question,omitempty"`
}

func (j Job) wire() protocol.WorkerJob {
	w := protocol.WorkerJob{Check: j.Check, Command: j.Command, Commit: j.Commit, Files: j.Files,
		Env: j.Env, Kind: j.Kind, Began: j.Began, Rank: j.Rank, Aside: j.Aside, Limit: j.Limit}
	if step, ok := j.step(); ok {
		w.Step, w.StepStage, w.Secrets, w.Gives = true, step.Stage, step.Secrets, step.Gives
	} else if check, ok := j.check(); ok {
		w.Packs, w.NoDepot = check.Packs, check.NoDepot
		w.Keep, w.Once, w.Forget = check.Keep, check.Once, check.Forget
		w.Tests, w.Muted, w.CheckSecrets = check.Tests, check.Muted, check.Secrets
	}
	return w
}

func (sent SentJob) execution() Job {
	w := sent.Job
	command := jobCommand{Check: w.Check, Command: w.Command, Commit: w.Commit, Files: w.Files,
		Env: w.Env, Kind: w.Kind, Began: w.Began, Rank: w.Rank, Aside: w.Aside, Limit: w.Limit, Since: sent.Since}
	// Even a contradictory legacy message cannot give a step retry options
	// or a check access to a step's secrets.
	if w.Step {
		return StepJob{jobCommand: command, Stage: w.StepStage, Secrets: w.Secrets, Gives: w.Gives}.scheduled()
	}
	return CheckJob{jobCommand: command, previous: sent.Previous, Secrets: w.CheckSecrets, Packs: w.Packs, NoDepot: w.NoDepot, Keep: w.Keep, Once: w.Once, Forget: w.Forget, Tests: w.Tests, Muted: w.Muted}.scheduled()
}

// Older workers send two flags for one outcome. Keep those flags at the
// wire boundary so a confirmed failure can never count as a pass.
type resultFields Result
type workerResult struct {
	Passed bool
	Twice  bool
	resultFields
}

func (r Result) MarshalJSON() ([]byte, error) {
	return json.Marshal(workerResult{r.Passed(), r.outcome == jobFailedTwice, resultFields(r)})
}

func (r *Result) UnmarshalJSON(data []byte) error {
	*r = Result{}
	var w workerResult
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	if w.Passed && w.Twice {
		return errors.New("a job cannot both pass and fail twice")
	}
	*r = Result(w.resultFields)
	r.outcome = outcomeOf(w.Passed)
	if w.Twice {
		r.outcome = jobFailedTwice
	}
	return nil
}
