-------------------------- MODULE Evidence --------------------------
EXTENDS Naturals
CONSTANTS Changes, Sources, Fault

\* One stage and one required check. Fix a trusted pass for the zero
\* inputs by symmetry. Every target is another commit/batch. Bit 4 is
\* unrelated to the check and changes even in the reuse witness.
Original == <<0,0,0,0>>
Key(tree) == <<tree[1],tree[2],tree[3]>>  \* files, command, parameters
K == Key(Original)
Trees == {<<a,b,c,1>> : a \in 0..1, b \in 0..1, c \in 0..1}
Targets == {t \in Trees : t[1]+t[2]+t[3] <= Changes}

VARIABLES source, on, anywhere, worker, target, proof, plan, muted,
          clean, blocked, due, outcome
vars == <<source,on,anywhere,worker,target,proof,plan,muted,clean,blocked,due,outcome>>
Init ==
    /\ source \in Sources /\ anywhere \in BOOLEAN
    /\ on \in (IF source = "preview" THEN {"linux","mac"} ELSE {"linux","mac","legacy"})
    /\ worker = "linux" /\ target = Original /\ proof = "running" /\ plan = "none"
    /\ muted = TRUE /\ clean = "initial" /\ blocked = FALSE /\ due = FALSE
    /\ outcome = "waiting"

\* An immutable trailer may arrive after the failure. Preview is a
\* passing earlyCheck on the same base, within its lifetime and with
\* unchanged policy. A restart loses that process's speculative result.
Deliver ==
    /\ proof = "running" /\ proof' = "ready"
    /\ UNCHANGED <<source,on,anywhere,worker,target,plan,muted,clean,blocked,due,outcome>>
Rebatch ==
    /\ target = Original /\ target' \in Targets
    /\ UNCHANGED <<source,on,anywhere,worker,proof,plan,muted,clean,blocked,due,outcome>>
RestartOn(place) ==
    /\ worker = "linux" /\ worker' = place /\ plan' = "none"
    /\ proof' = IF source = "preview" THEN "lost" ELSE proof
    /\ UNCHANGED <<source,on,anywhere,target,muted,clean,blocked,due,outcome>>
Restart == RestartOn("mac")
Expire ==
    /\ muted = TRUE /\ muted' = FALSE
    /\ UNCHANGED <<source,on,anywhere,worker,target,proof,plan,clean,blocked,due,outcome>>

\* planChecks, requestProof, earlyChecks.retain and passProblem.
Match == Key(target) = K \/ (Fault = "preview" /\ source = "preview" /\ target[1] = 1)
         \/ (Fault = "parameter" /\ source = "commit" /\ target[1] = 0 /\ target[2] = 0)
Compatible == (anywhere \/ on = worker \/ on = "legacy" \/ Fault = "platform")
              /\ (source # "muted" \/ muted)
Plan ==
    /\ plan = "none" /\ target # Original
    /\ proof = "ready" \/ (source = "preview" /\ proof = "running")
    /\ Match /\ (source = "preview" \/ Compatible) /\ ~blocked /\ plan' = "selected"
    /\ UNCHANGED <<source,on,anywhere,worker,target,proof,muted,clean,blocked,due,outcome>>

\* checks.go and earlyCheck.pass consult doubts again when using a pass.
\* Mutes can expire between plans. For a selected trailer their policy
\* is the plan's snapshot. The worker change above forces a new plan.
Use ==
    /\ plan = "selected" /\ outcome = "waiting" /\ proof = "ready"
    /\ source # "preview" \/ Compatible
    /\ ~blocked \/ Fault = "stale"
    /\ outcome' = CASE due -> "disproved"
                       [] ~anywhere /\ on # "legacy" /\ on # worker -> "wrongMachine"
                       [] clean = "passed" /\ worker = "mac" -> "recovered"
                       [] OTHER -> "reused"
    /\ UNCHANGED <<source,on,anywhere,worker,target,proof,plan,muted,clean,blocked,due>>

\* cleaned and trust. Disproof models publication, shared with the
\* replacement watcher. Disproof.tla checks the publication protocol.
Clean(result,deny,obligation) ==
    /\ clean' = result /\ blocked' = deny /\ due' = obligation
    /\ UNCHANGED <<source,on,anywhere,worker,target,proof,plan,muted,outcome>>
Disprove == clean = "initial" /\ Clean("failed",TRUE,TRUE)
Retry ==
    /\ clean = "failed"
    /\ Clean("muted", Fault # "mute", TRUE)
       \/ Clean("otherInputs", Fault # "other", TRUE)
Recover ==
    /\ clean \in {"failed","muted","otherInputs"}
    /\ Clean("passed",FALSE,FALSE)

Next == Deliver \/ Rebatch \/ Restart \/ Expire \/ Plan \/ Use \/ Disprove \/ Retry \/ Recover
        \/ UNCHANGED vars
Spec == Init /\ [][Next]_vars /\ WF_vars(Recover) /\ WF_vars(Deliver)
        /\ WF_vars(Plan) /\ WF_vars(Use)

\* Check eligibility at the decision, not against a later worker pool.
Inputs == plan = "selected" => \A j \in 1..3 : target[j] = Original[j]
Platform == outcome # "wrongMachine"
NoResurrection == (due => blocked) /\ outcome # "disproved"
\* With stable eligible evidence and a fair unmuted recovery, reuse
\* eventually succeeds. The result must still be available.
Reusable == (<>[](target # Original /\ Key(target) = K /\ source = "commit"
                  /\ (anywhere \/ on = "legacy" \/ worker = on))) => <>(outcome \in {"reused","recovered"})
NoSuccessYet == ~(outcome = "recovered" /\ worker = "mac" /\ anywhere
                  /\ on = "linux" /\ clean = "passed" /\ plan = "selected")
=====================================================================
