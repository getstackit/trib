--------------------------- MODULE Disproof ---------------------------
EXTENDS Naturals
CONSTANTS Keys, Fault, Repeat
\* Each number names a particular failure. 0 is a later failure of key 1.
\* A clean pass was already due for key 1. The replacement watcher
\* publishes a disproof concurrently with the old watcher's recovery.
VARIABLES saved, live, needed, owner, quiet, tip, old, new, reader
vars == <<saved, live, needed, owner, quiet, tip, old, new, reader>>
Idle == [pc |-> "idle"]
Init ==
    /\ saved = {1} /\ live = {1} /\ needed = {1}
    /\ owner = 1 /\ quiet = FALSE /\ tip = 0
    /\ old = Idle /\ new = Idle /\ reader = Idle

\* live.go update and invalidations.go openStage, readClaimed
Claim ==
    /\ new = Idle /\ owner' = 2 /\ quiet' = FALSE /\ tip' = tip+1
    /\ new' = [pc |-> "open", saw |-> saved]
    /\ UNCHANGED <<saved,live,needed,old,reader>>
Failures == IF Repeat THEN {0} \cup (2..Keys) ELSE 2..Keys
Add(prior,k) == (IF k = 0 THEN prior \ {1} ELSE prior) \cup {k}
Fail(k) ==
    /\ new.pc = "open" /\ new' = [pc |-> "fail", saw |-> new.saw, key |-> k]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,old,reader>>
Stage ==
    /\ new.pc = "fail"
    /\ new' = [pc |-> "push", saw |-> new.saw, key |-> new.key, parent |-> tip]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,old,reader>>
Retry ==
    /\ new.pc = "push" /\ new.parent # tip
    /\ new' = [pc |-> "fail", saw |-> new.saw, key |-> new.key]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,old,reader>>
Publish ==
    /\ new.pc = "push" /\ new.parent = tip
    /\ saved' = Add(new.saw,new.key) /\ live' = saved'
    /\ needed' = Add(needed,new.key)
    /\ owner' = 2 /\ quiet' = FALSE /\ tip' = tip+1
    /\ new' = [pc |-> "done"] /\ UNCHANGED <<old,reader>>

\* checks.go trust, then eventLog.add on the retiring watcher
Fresh ==
    /\ old = Idle /\ old' = [pc |-> "clean"]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,new,reader>>
Prepare ==
    /\ old.pc = "clean" /\ (owner = 1 \/ quiet)
    /\ old' = [pc |-> "push", parent |-> tip]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,new,reader>>
Retire ==
    /\ old.pc = "push"
    /\ IF old.parent # tip
       THEN /\ old' = [pc |-> "clean"]
            /\ UNCHANGED <<saved,live,needed,owner,quiet,tip>>
       ELSE /\ saved' = IF Fault = "snapshot" THEN {} ELSE saved \ {1}
            /\ live' = {}
            /\ needed' = needed \ {1}
            /\ old' = [pc |-> "sent", seen |-> saved', due |-> needed']
            /\ owner' = 1 /\ quiet' = FALSE /\ tip' = tip+1
    /\ UNCHANGED <<new,reader>>
\* refreshDisproofs imports the replayed log before the next decision.
Replan ==
    /\ old.pc = "sent"
    /\ old' = [pc |-> "done", blocked |-> IF Fault = "cache" THEN {} ELSE old.seen, due |-> old.due]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,new,reader>>
Timeout ==
    /\ owner = 2 /\ ~quiet /\ quiet' = TRUE
    /\ UNCHANGED <<old,new,saved,live,needed,owner,tip,reader>>
ReplaceProgress ==
    /\ live # {} /\ live' = {}
    /\ UNCHANGED <<old,new,saved,needed,owner,quiet,tip,reader>>
Restart ==
    /\ reader = Idle /\ reader' = [pc |-> "open", saw |-> saved, due |-> needed]
    /\ UNCHANGED <<old,new,saved,live,needed,owner,quiet,tip>>
ReadProgress ==
    /\ reader.pc = "open"
    /\ reader' = [pc |-> "ready", blocked |-> IF Fault = "progress" THEN live ELSE reader.saw \cup live, due |-> reader.due]
    /\ UNCHANGED <<old,new,saved,live,needed,owner,quiet,tip>>

Next == Claim \/ (\E k \in Failures : Fail(k)) \/ Stage \/ Retry \/ Publish \/ Fresh \/ Prepare
        \/ Retire \/ Replan \/ Timeout \/ ReplaceProgress \/ Restart \/ ReadProgress
        \/ UNCHANGED vars
Recorded == needed \subseteq saved
Refreshed == old.pc = "done" => old.due \subseteq old.blocked
NoSuccessYet == ~(owner = 1 /\ new.pc = "done" /\ reader.pc = "ready"
                  /\ reader.blocked = {2} /\ live = {})
Survives == reader.pc = "ready" => reader.due \subseteq reader.blocked
======================================================================
