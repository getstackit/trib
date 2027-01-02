----------------------- MODULE QuarantineProof -----------------------
EXTENDS Naturals
CONSTANT Fault
\* Follow one good commit removed by a repair. Later breaks can
\* supersede the report arbitrarily often. A put-back trailer is
\* durable before notification removes the suspect from the report.
VARIABLES removed, saved, returned, pending, down
vars == <<removed,saved,returned,pending,down>>
Init == /\ removed = FALSE /\ saved = FALSE /\ returned = 0
        /\ pending = FALSE /\ down = FALSE
Inductive ==
    /\ removed \in BOOLEAN /\ saved \in BOOLEAN /\ returned \in 0..1
    /\ pending \in BOOLEAN /\ down \in BOOLEAN
    /\ (saved \/ returned = 1) = removed
    /\ pending = (~down /\ removed /\ returned = 0)
Start == Init \/ Inductive
Repair == /\ ~down /\ ~removed /\ removed' = TRUE /\ saved' = TRUE
          /\ pending' = TRUE /\ UNCHANGED <<returned,down>>
Another == /\ ~down /\ removed /\ saved' = (pending /\ Fault # "late")
           /\ UNCHANGED <<removed,pending,returned,down>>
Restore == /\ pending /\ returned' = returned + 1 /\ pending' = FALSE
           /\ UNCHANGED <<removed,saved,down>>
Notify == /\ ~down /\ saved' = pending /\ UNCHANGED <<removed,pending,returned,down>>
Crash == /\ down' = TRUE /\ pending' = FALSE /\ UNCHANGED <<removed,saved,returned>>
Resume == /\ down /\ down' = FALSE
          /\ pending' = (saved /\ (returned = 0 \/ Fault = "again"))
          /\ UNCHANGED <<removed,saved,returned>>
Next == Repair \/ Another \/ Restore \/ Notify \/ Crash \/ Resume
======================================================================
