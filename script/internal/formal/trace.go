package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// Refuse to silently drop new observations from a simulation.
func observations(dir, name string, data any) error {
	file, err := os.Open(filepath.Join(dir, name+".json"))
	if err != nil {
		return err
	}
	defer file.Close()
	dec := json.NewDecoder(file)
	dec.DisallowUnknownFields()
	return dec.Decode(data)
}

// Replay and Handoff search for one matching history. The other models must
// be able to take every step of every trace.
func (r runner) match(dir, model string, rows any, reject string) error {
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "trace.json"), data, 0600); err != nil {
		return err
	}
	search := model == "Replay" || model == "Handoff"
	expected := ""
	if reject == "" {
		fmt.Println(model, "match")
		if search {
			expected = "Unmatched"
		}
	} else {
		fmt.Println(model, "reject", reject)
		if !search {
			expected = "Allowed"
		}
	}
	if _, err := r.check(dir, model, mutation{invariant: expected}, false, true); err != nil {
		if search {
			fmt.Fprintln(os.Stderr, string(data))
		} else {
			var list []json.RawMessage
			if json.Unmarshal(data, &list) == nil {
				for i, row := range list {
					fmt.Fprintf(os.Stderr, "index %d: %s\n", i+1, row)
				}
			}
		}
		return err
	}
	return nil
}

type deploymentRow struct {
	Kind, ID     string
	From, Target int
	Past         []int
}
type deploymentTrace struct {
	Seed uint64
	Rows []deploymentRow
}

func (r runner) deployment(dir string) error {
	for _, m := range []mutation{{"none", ""}, {"split", "Consistent"}} {
		cfg := fmt.Sprintf("INIT Init\nNEXT Next\nCONSTANT Fault = %q\nINVARIANT Consistent\n", m.fault)
		if err := os.WriteFile(filepath.Join(dir, "Completion.cfg"), []byte(cfg), 0600); err != nil {
			return err
		}
		fmt.Println("Completion", m.fault)
		if _, err := r.check(dir, "Completion", m, false, true); err != nil {
			return err
		}
	}
	var traces []deploymentTrace
	if err := observations(dir, "deployment", &traces); err != nil {
		return err
	}
	if len(traces) == 0 {
		return errors.New("no deployment traces")
	}
	if err := r.match(dir, "Promotion", traces, ""); err != nil {
		return err
	}
	rows := traces[0].Rows
	passed := map[int]bool{}
	latest, rollback := 0, -1
	for i, row := range rows {
		if row.Kind == "stage" {
			passed[row.Target] = true
			latest = max(latest, row.Target)
		}
		if rollback < 0 && row.Kind == "accept" && row.Target < row.From {
			rollback = i
		}
	}
	skipped := 0
	for passed[skipped] {
		skipped++
	}
	if rollback < 0 || skipped >= latest || !slices.ContainsFunc(rows[rollback+1:], func(row deploymentRow) bool { return row.Kind == "prod" && row.Target == rows[rollback].Target }) {
		return errors.New("expected a rollback and a skipped staging pass in the first simulation")
	}
	for _, fault := range []string{"archive", "from", "skipped"} {
		trace := traces[0]
		trace.Rows = slices.Clone(rows)
		for i, row := range rows {
			if fault == "archive" && len(row.Past) > 0 {
				trace.Rows[i].Past = []int{}
				break
			}
			if row.ID == rows[rollback].ID {
				switch fault {
				case "from":
					trace.Rows[i].From = latest
				case "skipped":
					trace.Rows[i].Target = skipped
				}
			}
		}
		if err := r.match(dir, "Promotion", []deploymentTrace{trace}, fault); err != nil {
			return err
		}
	}
	return nil
}

type rolloutRow struct {
	ID, Commit, Plan               string
	Automatic, Uncertain           bool
	State, Running, Attempt, Local string
	Done                           int
	Live                           string
	Effects                        []string
}
type rolloutTrace struct {
	Candidate   string
	Interrupted bool
	Rows        []rolloutRow
}

func (r runner) rollout(dir string) error {
	var traces []rolloutTrace
	if err := observations(dir, "rollout", &traces); err != nil {
		return err
	}
	if len(traces) != 2 || !traces[0].Interrupted || traces[1].Interrupted || len(traces[0].Rows) < 2 {
		return errors.New("expected both interrupted and failed releases")
	}
	if err := r.match(dir, "Recovery", traces, ""); err != nil {
		return err
	}
	for _, fault := range []string{"attempt", "duplicate", "automatic", "unconfirmed"} {
		trace := traces[0]
		trace.Rows = slices.Clone(trace.Rows)
		rows := trace.Rows
		last := &rows[len(rows)-1]
		switch fault {
		case "attempt":
			rows[0].Local = "other-watcher"
		case "duplicate":
			rows[1].Effects = slices.Concat(rows[1].Effects, rows[1].Effects)
		case "automatic":
			for i, row := range rows {
				if row.ID == last.ID {
					rows[i].Automatic = true
				}
			}
		case "unconfirmed":
			last.Live = rows[0].Live
		}
		if err := r.match(dir, "Recovery", []rolloutTrace{trace}, fault); err != nil {
			return err
		}
	}
	return nil
}

type repairRow struct {
	Kind                  string
	Items, Suspects, Live []int
	Current               bool
}
type repairTrace struct {
	Seed  uint64
	After string
	Rows  []repairRow
}

func (r runner) quarantine(dir string) error {
	if err := r.induction(dir, "QuarantineProof", mutation{"late", "Inductive"}, mutation{"again", "Inductive"}); err != nil {
		return err
	}
	var traces []repairTrace
	if err := observations(dir, "quarantine", &traces); err != nil {
		return err
	}
	byRestart := map[string]repairTrace{}
	for _, t := range traces {
		if _, ok := byRestart[t.After]; !ok {
			byRestart[t.After] = t
		}
	}
	if len(byRestart) != 2 || byRestart["quarantine"].Rows == nil || byRestart["put back"].Rows == nil {
		return errors.New("expected restarts after both repair and restoration")
	}
	if err := r.match(dir, "Repair", traces, ""); err != nil {
		return err
	}
	for _, fault := range []string{"late", "forgotten", "culprit", "duplicate"} {
		trace := byRestart["quarantine"]
		if fault == "duplicate" {
			trace = byRestart["put back"]
		}
		trace.Rows = slices.Clone(trace.Rows)
		var repairs []*repairRow
		var restored *repairRow
		for i, row := range trace.Rows {
			if row.Kind == "repair" {
				repairs = append(repairs, &trace.Rows[i])
			}
			if row.Kind == "restore" && restored == nil {
				restored = &trace.Rows[i]
			}
		}
		if len(repairs) != 2 || restored == nil {
			return errors.New("expected two repairs and a restoration")
		}
		first, second := repairs[0], repairs[1]
		switch fault {
		case "late":
			second.Current = false
			second.Suspects = first.Suspects
		case "forgotten":
			second.Suspects = second.Items
		case "culprit":
			restored.Live = append(slices.Clone(restored.Live), 1)
		case "duplicate":
			trace.Rows = append(trace.Rows, *restored)
		}
		if err := r.match(dir, "Repair", []repairTrace{trace}, fault); err != nil {
			return err
		}
	}
	return nil
}

type reuseTrace struct {
	Seed                                                uint64
	Source, Commit, Evidence, Proof, Target, On, Worker string
	Anywhere                                            bool
	Steps                                               []string
}
type marker struct {
	Branch, Old, New string
	Fallback         bool
}
type push struct {
	Quiet                       bool
	Writer                      int
	Claim, Report, Atomic, Lost bool
	Base, Main                  string
	Markers                     []marker
	Landed                      []string
}
type simulation struct {
	Seed    uint64
	Initial string
	Pushes  []push
	Reuse   []reuseTrace
}

func (r runner) reuse(dir string, traces []simulation, requests []reuseTrace) error {
	var skips []reuseTrace
	for _, trace := range traces {
		skips = append(skips, trace.Reuse...)
	}
	if len(traces) > 1 && !slices.ContainsFunc(skips, func(s reuseTrace) bool { return s.Commit != s.Evidence }) {
		return errors.New("no cross-commit stage skips in the simulator")
	}
	if len(requests) == 0 {
		return errors.New("no request traces")
	}
	fmt.Printf("Reuse %d stage skips and request recovery\n", len(skips))
	if err := r.match(dir, "Reuse", append(skips, requests...), ""); err != nil {
		return err
	}
	for _, field := range []string{"Target", "On", "restart", "fresh"} {
		bad := requests[len(requests)-1]
		bad.Steps = slices.Clone(bad.Steps)
		switch field {
		case "Target":
			bad.Target = "different"
		case "On":
			bad.On = "different"
		case "restart", "fresh":
			i := slices.Index(bad.Steps, field)
			if i < 0 || field == "restart" && i+1 == len(bad.Steps) {
				return fmt.Errorf("missing %s step", field)
			}
			if field == "restart" {
				bad.Steps[i+1] = "select"
			} else {
				bad.Steps = slices.Delete(bad.Steps, i, i+1)
			}
		}
		if err := r.match(dir, "Reuse", []reuseTrace{bad}, field); err != nil {
			return err
		}
	}
	return nil
}

func (r runner) corrupt(dir string, trace simulation) error {
	i := slices.IndexFunc(trace.Pushes, func(p push) bool { return p.Main != "" })
	if i < 0 || len(trace.Pushes[i].Markers) == 0 || len(trace.Pushes[i].Landed) == 0 {
		return errors.New("missing landing with markers")
	}
	for _, field := range []string{"split", "base", "marker", "trailer", "atomic"} {
		bad := trace
		bad.Pushes = slices.Clone(trace.Pushes)
		tx := &bad.Pushes[i]
		switch field {
		case "split":
			deletes := *tx
			deletes.Main = ""
			deletes.Base = ""
			deletes.Landed = []string{}
			tx.Markers = []marker{}
			bad.Pushes = slices.Insert(bad.Pushes, i+1, deletes)
		case "base":
			tx.Base = tx.Main
		case "marker":
			tx.Markers = slices.Clone(tx.Markers)
			tx.Markers[0].Old = "replacement"
		case "trailer":
			tx.Landed = slices.Clone(tx.Landed)
			tx.Landed[0] = "other-request"
		case "atomic":
			tx.Atomic = false
		}
		if err := r.match(dir, "Replay", bad, field); err != nil {
			return err
		}
	}
	return nil
}

func (r runner) replay(dir string, o options) error {
	for _, pattern := range []string{"formal/*.tla", "formal/trace/*"} {
		files, err := filepath.Glob(pattern)
		if err != nil {
			return err
		}
		for _, file := range files {
			if err := copyTo(file, dir); err != nil {
				return err
			}
		}
	}
	for _, p := range protocols {
		if o.seed == 0 && (o.model == "" || p.model == o.model) {
			if err := p.verify(r, dir); err != nil {
				return err
			}
		}
	}
	if o.model != "" {
		return nil
	}
	var data struct {
		Simulations []simulation
		Requests    []reuseTrace
	}
	if err := observations(dir, "landing", &data); err != nil {
		return err
	}
	if len(data.Simulations) == 0 {
		return errors.New("simulator returned no traces")
	}
	if err := r.reuse(dir, data.Simulations, data.Requests); err != nil {
		return err
	}
	if err := r.induction(dir, "TakeoverProof", mutation{"skew", "Inductive"}, mutation{"lease", "Inductive"}); err != nil {
		return err
	}
	var stale []push
	for _, trace := range data.Simulations {
		fmt.Println("script/formal --trace --seed", trace.Seed)
		if err := r.match(dir, "Replay", trace, ""); err != nil {
			return err
		}
		for i, tx := range trace.Pushes {
			if tx.Main == "" {
				continue
			}
			// Takeover abstracts one landing and the surrounding claims.
			var steps []push
			landing := 0
			for j, p := range trace.Pushes {
				if j == i {
					landing = len(steps)
				}
				if p.Claim || j == i {
					steps = append(steps, p)
				}
			}
			if err := r.match(dir, "Handoff", steps, ""); err != nil {
				return err
			}
			if tx.Writer == 1 && !tx.Quiet && slices.ContainsFunc(steps[:landing], func(p push) bool { return p.Writer == 2 }) {
				stale = steps
				stale[landing].Report = true
			}
		}
	}
	if err := r.corrupt(dir, data.Simulations[0]); err != nil {
		return err
	}
	if stale != nil {
		return r.match(dir, "Handoff", stale, "retired writer's report")
	}
	if o.seed == 0 {
		return errors.New("no old watcher finished a landing during takeover")
	}
	return nil
}

func (r runner) publication(dir string) error {
	if err := r.induction(dir, "ReceiptProof", mutation{"legacy", "Inductive"}, mutation{"guess", "Inductive"}); err != nil {
		return err
	}
	var traces [][]struct {
		Action  string
		Log     []string
		Failed  bool
		Receipt bool
	}
	if err := observations(dir, "publication", &traces); err != nil {
		return err
	}
	if len(traces) == 0 || len(traces[0]) == 0 {
		return errors.New("missing publication observations")
	}
	if err := r.match(dir, "PublicationTrace", traces, ""); err != nil {
		return err
	}
	var compacted bool
	for _, rows := range traces {
		for i, row := range rows {
			if !compacted && row.Action == "Compact" && row.Receipt {
				rows[i].Receipt = false
				if err := r.match(dir, "PublicationTrace", traces, "lost receipt after compaction"); err != nil {
					return err
				}
				rows[i].Receipt = true
				compacted = true
			}
		}
	}
	if !compacted {
		return errors.New("missing compacted publication")
	}
	last := &traces[0][len(traces[0])-1]
	last.Log = append(last.Log, "one")
	return r.match(dir, "PublicationTrace", traces, "duplicate event after retry")
}

func (r runner) continuity(dir string) error {
	fmt.Println("ContinuityProof induction and progress after the final crash")
	if _, err := r.check(dir, "ContinuityProof", mutation{}, false, true); err != nil {
		return err
	}
	// Each obligation must independently reject a faulty successor.
	for _, check := range []mutation{{"guess", "Inductive"}, {"repeat", "Descent"}} {
		fmt.Println("ContinuityProof reject", check.fault, check.invariant)
		cfg := fmt.Sprintf("INIT Init\nNEXT Next\nCONSTANTS Limit = 0 Fault = %q\nINVARIANT %s\n", check.fault, check.invariant)
		if err := os.WriteFile(filepath.Join(dir, "ContinuityProof.cfg"), []byte(cfg), 0600); err != nil {
			return err
		}
		if _, err := r.check(dir, "ContinuityProof", check, false, true); err != nil {
			return err
		}
	}
	var traces [][]struct {
		Action, Queue, Phase string
		Marker, Restored     bool
		Effects              int
	}
	if err := observations(dir, "continuity", &traces); err != nil {
		return err
	}
	if len(traces) != 7 {
		return fmt.Errorf("expected seven recovery traces, got %d", len(traces))
	}
	if err := r.match(dir, "ContinuityTrace", traces, ""); err != nil {
		return err
	}
	var lost, repeated bool
	for _, rows := range traces {
		for i, row := range rows {
			switch {
			case !lost && row.Action == "Restart" && row.Restored:
				rows[i].Restored = false
				if err := r.match(dir, "ContinuityTrace", traces, "lost quarantine on restart"); err != nil {
					return err
				}
				lost = true
			case !repeated && row.Phase == "held" && row.Effects == 1:
				rows[i].Effects++
				if err := r.match(dir, "ContinuityTrace", traces, "second deployment after lost result"); err != nil {
					return err
				}
				repeated = true
			}
			rows[i] = row
		}
	}
	if !lost || !repeated {
		return errors.New("missing repair or interrupted step after restart")
	}
	return nil
}

func (r runner) resize(dir string) error {
	var traces [][]struct{ Action, Decision string }
	if err := observations(dir, "resize", &traces); err != nil {
		return err
	}
	if len(traces) == 0 {
		return errors.New("missing Railway resize observations")
	}
	if err := r.match(dir, "ResizeTrace", traces, ""); err != nil {
		return err
	}
	for _, fault := range []struct{ action, decision, wrong, reason string }{
		{"FinishResize", "start", "failed", "resize refused"},
		{"FinishResize", "failed", "start", "competing rollout hidden by a resize"},
		{"Undated", "failed", "start", "undated rollout overwritten"},
		{"Skip", "waiting", "failed", "skipped attempt stopped a resize"},
	} {
		found := false
		for _, rows := range traces {
			for i, row := range rows {
				if i == 0 || rows[i-1].Action != fault.action || row.Action != "Poll" || row.Decision != fault.decision {
					continue
				}
				rows[i].Decision = fault.wrong
				if err := r.match(dir, "ResizeTrace", traces, fault.reason); err != nil {
					return err
				}
				rows[i].Decision = row.Decision
				found = true
			}
		}
		if !found {
			return fmt.Errorf("missing poll after %s", fault.action)
		}
	}
	return nil
}

func (r runner) depot(dir string) error {
	var traces [][]struct {
		Action, Reply  string
		Worker, Object int
	}
	if err := observations(dir, "depot", &traces); err != nil {
		return err
	}
	if len(traces) == 0 {
		return errors.New("missing Depot observations")
	}
	if err := r.match(dir, "DepotTrace", traces, ""); err != nil {
		return err
	}
	for _, fault := range []struct{ action, reply, wrong, reason string }{
		{"SlowRenew", "expired", "renewed", "revived an expired lease"},
		{"Lookup", "hit", "build", "missed a concurrent publication"},
		{"Restore", "miss", "hit", "installed an evicted part"},
	} {
		found := false
		for _, rows := range traces {
			for i, row := range rows {
				if row.Action != fault.action || row.Reply != fault.reply {
					continue
				}
				if row.Action == "Lookup" && (rows[0].Action != "Probe" || rows[0].Worker != row.Worker) {
					continue
				}
				rows[i].Reply = fault.wrong
				if err := r.match(dir, "DepotTrace", traces, fault.reason); err != nil {
					return err
				}
				rows[i].Reply = row.Reply
				found = true
			}
		}
		if !found {
			return fmt.Errorf("missing Depot observation for %s", fault.reason)
		}
	}
	for _, rows := range traces {
		for i, row := range rows {
			if row.Reply == "duplicate" && row.Object != row.Worker {
				rows[i].Object = row.Worker
				return r.match(dir, "DepotTrace", traces, "late upload replaced the winner")
			}
		}
	}
	return errors.New("no competing uploads in Depot replay")
}

// Check closure from the full induction hypothesis. Each fault must
// also produce a reachable violation from the actual initial state.
func (r runner) induction(dir, model string, faults ...mutation) error {
	for _, m := range append([]mutation{{"none", ""}}, faults...) {
		start, inv := "Start", "Inductive"
		if m.invariant != "" {
			start, inv = "Init", m.invariant
		}
		cfg := fmt.Sprintf("INIT %s\nNEXT Next\nCONSTANT Fault = %q\nINVARIANT %s\n", start, m.fault, inv)
		if err := os.WriteFile(filepath.Join(dir, model+".cfg"), []byte(cfg), 0600); err != nil {
			return err
		}
		fmt.Println(model, m.fault)
		if _, err := r.check(dir, model, m, false, true); err != nil {
			return err
		}
	}
	return nil
}
