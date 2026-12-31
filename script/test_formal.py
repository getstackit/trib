"""Schedules the Go fixtures must refuse to approximate."""

from pathlib import Path
import runpy
import unittest


formal = runpy.run_path(str(Path(__file__).with_name("formal")))


def edge(name, before=None, after=None):
    return [[1, before or {}], {"name": name}, [2, after or {}]]


def workers(*steps):
    return {"workers": [{"pc": pc} for pc in steps]}


class ReplayTest(unittest.TestCase):
    def test_disconnected_states(self):
        first = edge("Break", after={"head": 1})
        second = [[2, {"head": 2}], {"name": "Inspect"}, [3, {}]]
        with self.assertRaisesRegex(ValueError, "linear trace"):
            formal["linear_edges"]({"counterexample": {"action": [second, first]}})

    def test_missing_transition(self):
        steps = [edge("Break"), [[3, {}], {"name": "Inspect"}, [4, {}]]]
        with self.assertRaisesRegex(ValueError, "linear trace"):
            formal["linear_edges"]({"counterexample": {"action": steps}})

    def test_crash_inside_repair(self):
        inspect = edge("Inspect", after={"local": {"pc": "retry"}})
        with self.assertRaisesRegex(ValueError, "interruption"):
            formal["quarantine_case"]([edge("Break"), inspect, edge("Plan"), edge("Crash")],
                                      "Tracked", "late")

    def test_interruption_inside_flush(self):
        with self.assertRaisesRegex(ValueError, "cannot replay"):
            formal["disproof_case"]([edge("Stage"), edge("Timeout"), edge("Publish")],
                                    "Recorded", "snapshot")

    def test_replacement_before_branch_confirmation(self):
        # The hook in the Go fixture fires only after the remote read.
        def client(name, i):
            step = edge(name)
            step[1]["context"] = {"i": i}
            return step

        steps = [client("Prepare", 1), client("Submit", 1), client("Prepare", 2), edge("Rewrite"),
                 *(edge("Scan", workers(pc)) for pc in ("idle", "branch", "readA", "markers")),
                 client("Submit", 2), edge("Cleanup", workers("confirm")), edge("Cleanup", workers("delete"))]
        with self.assertRaisesRegex(ValueError, "cannot interrupt"):
            formal["landing_case"](steps, "NoSilentLoss", "cleanup")

    def test_missing_worker(self):
        change = edge("Next", workers("idle", "idle"), workers("ready"))
        with self.assertRaisesRegex(ValueError, "two rollout workers"):
            formal["rollout_case"]([change], "Once", "identical")

    def test_evidence_restart_requires_another_plan(self):
        initial = {"worker": "linux", "anywhere": False, "source": "commit", "on": "linux"}
        steps = [edge("Deliver", initial), edge("Plan"), edge("Restart"), edge("Use")]
        with self.assertRaisesRegex(ValueError, "unsupported Evidence action Restart"):
            formal["evidence_case"](steps, "Platform", "platform")

    def test_interruption_inside_claim(self):
        def step(name, actor):
            state = [{"kind": "repair"}, {"kind": "claim"}]
            changed = [dict(v, pc="next") if i == actor else v for i, v in enumerate(state)]
            return edge(name, {"local": state}, {"local": changed})

        steps = [step("Allow", 1), step("Read", 0), step("Publish", 1)]
        with self.assertRaisesRegex(ValueError, "cannot interrupt lease"):
            formal["takeover_case"](steps, "LinearLog", "lease")

    def test_production_moves_inside_refusal(self):
        first = edge("ReadPass", {"fast": [0, 2]})
        steps = [first, edge("Review"), edge("ObserveProd", after={"prod": 2}), edge("Accept")]
        with self.assertRaisesRegex(ValueError, "cannot interrupt"):
            formal["deployment_case"](steps, "ExpectedFrom", "from")

    def test_ambiguous_watcher(self):
        both = edge("Next", workers("idle", "idle"), workers("ready", "ready"))
        with self.assertRaisesRegex(ValueError, "ambiguous worker"):
            formal["rollout_case"]([both], "Once", "identical")

    def test_refusal_between_claim_and_start(self):
        claim = edge("Next", workers("ready", "idle"), workers("start", "idle"))
        start = edge("Next", workers("start", "idle"), workers("result", "idle"))
        with self.assertRaisesRegex(ValueError, "inside rollOut"):
            formal["rollout_case"]([claim, edge("Refuse"), start], "Once", "identical")
