// What belongs to what people pick, for related_test.go and related.test.mjs. After the first line of
// code this has to stay JSON, since Go reads it. The events are oldest first, and the answers newest first.
export default [
  {
    "name": "a run that was split",
    "events": [
      {"n": 1, "kind": "work-handed-over", "branch": "a", "of": ["run 1"]},
      {"n": 2, "kind": "work-handed-over", "branch": "b", "of": ["run 1"]},
      {"n": 3, "kind": "work-checking", "branch": "a", "among": 2, "run": "1", "of": ["run 1"]},
      {"n": 4, "kind": "work-checking", "branch": "b", "among": 2, "run": "1", "of": ["run 1"]},
      {"n": 5, "kind": "work-handed-over", "branch": "c", "of": ["landing 5"]},
      {"n": 6, "kind": "check-failed", "branch": "a", "stage": "fast", "run": "1", "of": ["run 1"]},
      {"n": 7, "kind": "run-ended", "branch": "a", "state": "split", "run": "1", "of": ["run 1"]},
      {"n": 8, "kind": "work-checking", "branch": "a", "among": 1, "run": "2", "from": "1", "of": ["run 2"]},
      {"n": 9, "kind": "work-checking", "branch": "b", "among": 1, "run": "3", "from": "1", "of": ["run 3"]},
      {"n": 10, "kind": "work-returned", "branch": "a", "run": "2", "of": ["run 2"]},
      {"n": 11, "kind": "stage-checking", "stage": "fast", "commit": "bb", "of": ["run 3"]},
      {"n": 12, "kind": "work-landed", "branch": "b", "commit": "bb", "run": "3", "of": ["run 3"]},
      {"n": 13, "kind": "stage-passed", "stage": "fast", "commit": "bb", "of": ["run 3"]},
      {"n": 14, "kind": "stage-checking", "stage": "soak", "commit": "bb", "of": ["stage soak bb"]},
      {"n": 15, "kind": "stage-passed", "stage": "soak", "commit": "cc", "commits": ["bb"], "of": ["stage soak cc"]}
    ],
    "cases": [
      {"about": {"run": "1"}, "want": [13, 12, 11, 10, 9, 8, 7, 6, 4, 3, 2, 1]},
      {"about": {"run": "2"}, "want": [10, 8, 7, 6, 4, 3, 2, 1]},
      {"about": {"run": "3"}, "want": [13, 12, 11, 9, 7, 6, 4, 3, 2, 1]},
      {"about": {"work": "a"}, "want": [10, 8, 7, 6, 4, 3, 2, 1]},
      {"about": {"work": "b"}, "want": [13, 12, 11, 9, 7, 6, 4, 3, 2, 1]},
      {"about": {"work": "c"}, "want": [5]},
      {"about": {"commit": "bb"}, "want": [15, 14, 13, 12, 11, 9]},
      {"about": {"commit": "cc"}, "want": [15]},
      {"about": {"stage": "fast"}, "want": [13, 12, 11, 9, 7, 6, 4, 3, 2, 1]},
      {"about": {"stage": "soak"}, "want": [15, 14]},
      {"about": {}, "want": [15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1]},
      {"about": {"work": "a", "commit": "bb"}, "want": []},
      {"about": {"work": "b", "commit": "bb"}, "want": [13, 12, 11, 9]}
    ]
  },
  {
    "name": "work that passed before it landed, and some that was tried again",
    "events": [
      {"n": 1, "kind": "work-handed-over", "branch": "a", "of": ["run 1"]},
      {"n": 2, "kind": "work-checking", "branch": "a", "run": "1", "of": ["run 1"]},
      {"n": 3, "kind": "work-handed-over", "branch": "b", "of": ["run 1"]},
      {"n": 4, "kind": "work-checking", "branch": "b", "run": "1", "of": ["run 1"]},
      {"n": 5, "kind": "run-ended", "branch": "a", "state": "interrupted", "run": "1", "of": ["run 1"]},
      {"n": 6, "kind": "work-checking", "branch": "b", "run": "2", "of": ["run 2"]},
      {"n": 7, "kind": "check-passed", "branch": "b", "stage": "fast", "run": "2", "of": ["run 2"]},
      {"n": 8, "kind": "run-started", "run": "3", "checked": ["2"], "of": ["run 3"]},
      {"n": 9, "kind": "work-checking", "branch": "b", "run": "3", "of": ["run 3"]},
      {"n": 10, "kind": "work-landed", "branch": "b", "commit": "bb", "run": "3", "of": ["run 3"]},
      {"n": 11, "kind": "work-checking", "branch": "a", "run": "4", "of": ["run 4"]},
      {"n": 12, "kind": "work-landed", "branch": "a", "commit": "aa", "run": "4", "of": ["run 4"]},
      {"n": 13, "kind": "work-pushed", "branch": "a"}
    ],
    "cases": [
      {"about": {"run": "1"}, "want": [12, 11, 7, 6, 5, 4, 3, 2, 1]},
      {"about": {"run": "2"}, "want": [10, 9, 8, 7, 6]},
      {"about": {"run": "3"}, "want": [10, 9, 8, 7, 6]},
      {"about": {"run": "4"}, "want": [12, 11]},
      {"about": {"work": "a"}, "want": [13, 12, 11, 5, 4, 3, 2, 1]},
      {"about": {"work": "b"}, "want": [10, 9, 8, 7, 6, 5, 4, 3, 2, 1]},
      {"about": {"commit": "bb"}, "want": [10, 9, 8, 7, 6]},
      {"about": {"stage": "fast"}, "want": [7, 6]},
      {"about": {"run": "5"}, "want": []}
    ]
  }
]
