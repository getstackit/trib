---------------------------- MODULE Resize ----------------------------
EXTENDS Naturals, Sequences
CONSTANTS Limit, Fault

\* One promotion is accepted. The page builds first. The worker still
\* serves the previous revision, so trib-workers-railway can resize it.
\* History is newest first. The last entry predates the request.
VARIABLES page, history, busy, replaced, decision
vars == <<page,history,busy,replaced,decision>>
Init ==
    /\ page = FALSE /\ history = <<"old">> /\ busy = FALSE
    /\ replaced = FALSE /\ decision = "waiting"

PageReady ==
    /\ ~page /\ page' = TRUE
    /\ UNCHANGED <<history,busy,replaced,decision>>

\* An unrelated attempt never served traffic. judge skips it when
\* choosing the newest decisive deployment.
Decisive(d) == d # "skip"
Rollouts == SelectSeq(history, Decisive)
Skip ==
    /\ decision = "waiting" /\ Len(history) = Len(Rollouts)
    /\ history' = <<"skip">> \o history
    /\ UNCHANGED <<page,busy,replaced,decision>>

\* serviceInstanceRedeploy starts another copy of the current commit.
StartResize ==
    /\ decision = "waiting" /\ ~busy /\ Len(Rollouts) <= Limit
    /\ history' = <<"scale">> \o history /\ busy' = TRUE
    /\ UNCHANGED <<page,replaced,decision>>
FinishResize ==
    /\ busy /\ busy' = FALSE
    /\ UNCHANGED <<page,history,replaced,decision>>

\* Another rollout of even the same SHA must still stop this promotion.
Replace ==
    /\ decision = "waiting" /\ ~busy /\ ~replaced
    /\ history' = <<"deploy">> \o history /\ replaced' = TRUE
    /\ UNCHANGED <<page,busy,decision>>

\* Same competing rollout, but createdAt was absent in the API reply.
Undated ==
    /\ decision = "waiting" /\ ~busy /\ ~replaced
    /\ history' = <<"undated">> \o history /\ replaced' = TRUE
    /\ UNCHANGED <<page,busy,decision>>

\* The decision at the worker history read in trib-deploy-railway.judge.
\* A provider change after that read is outside this decision.
OnlyResizes ==
    LET chain == IF Fault = "skip" THEN history ELSE Rollouts
    IN \A i \in 1..(Len(chain)-1) : chain[i] = "scale"
Poll ==
    /\ page /\ decision = "waiting"
    /\ decision' = IF Len(Rollouts) = 1 THEN "start"
       ELSE IF Fault = "undated" /\ Rollouts[1] = "undated" THEN "start"
       ELSE IF ~OnlyResizes /\ ~(Fault = "overwrite" /\ Rollouts[1] = "scale" /\ ~busy) THEN "failed"
       ELSE IF busy /\ Fault = "start" THEN "start"
       ELSE IF busy THEN IF Fault = "busy" THEN "failed" ELSE "waiting"
       ELSE IF Fault = "recent" THEN "failed" ELSE "start"
    /\ UNCHANGED <<page,history,busy,replaced>>

Next == PageReady \/ StartResize \/ FinishResize \/ Skip \/ Replace \/ Undated \/ Poll \/
        (decision # "waiting" /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars /\ WF_vars(PageReady) /\ WF_vars(FinishResize) /\ WF_vars(Poll)
ResizeSafe == decision = "failed" => replaced
ConflictSafe == decision = "start" => ~replaced
WaitForResize == decision = "start" => ~busy
Progress == <>(decision # "waiting")
NoSuccessYet == ~(decision = "start" /\ Len(Rollouts) > 1)
============================================================================
