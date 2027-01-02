--------------------------- MODULE Review ---------------------------
EXTENDS Naturals
CONSTANTS Fault, Retries
\* Handovers through Retries+1 name the same commit. The last is a fix.
Fix == Retries+2
VARIABLES request, decision, recorded, returned, allowed, observed
vars == <<request, decision, recorded, returned, allowed, observed>>
Init == /\ request = 1 /\ decision = "none" /\ recorded = FALSE /\ returned = FALSE /\ allowed = FALSE /\ observed = FALSE

\* The page binds each decision to a particular handover.
Reject == /\ request = 1 /\ decision = "none"
          /\ decision' = "reject"
          /\ UNCHANGED <<request, recorded, returned, allowed, observed>>
ApproveFix == /\ request = Fix /\ decision # "approve"
              /\ decision' = "approve"
              /\ UNCHANGED <<request, recorded, returned, allowed, observed>>
\* An old reply can still be in the page's desk after a resubmission.
Resubmit == /\ request < Fix
            /\ request' = request+1 /\ returned' = FALSE /\ allowed' = FALSE /\ observed' = FALSE
            /\ UNCHANGED <<decision, recorded>>
\* lander.requestedChanges records the rejection in the queue report.
\* pageReviewer never counts that decision as approval.
Observe ==
    LET reject == decision = "reject" /\ (request = 1 \/ Fault = "stale")
    IN /\ observed' = TRUE
       /\ returned' = (reject \/ (recorded /\ request < Fix /\ Fault # "retry"))
       /\ recorded' = (recorded \/ reject)
       /\ allowed' = (decision = "approve" \/ (reject /\ Fault = "accept"))
       /\ UNCHANGED <<request, decision>>

Next == Reject \/ ApproveFix \/ Resubmit \/ Observe
Spec == Init /\ [][Next]_vars
Distinct == allowed => decision = "approve"
Current == request = Fix => returned = FALSE
\* Only check the outcome after Observe, since Resubmit resets the verdict.
Remembered == recorded /\ request < Fix => returned \/ observed = FALSE
NoSuccessYet == ~(recorded /\ request = Fix /\ allowed /\ returned = FALSE)
=====================================================================
