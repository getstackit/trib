---------------------------- MODULE Replay ----------------------------
EXTENDS Landing, Json

\* This seed has two good clients and one marker per branch. Project
\* each model step onto the same remote updates as party.arrived.
AllPass(tree) == TRUE
Trace == JsonDeserialize("trace.json")
VARIABLE cursor
Begin == Init /\ cursor = 0

Changes ==
    {IF i = B THEN "+client1-0" ELSE "+client0-0" : i \in refs' \ refs}
    \cup {IF i = B THEN "-client1-0" ELSE "-client0-0" : i \in refs \ refs'}
    \cup (IF main' # main THEN {"main"} ELSE {})

Follow ==
    /\ Next
    /\ IF Changes = {} THEN UNCHANGED cursor
       ELSE /\ cursor < Len(Trace)
            /\ cursor' = cursor + 1
            /\ LET tx == Trace[cursor'] IN
               Changes = {tx[j] : j \in DOMAIN tx} /\ Cardinality(Changes) = Len(tx)

\* A counterexample supplies the hidden steps between every pair of pushes.
Unmatched == ~(cursor = Len(Trace) /\ Landed = IDs /\ main = {"A","B"})
=======================================================================
