----------------------------- MODULE Rollout -----------------------------
EXTENDS Naturals
CONSTANTS Parts, Limit, Interruptions, Fault

\* One eligible candidate with its own fixed deployment plan. The first
\* request has been accepted and pinned by advance/deploymentPlan. Model
\* non-shared, effectful steps, never an idempotent adapter poll. A new
\* promotion ID is a distinct authorization to repeat the plan.
VARIABLES id, part, phase, attempt, refused, latest, workers, started, cuts, error
report == <<id, part, phase, attempt, refused>>
Revision == [id |-> id, part |-> part, phase |-> phase, attempt |-> attempt, refused |-> refused]
vars == <<report, latest, workers, started, cuts, error>>
Idle == [pc |-> "idle"]
Active == phase \in {"ready","running","confirm"}
LastDeployment == IF refused /\ Fault = "refusal" THEN "refused" ELSE phase
Init ==
    /\ id = 1 /\ part = 1 /\ phase = "ready" /\ attempt = 0
    /\ refused = FALSE /\ latest = 0 /\ workers = <<Idle,Idle>>
    /\ started = {} /\ cuts = 0 /\ error = ""

Set(w,s) == workers' = [workers EXCEPT ![w] = s]
Move(w,s) == Set(w,s) /\ UNCHANGED <<report,latest,started,cuts,error>>
\* promote.go advance reads the report before rollOut. A Running step
\* with no matching local process has an unknown outcome. A late result
\* or a prepared publication from the loser must not overwrite a winner.
Read(w,s) ==
    /\ s = Idle /\ LastDeployment \in {"ready","running","confirm"}
    /\ Move(w,[pc |-> LastDeployment, old |-> Revision,
               plan |-> IF Fault = "head" THEN latest ELSE 0])
Current(s) == Revision = s.old

\* rollOut records Running and a fresh attempt before startStep.
\* With identical proposals Git can report an already-applied update
\* as success, even with an old lease (0eba685c3).
Claim(w,s) ==
    /\ s.pc = "ready"
    /\ LET identical == Fault = "identical" /\ phase = "running"
                        /\ s.old.id = id /\ s.old.part = part /\ s.old.refused = refused
       IN IF ~Current(s) /\ ~identical THEN Move(w,Idle)
          ELSE /\ phase' = "running" /\ attempt' = IF Fault = "identical" THEN 1 ELSE w
               /\ UNCHANGED <<id,part,refused,latest,started,cuts,error>>
               /\ Set(w,[pc |-> "start", job |-> <<id,IF Fault = "skip" THEN Parts ELSE part>>, plan |-> s.plan])
Start(w,s) ==
    /\ s.pc = "start"
    /\ started' = started \cup {s.job}
    /\ error' = CASE s.job \in started -> "twice"
                   [] s.plan # 0 -> "plan"
                   [] OTHER -> error
    /\ Set(w,[pc |-> "result", job |-> s.job])
    /\ UNCHANGED <<report,latest,cuts>>

\* The process can finish after another watcher records uncertainty.
\* The result belongs to this promotion, part and attempt only.
Finish(w,s) ==
    /\ s.pc = "result"
    /\ IF phase # "running" \/ s.job # <<id,part>> \/ attempt # w THEN Move(w,Idle)
       ELSE /\ Set(w,Idle) /\ attempt' = 0
            /\ \/ /\ part' = part+1 /\ phase' = IF part = Parts THEN "confirm" ELSE "ready"
               \/ /\ phase' \in {"failed","unknown"} /\ UNCHANGED part
            /\ UNCHANGED <<id,refused,latest,started,cuts,error>>
Interrupted(w,s) ==
    /\ s.pc = "running"
    /\ IF ~Current(s) THEN Move(w,Idle)
       ELSE /\ phase' = "unknown" /\ attempt' = 0 /\ Set(w,Idle)
            /\ UNCHANGED <<id,part,refused,latest,started,cuts,error>>

\* confirm samples the environment after the last step. A mismatch
\* may persist to the deadline. Waiting polls are stutters.
Observe(w,s) ==
    /\ s.pc = "confirm"
    /\ \E match \in BOOLEAN : Move(w,[pc |-> "publish", old |-> s.old, match |-> match])
Publish(w,s) ==
    /\ s.pc = "publish"
    /\ IF ~Current(s) /\ Fault # "lease" THEN Move(w,Idle)
       ELSE /\ phase' = IF s.match \/ Fault = "adapter" THEN "done" ELSE "unknown"
            /\ error' = CASE ~Current(s) -> "stale"
                           [] phase' = "done" /\ ~s.match -> "unconfirmed"
                           [] OTHER -> error
            /\ Set(w,Idle) /\ UNCHANGED <<id,part,attempt,refused,latest,started,cuts>>

\* promote.go lastDeployment skips refusals. automatic.go needsReview
\* and consider must block even an already queued automatic Ask.
Refuse ==
    /\ ~refused /\ refused' = TRUE
    /\ UNCHANGED <<id,part,phase,attempt,latest,workers,started,cuts,error>>
Retry(auto) ==
    /\ id < Limit /\ phase \in {"failed","unknown"}
    /\ ~auto \/ phase = "failed" \/ Fault = "repeat"
    /\ id' = id+1 /\ part' = 1 /\ phase' = "ready" /\ attempt' = 0
    /\ error' = IF auto /\ phase = "unknown" THEN "automatic" ELSE error
    /\ UNCHANGED <<refused,latest,workers,started,cuts>>
Crash(w) ==
    /\ cuts < Interruptions /\ workers[w] # Idle
    /\ cuts' = cuts+1 /\ Set(w,Idle)
    /\ UNCHANGED <<report,latest,started,error>>
ChangePlan == latest = 0 /\ latest' = 1 /\ UNCHANGED <<report,workers,started,cuts,error>>
Run(w) ==
    LET s == workers[w] IN Read(w,s) \/ Claim(w,s) \/ Start(w,s) \/ Finish(w,s)
                            \/ Interrupted(w,s) \/ Observe(w,s) \/ Publish(w,s)
Next == (\E w \in DOMAIN workers : Run(w) \/ Crash(w)) \/ ChangePlan \/ Refuse
        \/ (\E auto \in BOOLEAN : Retry(auto)) \/ UNCHANGED vars
Spec == Init /\ [][Next]_vars /\ \A w \in 1..2 : WF_vars(Run(w))
Leased == error # "stale"
Once == error # "twice"
Pinned == error # "plan"
ManualReview == error # "automatic"
Confirmed == error # "unconfirmed"
Tracked == Active => LastDeployment = phase
InOrder == \A job \in started : \A p \in 1..(job[2]-1) : <<job[1],p>> \in started
Settles == <>[](~Active)
NoSuccessYet == ~(phase = "done" /\ id = 2 /\ refused /\ latest = 1 /\ cuts > 0)
============================================================================
