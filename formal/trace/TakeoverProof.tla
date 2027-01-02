----------------------- MODULE TakeoverProof -------------------------
EXTENDS Naturals
CONSTANT Fault
\* Project one pending protected push onto whether its event parent
\* still matches. Every intervening publication invalidates that lease.
\* Time is measured since this observer first saw a future timestamp.
VARIABLES active, blocked, prepared, matches, stale
vars == <<active,blocked,prepared,matches,stale>>
Init == /\ active = FALSE /\ blocked = FALSE /\ prepared = FALSE
        /\ matches = FALSE /\ stale = FALSE
Inductive ==
    /\ active \in BOOLEAN /\ blocked \in BOOLEAN /\ prepared \in BOOLEAN
    /\ matches \in BOOLEAN /\ stale \in BOOLEAN
    /\ ~stale /\ blocked = active
    /\ matches => (prepared /\ ~active)
Start == Init \/ Inductive
Prepare == /\ ~blocked /\ prepared' = TRUE /\ matches' = TRUE
           /\ UNCHANGED <<active,blocked,stale>>
Claim == /\ active' = TRUE /\ blocked' = TRUE /\ matches' = FALSE
         /\ UNCHANGED <<prepared,stale>>
Cut == /\ matches' = FALSE /\ UNCHANGED <<active,blocked,prepared,stale>>
Timeout == /\ active' = FALSE /\ blocked' = (blocked /\ Fault = "skew")
           /\ UNCHANGED <<prepared,matches,stale>>
Publish == /\ prepared /\ stale' = (active /\ (matches \/ Fault = "lease"))
           /\ prepared' = FALSE /\ matches' = FALSE /\ UNCHANGED <<active,blocked>>
Restart == /\ prepared' = FALSE /\ matches' = FALSE /\ UNCHANGED <<active,blocked,stale>>
Next == Prepare \/ Claim \/ Timeout \/ Cut \/ Publish \/ Restart \/ UNCHANGED vars
======================================================================
