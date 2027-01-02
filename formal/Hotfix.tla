------------------------------ MODULE Hotfix ------------------------------
EXTENDS Naturals
CONSTANTS Last, Asks, Interruptions, Fault

\* One hotfix for one environment. Main's versions are 0..Last, and all of
\* them passed what comes before production. Fix(b) is the hotfix on top of
\* version b. It counts as on main from version `has` on, 0 while main
\* lacks it. A person can ask again, also for an older version.
VARIABLES main, has, asked, revision, active, runs, tag, tip, queued,
          hotfixer, promoter, cuts, back, error
refs == <<main, has, asked, revision, active, tag, tip, queued>>
vars == <<refs, runs, hotfixer, promoter, cuts, back, error>>
Idle == [pc |-> "idle"]
Fix(b) == 100 + b
Base(c) == IF c >= 100 THEN c - 100 ELSE c
None == 1000 \* no commit
Lacks(c, fix) == /\ fix >= 100 /\ c < 100 /\ c > Base(fix)
                 /\ has = 0 \/ c < has
Init ==
    /\ main = 1 /\ has = 0 /\ asked = [n |-> 0] /\ revision = 0 /\ active = None
    /\ runs = 0 /\ tag = 0 /\ tip = None /\ queued = TRUE
    /\ hotfixer = Idle /\ promoter = Idle /\ cuts = 0 /\ back = FALSE /\ error = ""

\* Main goes on, and the lander merges a hotfix that landed. Leave room for
\* it, because the bound isn't about main.
Advance ==
    /\ main < Last - (IF has = 0 THEN 1 ELSE 0) /\ main' = main+1
    /\ UNCHANGED <<has,asked,revision,active,tag,tip,queued,runs,hotfixer,promoter,cuts,back,error>>
Merge ==
    /\ tip # None /\ has = 0 /\ main' = main+1 /\ has' = main+1
    /\ UNCHANGED <<asked,revision,active,tag,tip,queued,runs,hotfixer,promoter,cuts,back,error>>

\* promote.go Promote. Asking takes no lease on what the watcher says.
Pending == asked.n > 0 /\ ~asked.answered
Ask ==
    /\ ~Pending /\ asked.n < Asks
    /\ \E c \in ((0..main) \cup {tip}) \ {None, tag} :
         asked' = [n |-> asked.n+1, target |-> c, from |-> tag, answered |-> FALSE]
    /\ UNCHANGED <<main,has,revision,active,tag,tip,queued,runs,hotfixer,promoter,cuts,back,error>>

SetP(s) == promoter' = s
SetH(s) == hotfixer' = s

\* promote.go advance reads the report, and then consider and refuse read
\* the hotfix branch and the environment's tag. A push can come between.
ReadReport ==
    /\ promoter = Idle /\ Pending
    /\ SetP([pc |-> "review", at |-> revision])
    /\ UNCHANGED <<refs,runs,hotfixer,cuts,back,error>>
Review ==
    /\ promoter.pc = "review"
    /\ LET c == asked.target
           fixed == c >= 100 /\ c = tip /\ asked.from \in {tip, Base(tip)}
           ok == /\ asked.from = tag /\ (fixed \/ c < 100)
                 /\ ~Lacks(c,tip) /\ ~Lacks(c,tag)
       IN SetP([pc |-> "answer", at |-> promoter.at, ok |-> ok])
    /\ UNCHANGED <<refs,runs,hotfixer,cuts,back,error>>
\* report replaces the revision that advance read. An earlier deployment
\* ends as soon as another one is accepted.
Answer ==
    /\ promoter.pc = "answer" /\ SetP(Idle)
    /\ IF promoter.at # revision /\ Fault # "accept"
       THEN UNCHANGED <<refs,runs,back,error>>
       ELSE /\ revision' = revision+1 /\ asked' = [asked EXCEPT !.answered = TRUE]
            /\ active' = IF promoter.ok THEN asked.target ELSE active
            /\ back' = (back \/ (promoter.ok /\ tip # None /\ asked.target <= Base(tip)))
            /\ error' = IF promoter.ok /\ Lacks(asked.target,tip) THEN "lacks" ELSE error
            /\ UNCHANGED <<main,has,tag,tip,queued,runs>>
    /\ UNCHANGED <<hotfixer,cuts>>

\* The adapter deploys, and the environment says so. rollout.go keep leases
\* the report and tag together. Observe can also publish a sample early.
Deploy ==
    /\ active # None /\ runs # active /\ runs' = active
    /\ UNCHANGED <<refs,hotfixer,promoter,cuts,back,error>>
Finish ==
    /\ promoter = Idle /\ active # None /\ runs = active
    /\ tag' = IF Fault = "late" THEN tag ELSE runs
    /\ active' = None /\ revision' = revision+1
    /\ UNCHANGED <<main,has,asked,tip,queued,runs,hotfixer,promoter,cuts,back,error>>
\* environment.go nowRuns, by the promoter or by whoever checks the stage,
\* and then hotfix_watch.go track in the next round. A branch that the
\* environment moved away from is gone.
Observe ==
    /\ tag # runs /\ tag' = runs
    /\ UNCHANGED <<main,has,asked,revision,active,tip,queued,runs,hotfixer,promoter,cuts,back,error>>
Track ==
    /\ tip # None /\ tag \notin {tip, Base(tip)} /\ tip' = None
    /\ UNCHANGED <<main,has,asked,revision,active,tag,queued,runs,hotfixer,promoter,cuts,back,error>>
\* Going back from the hotfix to what was there before drops it too.
Drop ==
    /\ back /\ tip # None /\ tag = Base(tip) /\ active = None /\ tip' = None
    /\ UNCHANGED <<main,has,asked,revision,active,tag,queued,runs,hotfixer,promoter,cuts,back,error>>

\* hotfix_watch.go landNext checks the fix on top of what the tag says.
\* landing_push.go push asks standsOn, which reads the promotions before
\* the tag. Then it pushes the branch and a new report in one transaction.
Begin ==
    /\ hotfixer = Idle /\ queued /\ tip = None /\ active = None /\ ~Pending
    /\ SetH([pc |-> "promotions", head |-> tag])
    /\ UNCHANGED <<refs,runs,promoter,cuts,back,error>>
ReadPromotions ==
    /\ hotfixer.pc = "promotions"
    /\ SetH(IF active # None \/ Pending THEN Idle
            ELSE [pc |-> "tag", head |-> hotfixer.head, at |-> revision])
    /\ UNCHANGED <<refs,runs,promoter,cuts,back,error>>
ReadTag ==
    /\ hotfixer.pc = "tag"
    /\ SetH(IF tag # hotfixer.head THEN Idle ELSE [hotfixer EXCEPT !.pc = "push"])
    /\ UNCHANGED <<refs,runs,promoter,cuts,back,error>>
Land ==
    /\ hotfixer.pc = "push" /\ SetH(Idle)
    /\ IF hotfixer.at # revision /\ Fault # "claim"
       THEN /\ queued' = (queued /\ Fault # "atomic")
            /\ UNCHANGED <<main,has,asked,revision,active,tag,tip,error>>
       ELSE /\ tip' = Fix(hotfixer.head) /\ queued' = FALSE
            /\ revision' = IF Fault = "silent" THEN revision ELSE revision+1
            /\ error' = CASE active # None -> "overtaken"
                           [] runs # hotfixer.head -> "stale"
                           [] OTHER -> error
            /\ UNCHANGED <<main,has,asked,active,tag>>
    /\ UNCHANGED <<runs,promoter,cuts,back>>

\* Another watcher starts from what the remote has.
Crash ==
    /\ cuts < Interruptions /\ cuts' = cuts+1
    /\ \/ hotfixer # Idle /\ SetH(Idle) /\ UNCHANGED promoter
       \/ promoter # Idle /\ SetP(Idle) /\ UNCHANGED hotfixer
    /\ UNCHANGED <<refs,runs,back,error>>

Promoting == ReadReport \/ Review \/ Answer \/ Finish
Landing == Begin \/ ReadPromotions \/ ReadTag \/ Land
\* TLC explores in this order. A trace then keeps the reads of one task
\* together where it can, because Go only stops before a push.
Next == Landing \/ Promoting \/ Deploy \/ Observe \/ Track \/ Drop \/ Merge \/ Advance
        \/ Ask \/ Crash \/ UNCHANGED vars
Spec == Init /\ [][Next]_vars /\ WF_vars(Promoting) /\ WF_vars(Landing)
        /\ WF_vars(Merge) /\ WF_vars(Deploy) /\ WF_vars(Observe)
Kept == queued \/ tip # None \/ has > 0 \/ back
Alone == error # "overtaken"
OnTop == error # "stale"
Brought == error # "lacks"
Arrives == <>(has > 0 \/ back)
NoSuccessYet == ~(runs = has /\ has > 0 /\ cuts > 0 /\ asked.n = 2)
============================================================================
