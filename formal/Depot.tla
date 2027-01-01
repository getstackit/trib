---------------------------- MODULE Depot ----------------------------
EXTENDS Naturals, Sequences
CONSTANTS Restarts, Evictions, Fault

\* One authenticated key, two different payloads. Zero means absent.
\* first remembers the winner until eviction, independently of the file.
VARIABLES pc, object, first, hint, waits, crashes, drops, reader
vars == <<pc, object, first, hint, waits, crashes, drops, reader>>
Workers == 1..2
Init ==
    /\ pc = <<"new", "new">> /\ object = 0 /\ first = 0
    /\ hint = FALSE /\ waits = 0 /\ crashes = 0 /\ drops = 0 /\ reader = 0

\* A completed ServeHTTP GET. Collapse repeated busy probes into one
\* wait until publication, restart or the end of the build window.
Lookup(w) ==
    /\ pc[w] = "new" \/ (pc[w] = "wait" /\ ~hint)
    /\ LET busy == hint \/ (Fault = "timeout" /\ pc[w] = "wait")
           result == IF object # 0 THEN "hit" ELSE IF busy THEN "wait" ELSE "build"
       IN /\ pc' = [pc EXCEPT ![w] = result]
          /\ waits' = IF result = "wait" THEN waits + 1 ELSE waits
    /\ hint' = (object = 0)
    /\ UNCHANGED <<reader, object, first, crashes, drops>>

\* service.put streams into a temporary file outside the publication lock.
Stage(w) ==
    /\ pc[w] = "build"
    /\ pc' = [pc EXCEPT ![w] = "staged"]
    /\ object' = IF Fault = "partial" THEN 3 ELSE object
    /\ UNCHANGED <<reader, first, hint, waits, crashes, drops>>

\* A successful link or an upload that lost the race.
Publish(w) ==
    /\ pc[w] = "staged"
    /\ pc' = [pc EXCEPT ![w] = IF object = 0 THEN "stored" ELSE "duplicate"]
    /\ object' = IF object = 0 \/ Fault = "overwrite" THEN w ELSE object
    /\ first' = IF first = 0 THEN w ELSE first
    /\ hint' = FALSE
    /\ UNCHANGED <<reader, waits, crashes, drops>>

Abandon(w) ==
    /\ pc[w] \in {"build", "staged"}
    /\ pc' = [pc EXCEPT ![w] = "gone"]
    /\ UNCHANGED <<reader, object, first, hint, waits, crashes, drops>>

\* Advance to buildingElsewhere's deadline. A late builder can still publish.
Expire ==
    /\ hint /\ hint' = FALSE
    /\ UNCHANGED <<reader, pc, object, first, waits, crashes, drops>>

\* trim removes the key under pressure from an unrelated upload.
Evict ==
    /\ object # 0 /\ drops < Evictions
    /\ object' = 0 /\ first' = 0 /\ drops' = drops + 1
    /\ UNCHANGED <<reader, pc, hint, waits, crashes>>

\* recoverStorage after a process restart. An interrupted transfer fails.
Restart ==
    /\ crashes < Restarts /\ crashes' = crashes + 1
    /\ pc' = [w \in Workers |-> IF pc[w] = "staged" THEN "gone" ELSE pc[w]]
    /\ object' = IF Fault = "lost" THEN 0 ELSE object
    /\ hint' = FALSE
    /\ UNCHANGED <<reader, first, waits, drops>>

\* A reader observes the ID of one required part in the published index.
\* An eviction can intervene before snapshot.restore opens that part.
ReadIndex ==
    /\ reader = 0 /\ object \in Workers
    /\ reader' = object
    /\ UNCHANGED <<pc, object, first, hint, waits, crashes, drops>>

Restore ==
    /\ reader \in Workers
    /\ reader' = IF reader = object THEN 3 ELSE IF Fault = "incomplete" THEN 4 ELSE 5
    /\ UNCHANGED <<pc, object, first, hint, waits, crashes, drops>>

WholeSnapshot == reader # 4

Work(w) == Lookup(w) \/ Stage(w) \/ Publish(w) \/ Abandon(w)
Done == \A w \in Workers : pc[w] \in {"stored", "duplicate", "hit", "gone"}
Next == (\E w \in Workers : Work(w)) \/ Expire \/ Evict \/ Restart \/ ReadIndex \/ Restore \/ (Done /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars /\ WF_vars(Expire) /\ (\A w \in Workers : WF_vars(Work(w)))

Complete == object \in 0..2
Immutable == object \in Workers => object = first
Durable == first # 0 => object # 0
BoundedWait == waits <= 1
Progress == <>Done
NoSuccessYet == ~("stored" \in {pc[w] : w \in Workers} /\ "duplicate" \in {pc[w] : w \in Workers})
============================================================================
