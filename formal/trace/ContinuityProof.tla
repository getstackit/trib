------------------------ MODULE ContinuityProof -----------------------
EXTENDS Continuity

\* Enumerate the entire induction hypothesis, including admissible states
\* that ordinary exploration from Init might never visit. Do not filter
\* successors: a step out of this set must fail the invariant check.
Inductive ==
    /\ queue \in {"broken","repaired","landed"}
    /\ phase \in {"ready","running","confirm","done","held"}
    /\ marker \in BOOLEAN /\ saved \in BOOLEAN /\ restored \in BOOLEAN
    /\ local \in BOOLEAN /\ down \in BOOLEAN /\ effects \in 0..1 /\ crashes = 0
    /\ Restored /\ Marker /\ Once /\ Completed
    /\ saved = (queue # "broken")
    /\ down => (~local /\ ~restored)
    /\ phase = "ready" => effects = 0
    /\ local => (phase = "running" /\ effects = 1)
    /\ phase = "confirm" => effects = 1
Start == Init \/ Inductive

\* After the final crash, weak fairness suffices. Work is enabled until
\* settled, each such step consumes rank and compaction cannot undo it.
Rank ==
    (CASE queue = "broken" -> 2 [] queue = "repaired" -> 1 [] OTHER -> 0)
    + (CASE phase = "ready" -> 3 [] phase = "running" -> 2
         [] phase = "confirm" -> 1 [] OTHER -> 0)
    + (IF down THEN 1 ELSE 0)
Descent ==
    /\ Limit = 0 /\ CanCrash
    /\ (ENABLED Crash) = ~down
    /\ Settled = (Rank = 0)
    /\ Settled \/ ENABLED Work
    /\ ~ENABLED (Work /\ Rank' >= Rank)
    /\ ~ENABLED (Next /\ ~(Crash \/ ArmCrash) /\ Rank' > Rank)
========================================================================
