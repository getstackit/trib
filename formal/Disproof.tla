--------------------------- MODULE Disproof ---------------------------
EXTENDS Naturals, FiniteSets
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

\* follow coalesces the pending changes for one stage. Collapse the
\* buffer to two slots: live, saved, then one or two ordinary events.
\* limitPending drops the oldest eligible entries until the excess is gone.
Live == 1
Saved == 2
Disposable(i) == i > Saved \/ Fault = "overflow" \/ (i = Live /\ Fault = "live")
Kept(extra,i) == Fault = "unbounded" \/ ~Disposable(i) \/ Cardinality({j \in 1..i : Disposable(j)}) > extra
Fits(extra) == Cardinality({i \in 1..(2+extra) : Kept(extra,i)}) = 2
Bounded == /\ (old.pc = "clean" => Fits(old.extra))
           /\ (new.pc = "fail" => Fits(new.extra))

FloodFailure ==
    /\ new.pc = "fail" /\ new.extra = 0
    /\ new' = [new EXCEPT !.extra = 2]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,old,reader>>
FloodPass ==
    /\ old.pc = "clean" /\ old.extra = 0
    /\ old' = [old EXCEPT !.extra = 1]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,new,reader>>

\* live.go update and invalidations.go openStage, readClaimed
Claim ==
    /\ new = Idle /\ owner' = 2 /\ quiet' = FALSE /\ tip' = tip+1
    /\ new' = [pc |-> "open", saw |-> saved]
    /\ UNCHANGED <<saved,live,needed,old,reader>>
Failures == IF Repeat THEN {0} \cup (2..Keys) ELSE 2..Keys
Add(prior,k) == (IF k = 0 THEN prior \ {1} ELSE prior) \cup {k}
Fail(k) ==
    /\ new.pc = "open" /\ new' = [pc |-> "fail", saw |-> new.saw, key |-> k, extra |-> 0]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,old,reader>>
Stage ==
    /\ new.pc = "fail"
    /\ new' = [pc |-> "push", saw |-> new.saw, key |-> new.key, extra |-> new.extra, parent |-> tip]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,old,reader>>
Retry ==
    /\ new.pc = "push" /\ new.parent # tip
    /\ new' = [pc |-> "fail", saw |-> new.saw, key |-> new.key, extra |-> new.extra]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,old,reader>>
\* A retry must apply the new failure to the leased parent. A second
\* stale snapshot can escape through progress alone on the same push.
Publish ==
    /\ new.pc = "push" /\ new.parent = tip
    /\ LET update == Add(IF Fault = "stale" THEN new.saw ELSE saved, new.key)
       IN /\ saved' = IF Kept(new.extra,Saved) THEN update ELSE saved
          /\ live' = IF ~Kept(new.extra,Live) THEN live
                     ELSE IF Fault = "echo" THEN Add(new.saw,new.key) ELSE update
    /\ needed' = Add(needed,new.key)
    /\ owner' = 2 /\ quiet' = FALSE /\ tip' = tip+1
    /\ new' = [pc |-> "done"] /\ UNCHANGED <<old,reader>>

\* A heartbeat has no pending invalidation. The active watcher can
\* still carry a stale copy from when it opened the stage.
Heartbeat ==
    /\ new.pc = "open"
    /\ live' = IF Fault = "echo" THEN new.saw ELSE saved
    /\ new' = [pc |-> "done"] /\ tip' = tip+1
    /\ UNCHANGED <<saved,needed,owner,quiet,old,reader>>

\* checks.go trust, then eventLog.add on the retiring watcher
Fresh ==
    /\ old = Idle /\ old' = [pc |-> "clean", extra |-> 0]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,new,reader>>
Prepare ==
    /\ old.pc = "clean" /\ (owner = 1 \/ quiet)
    /\ old' = [pc |-> "push", extra |-> old.extra, parent |-> tip]
    /\ UNCHANGED <<saved,live,needed,owner,quiet,tip,new,reader>>
Retire ==
    /\ old.pc = "push"
    /\ IF old.parent # tip
       THEN /\ old' = [pc |-> "clean", extra |-> old.extra]
            /\ UNCHANGED <<saved,live,needed,owner,quiet,tip>>
       ELSE /\ saved' = IF ~Kept(old.extra,Saved) THEN saved ELSE IF Fault = "snapshot" THEN {} ELSE saved \ {1}
            /\ live' = IF Kept(old.extra,Live) THEN {} ELSE live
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
    /\ reader = Idle
    /\ reader' = [pc |-> "open", saw |-> saved, due |-> needed, retired |-> old.pc \in {"sent","done"}]
    /\ UNCHANGED <<old,new,saved,live,needed,owner,quiet,tip>>
ReadProgress ==
    /\ reader.pc = "open"
    /\ reader' = [pc |-> "ready", blocked |-> IF Fault = "progress" THEN live ELSE reader.saw \cup live,
                   due |-> reader.due, retired |-> reader.retired]
    /\ UNCHANGED <<old,new,saved,live,needed,owner,quiet,tip>>

Next == FloodFailure \/ FloodPass \/ Claim \/ (\E k \in Failures : Fail(k)) \/ Stage \/ Retry \/ Publish \/ Heartbeat \/ Fresh \/ Prepare
        \/ Retire \/ Replan \/ Timeout \/ ReplaceProgress \/ Restart \/ ReadProgress
        \/ UNCHANGED vars
\* A started flush or read must drain once competing writes stop.
\* Neither a claim nor the arrival of a new failure is required.
Spec == Init /\ [][Next]_vars /\ WF_vars(Timeout)
        /\ WF_vars(Stage \/ Retry \/ Publish)
        /\ WF_vars(Prepare \/ Retire \/ Replan) /\ WF_vars(ReadProgress)
Drained == <>[](old.pc \in {"idle","done"} /\ new.pc \notin {"fail","push"} /\ reader.pc # "open")

\* A later publication may record another failure, including failure 0
\* for the same key. Neither report may revive the original failure.
Retired == (reader.pc = "ready" /\ reader.retired) => 1 \notin reader.blocked
Recorded == needed \subseteq saved
Refreshed == old.pc = "done" => old.due \subseteq old.blocked
NoSuccessYet == ~(owner = 1 /\ new.pc = "done" /\ reader.pc = "ready"
                  /\ reader.blocked = {2} /\ live = {})
Survives == reader.pc = "ready" => reader.due \subseteq reader.blocked
======================================================================
