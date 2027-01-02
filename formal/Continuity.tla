-------------------------- MODULE Continuity --------------------------
EXTENDS Naturals
CONSTANTS Limit, Fault

\* A request waits on broken main. The last tested revision has an
\* accepted promotion with one non-shared step. Only Git survives a crash.
VARIABLES queue, marker, saved, restored, phase, local, effects, down, crashes
disk == <<queue,marker,saved,phase>>
vars == <<disk,restored,local,effects,down,crashes>>
Init ==
    /\ queue = "broken" /\ marker = TRUE /\ saved = FALSE /\ restored = FALSE
    /\ phase = "ready" /\ local = FALSE /\ effects = 0 /\ down = FALSE /\ crashes = 0

\* lander.quarantine and preparedLanding.apply publish main and its
\* report together. An ordinary landing must keep the open quarantine.
Repair ==
    /\ ~down /\ queue = "broken" /\ queue' = "repaired"
    /\ saved' = TRUE /\ restored' = TRUE
    /\ UNCHANGED <<marker,phase,local,effects,down,crashes>>
Land ==
    /\ ~down /\ queue = "repaired" /\ restored /\ queue' = "landed"
    /\ marker' = (Fault = "marker")
    /\ UNCHANGED <<saved,restored,phase,local,effects,down,crashes>>
\* Another writer can shorten the event log even while this one is down.
Compact ==
    /\ saved' = (saved /\ Fault # "compact")
    /\ UNCHANGED <<queue,marker,restored,phase,local,effects,down,crashes>>

\* rollOut persists Running before the effect. Model both sides of
\* that boundary. A lost result has no authority to repeat the step.
Launch ==
    /\ ~down /\ phase = "ready" /\ phase' = "running"
    /\ effects' = effects + 1 /\ local' = TRUE
    /\ UNCHANGED <<queue,marker,saved,restored,down,crashes>>
\* The induction check forgets the count. It never disables a crash.
CanCrash == Limit = 0 \/ crashes < Limit
CountCrash == crashes' = IF Limit = 0 THEN crashes ELSE crashes + 1
ArmCrash ==
    /\ ~down /\ phase = "ready" /\ CanCrash
    /\ phase' = "running" /\ CountCrash /\ down' = TRUE
    /\ local' = FALSE /\ restored' = FALSE /\ UNCHANGED <<queue,marker,saved,effects>>
Collect ==
    /\ ~down /\ phase = "running"
    /\ phase' = IF local THEN "confirm"
                ELSE IF Fault = "repeat" THEN "ready"
                ELSE IF Fault = "guess" THEN "done" ELSE "held"
    /\ local' = FALSE /\ UNCHANGED <<queue,marker,saved,restored,effects,down,crashes>>
Confirm ==
    /\ ~down /\ phase = "confirm" /\ phase' = "done"
    /\ UNCHANGED <<queue,marker,saved,restored,local,effects,down,crashes>>

Crash ==
    /\ ~down /\ CanCrash /\ CountCrash /\ down' = TRUE
    /\ local' = FALSE /\ restored' = FALSE /\ UNCHANGED <<disk,effects>>
\* Claim queue/main and read the report from the claimed event history.
Restart ==
    /\ down /\ down' = FALSE /\ restored' = saved
    /\ UNCHANGED <<disk,local,effects,crashes>>

Work == Repair \/ Land \/ Launch \/ Collect \/ Confirm \/ Restart
Next == Work \/ Crash \/ ArmCrash \/ Compact
Spec == Init /\ [][Next]_vars /\ WF_vars(Work)
Restored == ~down => restored = (queue # "broken")
Marker == marker = (queue # "landed")
Once == effects <= 1
Completed == phase = "done" => effects = 1
Settled == queue = "landed" /\ phase \in {"done","held"} /\ ~down
Progress == <>[]Settled
NoSuccessYet == ~(Settled /\ crashes > 0 /\ phase = "done")
========================================================================
