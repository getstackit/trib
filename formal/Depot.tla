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

\* A GET can miss in os.Open before another worker links its upload.
\* Lookup without Probe collapses the two steps when nothing intervenes.
Probe(w) ==
    /\ pc[w] = "new" /\ object = 0
    /\ pc' = [pc EXCEPT ![w] = "miss"]
    /\ UNCHANGED <<reader, object, first, hint, waits, crashes, drops>>

\* openAfterMiss reopens under the publication lock before setting a hint.
\* Collapse repeated busy probes into one wait until publication,
\* restart or the end of the build window.
Lookup(w) ==
    /\ pc[w] \in {"new", "miss"} \/ (pc[w] = "wait" /\ ~hint)
    /\ LET busy == hint \/ (Fault = "timeout" /\ pc[w] = "wait")
           present == object # 0 /\ ~(Fault = "stale" /\ pc[w] = "miss")
           result == IF present THEN "hit" ELSE IF busy THEN "wait" ELSE "build"
       IN /\ pc' = [pc EXCEPT ![w] = result]
          /\ waits' = IF result = "wait" THEN waits + 1 ELSE waits
          /\ hint' = (hint \/ ~present)
    /\ UNCHANGED <<reader, object, first, crashes, drops>>

NoHintOnHit == object # 0 => ~hint

\* HEAD starts during the lease and stalls in ServeHTTP's header section
\* with the lock held until expiry. Only time advances during this step.
\* The other worker has never claimed the hint, so w owns it.
PeerHasNotBuilt(w) == pc[3-w] \in {"new", "miss", "wait"}
SlowRenew(w) ==
    /\ pc[w] = "build" /\ hint /\ PeerHasNotBuilt(w)
    /\ pc' = [pc EXCEPT ![w] = "late"]
    /\ LET lease == 30
           start == 20
           decision == start + 11
           sample == IF Fault = "clock" THEN start ELSE decision
       IN hint' = (sample < lease /\ decision < sample + lease)
    /\ UNCHANGED <<reader, object, first, waits, crashes, drops>>

NoRevival == \A w \in Workers : (pc[w] = "late" /\ PeerHasNotBuilt(w)) => ~hint

\* service.put streams into a temporary file outside the publication lock.
Stage(w) ==
    /\ pc[w] \in {"build", "late"}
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
    /\ pc[w] \in {"build", "late", "staged"}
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
    /\ pc' = [w \in Workers |-> IF pc[w] \in {"miss", "staged"} THEN "gone" ELSE pc[w]]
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

Work(w) == Probe(w) \/ Lookup(w) \/ SlowRenew(w) \/ Stage(w) \/ Publish(w) \/ Abandon(w)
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
