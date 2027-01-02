-------------------------- MODULE Publication --------------------------
EXTENDS Naturals, Sequences
CONSTANTS Limit, Fault

\* One recorder flushes "one". On error it keeps the same once ID and
\* records "two" before retrying. Other writers append to the same ref.
VARIABLES log, seen, phase, attempt, failures
vars == <<log, seen, phase, attempt, failures>>
Init ==
    /\ log = <<>> /\ seen = 0 /\ phase = "first" /\ attempt = FALSE /\ failures = 0

\* Git accepts the lease, but applyPublication cannot update local refs.
\* A competing push after acceptance cannot affect that local result.
MirrorFailure ==
    /\ phase = "first" /\ phase' = "retry" /\ log' = <<"one">>
    /\ attempt' = (Fault # "mirror")
    /\ UNCHANGED <<seen, failures>>

\* pushPublication and the immediate recovery fetch both report errors.
\* These outcomes look the same locally. Only Git knows which occurred.
LostReply ==
    /\ phase = "first" /\ phase' = "retry" /\ log' = <<"one">>
    /\ attempt' = TRUE /\ UNCHANGED <<seen, failures>>
Rejected ==
    /\ phase = "first" /\ phase' = "retry" /\ attempt' = TRUE
    /\ UNCHANGED <<log, seen, failures>>

Other ==
    /\ phase = "retry" /\ Len(SelectSeq(log, LAMBDA e : e = "other")) < Limit
    /\ log' = Append(log, "other") /\ UNCHANGED <<seen, phase, attempt, failures>>

\* A fetch can leave a stale local ref when another writer appends.
Refresh ==
    /\ phase = "retry" /\ seen < Len(log) /\ seen' = Len(log)
    /\ UNCHANGED <<log, phase, attempt, failures>>

\* settleAttempts checks ancestry when the local tip has moved. The
\* original push, if accepted, is the first commit in every nonempty prefix.
Check == attempt /\ seen > 0
Finish(written) ==
    /\ log' = log \o (IF written THEN <<"two">> ELSE <<"one", "two">>)
    /\ phase' = "done" /\ attempt' = FALSE /\ seen' = Len(log')
ReadFailure ==
    /\ phase = "retry" /\ Check /\ failures < Limit /\ failures' = failures + 1
    /\ IF Fault = "ancestry" /\ seen = Len(log) THEN Finish(FALSE)
       ELSE UNCHANGED <<log, seen, phase, attempt>>

\* A stale lease forces recoverPublication to fetch and retry. If the
\* attempt was already settled, only l.written still has the event ID.
Retry ==
    /\ phase = "retry" /\ UNCHANGED failures
    /\ LET settled == Check \/ (attempt /\ Len(log) > seen)
           forgotten == Fault = "forget" /\ Check /\ seen < Len(log)
       IN Finish(settled /\ ~forgotten /\ (Fault = "assume" \/ log[1] = "one"))

Next == LostReply \/ MirrorFailure \/ Rejected \/ Other \/ Refresh \/ ReadFailure \/ Retry
        \/ (phase = "done" /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars /\ WF_vars(Next)
Copies == Len(SelectSeq(log, LAMBDA e : e = "one"))
Once == Copies <= 1
Delivered == phase = "done" => Copies = 1 /\ log[Len(log)] = "two"
Progress == <>(phase = "done")
NoSuccessYet == ~(phase = "done" /\ failures > 0 /\ log = <<"one", "other", "two">>)
=========================================================================
