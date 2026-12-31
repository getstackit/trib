---------------------------- MODULE Reuse ----------------------------
EXTENDS Evidence, Json, Sequences

\* One initial state per observation. Unlike a search for one matching
\* history, every trace here must be able to take every recorded step.
Traces == JsonDeserialize("trace.json")
VARIABLES index, cursor
row == Traces[index]
Machine == CASE row.On = "" -> "legacy"
              [] row.On = row.Worker -> "linux"
              [] OTHER -> "mac"
Begin ==
    /\ index \in DOMAIN Traces /\ cursor = 0
    /\ Init /\ source = row.Source /\ on = Machine /\ anywhere = row.Anywhere

\* Commit skips imply selection and use. The request fixture also sees
\* requestProof return no pass, doubts reject an already selected pass,
\* and runChecks finish a fresh, unmuted run for that key.
Observe(s) ==
    CASE s = "select" -> Plan
      [] s = "use" -> Use
      [] s = "disprove" -> Disprove
      [] s = "restart" -> RestartOn(worker)
      [] s = "reject" -> plan = "none" /\ ~(ENABLED Plan) /\ UNCHANGED vars
      [] s = "blocked" -> plan = "selected" /\ ~(ENABLED Use) /\ UNCHANGED vars
      [] s = "fresh" -> plan = "none" /\ Recover

\* The Go planner supplies the actual target key. A different key maps
\* to one changed input, regardless of which dependency changed.
Advance ==
    /\ UNCHANGED index /\ cursor' = cursor+1
    /\ CASE cursor = 0 -> Deliver
         [] cursor = 1 -> Rebatch /\ (Key(target') = K) = (row.Proof = row.Target)
         [] OTHER -> Observe(row.Steps[cursor-1])

Done == cursor = Len(row.Steps)+2
Allowed == Done \/ ENABLED Advance
Follow == IF Done THEN UNCHANGED <<index,cursor,vars>> ELSE Advance
======================================================================
