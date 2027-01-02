package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// TLC represents an edge as [[index, state], action, [index, state]].
// Compare complete states before projecting away fields the Go fixtures don't observe.
type object = map[string]any
type edge struct {
	before, after object
	name          string
	context       object
}
type schedule struct {
	Fault   string
	Actions []string
	Failure *int  `json:",omitempty"`
	Needed  []int `json:",omitempty"`
}

func linearEdges(data []byte) ([]edge, error) {
	var dump struct{ Counterexample struct{ Action [][]any } }
	if err := json.Unmarshal(data, &dump); err != nil {
		return nil, err
	}
	type node struct {
		index int
		state object
	}
	parse := func(raw any) (node, error) {
		a, ok := raw.([]any)
		if !ok || len(a) != 2 {
			return node{}, errors.New("invalid TLC node")
		}
		n, _ := a[0].(float64)
		state, _ := a[1].(object)
		if n < 1 || n != float64(int(n)) || state == nil {
			return node{}, errors.New("invalid TLC state")
		}
		return node{int(n), state}, nil
	}
	rows := dump.Counterexample.Action
	if len(rows) == 0 {
		return nil, errors.New("empty counterexample")
	}
	edges := make([]edge, len(rows))
	for _, row := range rows {
		if len(row) != 3 {
			return nil, errors.New("invalid TLC edge")
		}
		from, err := parse(row[0])
		if err != nil {
			return nil, err
		}
		to, err := parse(row[2])
		if err != nil {
			return nil, err
		}
		action, _ := row[1].(object)
		name, _ := action["name"].(string)
		context, _ := action["context"].(object)
		if name == "" || from.index > len(rows) || to.index != from.index+1 || edges[from.index-1].name != "" {
			return nil, fmt.Errorf("expected a linear trace at state %d", from.index)
		}
		edges[from.index-1] = edge{from.state, to.state, name, context}
	}
	for i := 1; i < len(edges); i++ {
		if !reflect.DeepEqual(edges[i-1].after, edges[i].before) {
			return nil, fmt.Errorf("expected a linear trace at state %d", i+1)
		}
	}
	return edges, nil
}

func project(model, fault, invariant string, edges []edge) (schedule, error) {
	s := schedule{Fault: fault}
	if len(edges) == 0 {
		return s, errors.New("empty counterexample")
	}
	var err error
	switch model {
	case "Depot":
		for _, e := range edges {
			switch e.name {
			case "Restart", "Expire", "Evict", "ReadIndex", "Restore":
				s.Actions = append(s.Actions, e.name)
			case "Probe", "Lookup", "SlowRenew", "Stage", "Publish", "Abandon":
				w := e.context["w"]
				if w != float64(1) && w != float64(2) {
					return s, fmt.Errorf("missing Depot worker in %s %v", e.name, e.context)
				}
				s.Actions = append(s.Actions, fmt.Sprintf("%s%v", e.name, w))
			default:
				return s, fmt.Errorf("unsupported Depot action %s", e.name)
			}
		}
	case "Resize", "Publication", "Continuity", "Review":
		for _, e := range edges {
			s.Actions = append(s.Actions, e.name)
		}
	case "Landing":
		err = s.landing(edges, invariant)
	case "Disproof":
		err = s.disproof(edges, invariant)
	case "Quarantine":
		err = s.quarantine(edges)
	case "Rollout":
		err = s.rollout(edges)
	case "Evidence":
		err = s.evidence(edges)
	case "Deployment":
		err = s.deployment(edges)
	case "Takeover":
		if invariant == "Silence" {
			n := len(edges)
			if n != 5 || edges[n-2].name != "Timeout" || edges[n-1].name != "Compact" {
				return s, errors.New("expected a timeout before compaction")
			}
			err = s.takeover(edges[:n-2])
			s.Actions = append(s.Actions, "Timeout", "Compact")
		} else {
			err = s.takeover(edges)
		}
	case "Hotfix":
		err = s.hotfix(edges)
	default:
		err = fmt.Errorf("unknown model %s", model)
	}
	return s, err
}

func (s *schedule) disproof(edges []edge, invariant string) error {
	// A model step inside flush or openStage cannot be interrupted in Go.
	pairs := map[string]string{"Stage": "Publish", "Prepare": "Retire", "Restart": "ReadProgress"}
	failure := 0
	for _, e := range edges {
		if n := len(s.Actions); n > 0 && pairs[s.Actions[n-1]] != "" {
			if pairs[s.Actions[n-1]] != e.name {
				return fmt.Errorf("cannot replay %s after %s", e.name, s.Actions[n-1])
			}
			s.Actions[n-1] += "/" + e.name
		} else {
			s.Actions = append(s.Actions, e.name)
		}
		if e.name == "Fail" {
			k, ok := e.context["k"].(float64)
			if !ok {
				return errors.New("missing failure key")
			}
			failure = int(k)
		}
	}
	if pairs[s.Actions[len(s.Actions)-1]] != "" || slices.Contains(s.Actions, "Retry") {
		return errors.New("incomplete publication or retry inside a Go operation")
	}
	last := edges[len(edges)-1].after
	var needed any
	switch invariant {
	case "Bounded":
		return nil
	case "Recorded":
		needed = last["needed"]
	case "Refreshed", "Survives", "Retired":
		who := map[string]string{"Refreshed": "old", "Survives": "reader", "Retired": "reader"}[invariant]
		state, _ := last[who].(object)
		needed = state["due"]
	}
	keys, ok := needed.([]any)
	if !ok || len(keys) == 0 && invariant != "Retired" {
		return errors.New("missing outstanding keys")
	}
	for _, k := range keys {
		if k != float64(1) && k != float64(2) {
			return errors.New("unexpected outstanding key")
		}
		s.Needed = append(s.Needed, int(k.(float64)))
	}
	slices.Sort(s.Needed)
	s.Failure = &failure
	return nil
}

func (s *schedule) quarantine(edges []edge) error {
	breaks, crashes := 0, 0
	for i := 0; i < len(edges); i++ {
		e := edges[i]
		action := e.name
		switch action {
		case "Inspect":
			local, _ := e.after["local"].(object)
			if i+1 >= len(edges) || edges[i+1].name != "Plan" || local["pc"] == nil {
				return errors.New("interruption inside inspection")
			}
			i++
			action = "Sort"
			if local["pc"] == "retry" {
				if i+1 >= len(edges) || edges[i+1].name != "Push" {
					return errors.New("interruption inside repair")
				}
				i++
				action = "Repair"
			}
		case "Push":
			local, _ := e.before["local"].(object)
			if local["pc"] != "restore" {
				return errors.New("unexpected repair push")
			}
			action = "PutBack"
		case "Break":
			breaks++
		case "Crash":
			crashes++
		case "Notify", "Resume":
		default:
			return fmt.Errorf("unsupported action %s", action)
		}
		s.Actions = append(s.Actions, action)
	}
	if breaks < 1 || breaks > 2 || crashes > 1 {
		return errors.New("expected Quarantine.fast bounds")
	}
	return nil
}

func workers(state object, field string) []object {
	list, _ := state[field].([]any)
	var result []object
	for _, item := range list {
		w, ok := item.(object)
		if !ok {
			return nil
		}
		result = append(result, w)
	}
	return result
}

func (s *schedule) landing(edges []edge, invariant string) error {
	var steps []string
	for _, e := range edges {
		name := e.name
		switch name {
		case "Prepare", "Submit":
			i, _ := e.context["i"].(float64)
			suffix := map[float64]string{1: "A", 2: "Again", 3: "B"}[i]
			if suffix == "" {
				return errors.New("unknown client")
			}
			name += suffix
		case "Scan", "Check", "Cleanup":
			w := workers(e.before, "workers")
			if len(w) != 1 {
				return errors.New("expected a single landing watcher")
			}
			name, _ = w[0]["pc"].(string)
		}
		steps = append(steps, name)
	}
	if invariant == "Once" {
		// Both clients read the empty marker slot. The second publish
		// can still succeed after the first landing empties it again.
		const land = "idle branch readA markers check guard leases leaseB Push"
		if !slices.Equal(steps, strings.Fields("PrepareA PrepareAgain SubmitA PrepareB SubmitB "+land+" SubmitAgain "+land)) {
			return fmt.Errorf("unexpected resubmission: %v", steps)
		}
		s.Actions = []string{"SubmitPair", "LandPair", "ResubmitAndScan"}
		return nil
	}
	if invariant == "Prerequisite" {
		// The second marker alone was selected before B reached the base.
		if !slices.Equal(steps, []string{"PrepareAgain", "SubmitAgain", "idle", "branch", "readA", "markers"}) {
			return fmt.Errorf("unexpected ordered selection: %v", steps)
		}
		s.Actions = []string{"PrepareOrdered", "SubmitA", "ReadMain", "ReadBranches", "ReadMarkers", "Hold"}
		return nil
	}
	scan := slices.Index(steps, "markers")
	if scan < 0 {
		return errors.New("no marker scan")
	}
	prepared := 0
	for _, step := range steps[:scan] {
		switch step {
		case "idle":
			step = "ReadMain"
		case "branch":
			step = "ReadBranches"
		case "readA":
			step = "ReadMarkers"
		case "PrepareA", "PrepareB":
			prepared++
		case "SubmitA", "SubmitB", "PrepareAgain", "External", "Rewrite":
		default:
			return fmt.Errorf("unsupported Landing observation %s", step)
		}
		s.Actions = append(s.Actions, step)
	}
	if prepared != 1 || s.Actions[len(s.Actions)-1] != "ReadMarkers" {
		return errors.New("expected a single-request scan")
	}
	// The fixture can replace a marker after confirmation or inside the push.
	tail := steps[scan+1:]
	switch {
	case slices.Equal(tail, strings.Fields("confirm delete")):
		s.Actions = append(s.Actions, "Clean")
	case slices.Equal(tail, strings.Fields("confirm SubmitAgain delete")):
		s.Actions = append(s.Actions, "ReplaceDuringClean")
	case slices.Equal(tail, strings.Fields("check guard leases leaseB Push")):
		s.Actions = append(s.Actions, "Check", "Publish")
	case slices.Equal(tail, strings.Fields("check guard leases SubmitAgain leaseB Push")):
		s.Actions = append(s.Actions, "Check", "ReplaceDuringPublish")
	default:
		return fmt.Errorf("cannot interrupt the watcher at %v", tail)
	}
	if invariant == "NoSilentLoss" {
		s.Fault = map[string]string{"Clean": "partial", "ReplaceDuringClean": "cleanup"}[s.Actions[len(s.Actions)-1]]
		if s.Fault == "" {
			return errors.New("expected cleanup race")
		}
	}
	return nil
}

// Only one watcher changes its local state at each step.
func actor(e edge, field, model string) (int, object, object, error) {
	old, next := workers(e.before, field), workers(e.after, field)
	if len(old) != 2 || len(next) != 2 {
		return 0, nil, nil, fmt.Errorf("expected two %s workers", model)
	}
	a, b := reflect.DeepEqual(old[0], next[0]), reflect.DeepEqual(old[1], next[1])
	if a == b {
		return 0, nil, nil, errors.New("ambiguous worker transition")
	}
	i := 0
	if a {
		i = 1
	}
	return i + 1, old[i], next[i], nil
}

func (s *schedule) rollout(edges []edge) error {
	for _, e := range edges {
		name := e.name
		switch name {
		case "Next":
			i, old, next, err := actor(e, "workers", "rollout")
			if err != nil {
				return err
			}
			transition := fmt.Sprint(old["pc"], " ", next["pc"])
			switch {
			case transition == "idle ready":
				name = fmt.Sprintf("Read%d", i)
			case transition == "ready start":
				name = fmt.Sprintf("Claim%d", i)
			case transition == "start result":
				n := len(s.Actions)
				if n == 0 || s.Actions[n-1] != fmt.Sprintf("Claim%d", i) {
					return errors.New("interruption inside rollOut")
				}
				s.Actions = s.Actions[:n-1]
				name = fmt.Sprintf("Start%d", i)
			case i != 1:
				return errors.New("unexpected second worker after release")
			case transition == "result idle" && e.after["phase"] == "ready":
				name = "Collect"
			case transition == "result idle" && e.after["phase"] == "confirm":
				name = "Finish"
			case transition == "result idle" && e.after["phase"] == "unknown":
				name = "Timeout"
			case transition == "idle confirm":
				name = "ReadResult"
			case transition == "confirm publish" && next["match"] == false:
				name = "ObserveOld"
			case transition == "publish idle":
				name = "Publish"
			default:
				return fmt.Errorf("unsupported rollout transition %s", transition)
			}
		case "Retry":
			if e.context["auto"] != true {
				return errors.New("unsupported manual retry")
			}
			name = "Automatic"
		case "ChangePlan", "Refuse":
		default:
			return fmt.Errorf("unsupported Rollout action %s", name)
		}
		s.Actions = append(s.Actions, name)
	}
	// rollOut collects the previous result and starts the next step
	// in one call. Reject a trace that interrupts that call.
	if i := slices.Index(s.Actions, "Collect"); i >= 0 {
		if i+3 > len(s.Actions) || !slices.Equal(s.Actions[i:i+3], []string{"Collect", "Read1", "Start1"}) {
			return fmt.Errorf("cannot split rollOut at %v", s.Actions[i:])
		}
		s.Actions = slices.Replace(s.Actions, i, i+3, "NextStep")
	}
	if slices.Contains(s.Actions, "Claim1") || slices.Contains(s.Actions, "Claim2") {
		return errors.New("incomplete claim")
	}
	return nil
}

func (s *schedule) evidence(edges []edge) error {
	initial := edges[0].before
	if initial["worker"] != "linux" || initial["anywhere"] != false {
		return errors.New("expected local-only evidence")
	}
	source := map[string]string{"commit linux": "Local", "commit mac": "Elsewhere", "preview linux": "Preview"}[fmt.Sprint(initial["source"], " ", initial["on"])]
	if source == "" {
		return errors.New("unsupported evidence source")
	}
	s.Actions = []string{source}
	for _, e := range edges {
		name := e.name
		switch name {
		case "Rebatch":
			target, _ := e.after["target"].([]any)
			switch {
			case slices.Equal(target, []any{0.0, 0.0, 0.0, 1.0}):
				name = "Unrelated"
			case slices.Equal(target, []any{0.0, 0.0, 1.0, 1.0}):
				name = "Parameter"
			case slices.Equal(target, []any{1.0, 0.0, 0.0, 1.0}):
				name = "File"
			default:
				return errors.New("unsupported evidence target")
			}
		case "Retry":
			clean, _ := e.after["clean"].(string)
			name = map[string]string{"muted": "Muted", "otherInputs": "OtherInputs"}[clean]
		case "Deliver", "Plan", "Disprove", "Use":
		default:
			return fmt.Errorf("unsupported Evidence action %s", name)
		}
		if name == "" {
			return fmt.Errorf("unsupported Evidence transition %s", e.name)
		}
		s.Actions = append(s.Actions, name)
	}
	return nil
}

// Collapse only adjacent steps the fixture can run in one call. Try the
// longest groups first because a claim can include recovery.
type group struct{ steps, action string }

func (s *schedule) grouped(steps []string, groups []group) error {
	for len(steps) > 0 {
		matched := false
		for _, g := range groups {
			fields := strings.Fields(g.steps)
			if len(steps) >= len(fields) && slices.Equal(steps[:len(fields)], fields) {
				s.Actions = append(s.Actions, g.action)
				steps = steps[len(fields):]
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("cannot interrupt %s at %v", s.Fault, steps)
		}
	}
	return nil
}

func (s *schedule) takeover(edges []edge) error {
	first := "repair"
	if s.Fault == "retain" {
		first = "land"
	}
	var steps []string
	for _, e := range edges {
		i, old, next, err := actor(e, "local", "takeover")
		if err != nil {
			return err
		}
		if e.name == "Plan" {
			old = next
		}
		if e.name != "Recover" && old["kind"] != []string{first, "claim"}[i-1] {
			return fmt.Errorf("unsupported takeover operation %v", old["kind"])
		}
		steps = append(steps, fmt.Sprintf("%s%d", e.name, i))
	}
	if first == "land" {
		return s.grouped(steps, []group{
			{"Plan1", "PlanLand"}, {"Read2", "ReadNew"}, {"Allow2 Publish2", "Claim"},
			{"Read1", "ReadOld"}, {"Allow1 Publish1", "Land"},
		})
	}
	return s.grouped(steps, []group{
		{"Plan1", "PlanRepair"}, {"Read1", "ReadOld"}, {"Read2", "ReadNew"},
		{"Allow2 Publish2 Recover2", "ClaimAndRestore"}, {"Allow1 Publish1", "Repair"},
		{"Allow2 Publish2", "Claim"}, {"Allow1 Read2 Publish1", "ReadDuringRepair"},
	})
}

func (s *schedule) hotfix(edges []edge) error {
	var steps []string
	var began any
	for _, e := range edges {
		switch e.name {
		case "Ask":
			ask, _ := e.after["asked"].(object)
			if ask["from"] != float64(0) || ask["target"] != float64(1) {
				return errors.New("expected a promotion from the first version to the second")
			}
		case "Begin":
			// It only reads the tag, so it may as well have begun later if that is the same.
			began = e.before["tag"]
			continue
		case "ReadPromotions":
			if began == nil || began != e.before["tag"] {
				return errors.New("the environment changed during the checks")
			}
			steps = append(steps, "Begin")
		}
		steps = append(steps, e.name)
	}
	// Both tasks can only be interrupted once they are about to push.
	return s.grouped(steps, []group{
		{"Begin ReadPromotions ReadTag", "Check"}, {"Land", "Land"}, {"Ask", "Ask"},
		{"ReadReport Review", "Consider"}, {"Answer", "Answer"}, {"Deploy", "Deploy"}, {"Finish", "Finish"},
	})
}

func (s *schedule) deployment(edges []edge) error {
	fast, _ := edges[0].before["fast"].([]any)
	var passes []float64
	for _, v := range fast {
		n, ok := v.(float64)
		if !ok {
			return errors.New("invalid fast pass")
		}
		passes = append(passes, n)
	}
	slices.Sort(passes)
	var first string
	switch {
	case slices.Equal(passes, []float64{0, 2}):
		first = "SkipMiddle"
	case slices.Equal(passes, []float64{0, 1, 2}):
		first = "PassAll"
	default:
		return errors.New("expected three commits with an optional middle pass")
	}
	steps := []string{first}
	transitions := map[string]string{"idle check": "Begin", "check confirm": "Check", "confirm archive": "Confirm", "archive push": "Archive", "push idle": "Publish"}
	for _, e := range edges {
		name := e.name
		switch name {
		case "Next":
			a, b := workers(e.before, "local"), workers(e.after, "local")
			if len(a) != 1 || len(b) != 1 {
				return errors.New("expected one verifier")
			}
			name = transitions[fmt.Sprint(a[0]["pc"], " ", b[0]["pc"])]
		case "Change":
			name = fmt.Sprint("Site", e.after["site"])
		case "Request":
			ask, _ := e.after["ask"].(object)
			if ask["from"] != float64(0) {
				return errors.New("unexpected promotion source")
			}
			target, _ := ask["target"].(float64)
			name = map[float64]string{1: "AskMiddle", 2: "AskLatest"}[target]
		case "ObserveProd":
			if e.after["prod"] != float64(2) {
				return errors.New("unexpected production commit")
			}
			name = "ProductionLatest"
		case "ReadPass", "Review", "Accept", "StartDeploy":
		default:
			return fmt.Errorf("unsupported Deployment action %s", name)
		}
		steps = append(steps, name)
	}
	groups := []group{{"Check Confirm Archive Publish", "Verify"}, {"Check Confirm Site1 Archive Publish", "VerifyThenRollBack"}, {"ReadPass Review Accept", "Consider"}}
	for step := range strings.FieldsSeq("SkipMiddle PassAll StartDeploy Begin Site0 Site1 Site2 AskMiddle AskLatest ProductionLatest") {
		groups = append(groups, group{step, step})
	}
	return s.grouped(steps, groups)
}
