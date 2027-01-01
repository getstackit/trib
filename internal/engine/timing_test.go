package engine

import (
	"fmt"
	"testing"
	"time"
)

func TestStageTimingsSkipUnrelatedRecordsBeforeLimit(t *testing.T) {
	at := time.Unix(100, 0)
	checks := []CheckTime{{Name: "other"}, {Name: "a"}}
	source := []Timing{{Commit: "first", Time: at, Checks: checks}}
	for i := range keepTimings {
		source = append(source, Timing{Time: at.Add(time.Duration(i+1) * time.Hour), Checks: checks[:1]})
	}
	report := []Timing{{Commit: "second", Time: at, Checks: checks}}
	got := stageTimings(Stage{Checks: []string{"a"}}, source, report)
	if len(got) != 2 || got[0].Commit != "first" || got[1].Commit != "second" || len(got[0].Checks) != 1 || got[0].Checks[0].Name != "a" {
		t.Fatalf("lost stage timings or changed tie order: %+v", got)
	}
	got[0].Checks[0].Name = "changed"
	if source[0].Commit != "first" || checks[1].Name != "a" {
		t.Fatal("snapshot changed the source history")
	}
}

func BenchmarkStageTimings(b *testing.B) {
	var stage Stage
	var checks []CheckTime
	for i := range 15 {
		name := fmt.Sprint("check-", i)
		stage.Checks = append(stage.Checks, name)
		checks = append(checks, CheckTime{Name: name, Seconds: 1})
	}
	for _, n := range []int{10, 500} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			source := make([]Timing, n)
			for i := range source {
				source[i] = Timing{Time: time.Unix(int64(n-i), 0), Checks: checks}
			}
			b.ReportAllocs()
			for b.Loop() {
				if got := stageTimings(stage, source); len(got) != min(keepTimings, n) {
					b.Fatal("missing timings")
				}
			}
		})
	}
}
