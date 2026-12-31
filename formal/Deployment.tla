---------------------------- MODULE Deployment ----------------------------
EXTENDS Naturals
CONSTANTS Last, Watchers, Fault

\* One first-parent line 0..Last, no hotfix or ignored files. The newest
\* commit passed fast. A skipped intermediate commit might run anyway.
\* Site changes include automatic rollout, manual rollback and outside
\* deployments. An environment tag reports a sample, not a lock on a site.
VARIABLES fast, site, tag, past, recorded, local, deploying, prod, ask, error
stage == <<fast, site, tag, past, recorded, local, deploying>>
vars == <<stage, prod, ask, error>>
Idle == [pc |-> "idle"]
Init ==
    /\ fast \in {0..Last, (0..Last) \ {1}}
    /\ deploying = FALSE
    /\ site = 0 /\ tag = 0 /\ past = {} /\ recorded = {0}
    /\ local = [w \in 1..Watchers |-> Idle]
    /\ prod = 0 /\ ask = Idle /\ error = ""

\* promote.go advance publishes an active promotion before deploying Last.
\* The site can report Last before the adapter finishes distribution.
StartDeploy ==
    /\ ~deploying /\ site = 0 /\ deploying' = TRUE
    /\ UNCHANGED <<fast,site,tag,past,recorded,local,prod,ask,error>>
FinishDeploy ==
    /\ deploying /\ deploying' = FALSE
    /\ UNCHANGED <<fast,site,tag,past,recorded,local,prod,ask,error>>

\* environment.go observe, reached, eligible and passedBefore. A failed check
\* or an unreadable service makes no progress. Checks here eventually
\* succeed. Verify the observed identity again after the checks.
Change ==
    /\ site' \in 0..Last /\ site' # site
    /\ UNCHANGED <<fast,tag,past,recorded,local,deploying,prod,ask,error>>
Set(w,s) == local' = [local EXCEPT ![w] = s]
Move(w,s) == Set(w,s) /\ UNCHANGED <<fast,site,tag,past,recorded,deploying,prod,ask,error>>
Begin(w,s) ==
    /\ s = Idle /\ site # tag /\ site \notin past
    /\ site \in fast \/ Fault = "early"
    /\ ~deploying \/ site # Last \/ Fault = "deploying"
    /\ error' = IF deploying /\ site = Last THEN "deploying" ELSE error
    /\ Set(w,[pc |-> "check", target |-> site, old |-> tag])
    /\ UNCHANGED <<fast,site,tag,past,recorded,deploying,prod,ask>>
Check(w,s) ==
    /\ s.pc = "check" /\ Move(w,[s EXCEPT !.pc = "confirm"])
Confirm(w,s) ==
    /\ s.pc = "confirm"
    /\ IF site # s.target /\ Fault # "moved" THEN Move(w,Idle)
       ELSE Move(w,[pc |-> "archive", target |-> s.target, old |-> s.old, seen |-> site])
Archive(w,s) ==
    /\ s.pc = "archive"
    /\ Move(w,[pc |-> "push", target |-> s.target, old |-> s.old, seen |-> s.seen, tip |-> past])

\* trib.go pass, verification.go advanceConfidence and recordRollback.
\* The history lease uses the set of archived passes, quotienting duplicate
\* appends. An older target can gain its first pass without moving the tag.
Publish(w,s) ==
    /\ s.pc = "push"
    /\ LET back == s.target < s.old
           valid == (back \/ tag = s.old) /\ past = s.tip
       IN IF ~valid THEN Move(w,Idle)
          ELSE /\ tag' = IF back /\ Fault # "back" THEN tag ELSE s.target
               /\ past' = IF Fault = "archive" THEN s.tip
                         ELSE s.tip \cup {IF back THEN s.target ELSE s.old}
               /\ recorded' = recorded \cup {s.target}
               /\ error' = IF s.seen # s.target THEN "moved" ELSE error
               /\ Set(w,Idle) /\ UNCHANGED <<fast,site,deploying,prod,ask>>
Verify(w) ==
    LET s == local[w] IN Begin(w,s) \/ Check(w,s) \/ Confirm(w,s) \/ Archive(w,s) \/ Publish(w,s)

\* A person names one exact production target and the observed env tag.
\* A competing deployment can update that tag between any two reads.
\* manifest.go refusal checks BOTH the upper bound and the individual
\* pass. promote.go refuse checks From at its read, not at adapter time.
ObserveProd ==
    /\ prod' \in recorded /\ prod' # prod
    /\ UNCHANGED <<stage,ask,error>>
Request ==
    /\ ask = Idle /\ \E c \in (0..Last) \ {prod} :
        ask' = [pc |-> "tag", target |-> c, from |-> prod]
    /\ UNCHANGED <<stage,prod,error>>
ReadPass ==
    /\ ask.pc = "tag" /\ ask' = [pc |-> "past", target |-> ask.target,
                                 from |-> ask.from, latest |-> tag]
    /\ UNCHANGED <<stage,prod,error>>
Review ==
    /\ ask.pc = "past"
    /\ LET c == ask.target
           ok == c <= ask.latest /\ (c = ask.latest \/ c \in past \/ Fault = "skipped")
       IN ask' = IF ok THEN [ask EXCEPT !.pc = "from"] ELSE [pc |-> "refused"]
    /\ UNCHANGED <<stage,prod,error>>
Accept ==
    /\ ask.pc = "from"
    /\ LET ok == ask.from = prod \/ Fault = "from"
       IN /\ ask' = IF ok THEN [ask EXCEPT !.pc = "accepted"] ELSE [pc |-> "refused"]
          /\ error' = CASE ok /\ prod # ask.from -> "from"
                         [] ok /\ ask.target \notin recorded -> "skipped"
                         [] OTHER -> error
    /\ UNCHANGED <<stage,prod>>

Next == StartDeploy \/ FinishDeploy \/ Change \/ ObserveProd \/ Request \/ ReadPass \/ Review \/ Accept
        \/ (\E w \in DOMAIN local : Verify(w)) \/ UNCHANGED vars
Spec == Init /\ [][Next]_vars /\ WF_vars(Verify(1)) /\ WF_vars(FinishDeploy)
DeploymentFinished == error # "deploying"
PreviousStage == recorded \subseteq fast
CheckedThere == error # "moved"
Remembered == past \cup {tag} = recorded
HighWater == \A c \in recorded : c <= tag
ExactPass == error # "skipped"
ExpectedFrom == error # "from"
CaughtUp == (<>[](site = Last)) => <>(tag = Last)
NoSuccessYet == ~(ask.pc = "accepted" /\ ask.from = Last /\ ask.target = 1 /\ tag = Last)
============================================================================
