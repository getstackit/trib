------------------------- MODULE ReceiptProof -------------------------
EXTENDS Naturals
CONSTANT Fault
\* Project one uncertain proposal to whether it won the parent's lease.
\* Other writers cannot publish this recorder's next receipt. Every
\* root either preserves its receipt or advances the collection frontier.
VARIABLES won, receipt, expired, result
vars == <<won,receipt,expired,result>>
Init == /\ won \in BOOLEAN /\ receipt = won /\ expired = FALSE /\ result = "pending"
Inductive ==
    /\ won \in BOOLEAN /\ receipt \in BOOLEAN /\ expired \in BOOLEAN
    /\ result \in {"pending","skip","send","stop"}
    /\ receipt => won
    /\ won => (receipt \/ expired)
    /\ result = "skip" => won
    /\ result = "send" => ~won
Start == Init \/ Inductive
Compact ==
    /\ receipt' = (receipt /\ Fault # "legacy")
    /\ UNCHANGED <<won,expired,result>>
Collect ==
    /\ expired' = TRUE /\ receipt' = FALSE
    /\ UNCHANGED <<won,result>>
Resolve ==
    /\ result = "pending"
    /\ result' = IF receipt THEN "skip"
                 ELSE IF expired /\ Fault # "guess" THEN "stop" ELSE "send"
    /\ UNCHANGED <<won,receipt,expired>>
Next == Compact \/ Collect \/ Resolve
=======================================================================
