-------------------------- MODULE Takeover --------------------------
EXTENDS Naturals, Sequences, FiniteSets
CONSTANTS Restarts, Interruptions, Fault

\* One queue, one ordinary request, at most one protected repair of the
\* original main. Writer numbers abstract (Began, ID). The log retains
\* only changes of writer, repair decisions and landing reports.
VARIABLES log, quiet, silent, main, marker, landed, local, failures, error
refs == <<log, quiet, silent, main, marker, landed, error>>
vars == <<refs, local, failures>>
Owner == IF log = <<>> THEN 1 ELSE log[Len(log)].writer
Active(w) == w < Owner /\ ~silent
Decisions(events) == {j \in DOMAIN events : events[j].kind = "repair"}
Idle == [pc |-> "idle"]
Claim == [pc |-> "read", kind |-> "claim", base |-> 0]
Stopped == [pc |-> "stopped"]
Init ==
    /\ log = <<>> /\ quiet = FALSE /\ silent = FALSE /\ main = 0 /\ marker = TRUE /\ landed = 0
    /\ local = <<Idle, Claim>> /\ failures = 0 /\ error = ""

Set(w,s) == local' = [local EXCEPT ![w] = s]
Move(w,s) == Set(w,s) /\ UNCHANGED <<refs, failures>>

\* planLanding, then eventLog.catchUp. A landing has its own leases
\* even if the accompanying report ultimately has to be omitted.
Plan(w,s) ==
    /\ s = Idle /\ marker
    /\ \E k \in (IF main = 0 THEN {"land","repair"} ELSE {"land"}) :
          Move(w,[pc |-> "read", kind |-> k, base |-> main])
Read(w,s) ==
    /\ s.pc = "read"
    /\ Move(w,[pc |-> "allow", kind |-> s.kind, base |-> s.base,
               parent |-> Len(log), owner |-> Owner])

\* takeover.go allowed, landing_push.go landsOnly. An old watcher
\* loses the right to publish the report, not the ordinary merge.
Allow(w,s) ==
    /\ s.pc = "allow"
    /\ LET blocked == w < s.owner /\ ~silent /\ Fault # "ownership"
       IN IF blocked /\ s.kind # "land" THEN Move(w,Idle)
          ELSE Move(w,[pc |-> "push", kind |-> s.kind, base |-> s.base,
                       parent |-> s.parent, writes |-> ~blocked])

\* preparePublication and git.Transaction. With only an ordinary merge
\* left, no report event needs to be appended. Conflicts retry from a
\* new log read. There is no lease on the wall clock.
Publish(w,s) ==
    /\ s.pc = "push"
    /\ IF s.writes /\ s.parent # Len(log) /\ Fault # "lease"
       THEN Move(w,[pc |-> "read", kind |-> s.kind, base |-> s.base])
       ELSE IF s.kind # "claim" /\ (main # s.base \/ ~marker)
       THEN Move(w,Idle)
       ELSE
         /\ log' = IF s.writes
                   THEN Append(SubSeq(log,1,s.parent),[writer |-> w, kind |-> s.kind])
                   ELSE log
         /\ quiet' = IF s.writes THEN FALSE ELSE quiet
         /\ silent' = IF s.writes THEN FALSE ELSE silent
         /\ main' = IF s.kind = "claim" THEN main ELSE main + 1
         /\ marker' = (marker /\ (s.kind # "land" \/ (Fault = "retain" /\ ~s.writes)))
         /\ landed' = IF s.kind = "land" THEN landed + 1 ELSE landed
         /\ error' = CASE s.writes /\ s.parent # Len(log) -> "fork"
                         [] s.writes /\ Active(w) -> "stale"
                         [] OTHER -> error
         /\ UNCHANGED failures
         /\ IF s.kind = "claim"
            THEN Set(w,[pc |-> "restore", at |-> Len(log'), saved |-> Decisions(log')])
            ELSE Set(w,Idle) \/ Set(w,[pc |-> "lost", at |-> main', filtered |-> ~s.writes])

\* restoreQueue uses readClaimed from the claimed event history. A later
\* decision can already be in flight when that local read takes place.
Recover(w,s) ==
    \/ /\ s.pc = "restore"
       /\ Move(w,[pc |-> "restored", at |-> s.at,
                  saved |-> IF Fault = "forget" THEN {} ELSE s.saved])
    \/ s.pc = "restored" /\ Move(w,Idle)
    \/ s.pc = "lost" /\ main >= s.at /\ Move(w,Idle)

Run(w) ==
    LET s == local[w] IN Plan(w,s) \/ Read(w,s) \/ Allow(w,s) \/ Publish(w,s) \/ Recover(w,s)
Live == {w \in DOMAIN local : local[w] # Stopped}
Interrupt(w) ==
    /\ failures < Interruptions /\ w \in Live
    /\ failures' = failures + 1 /\ UNCHANGED refs
    /\ Set(w,Stopped) \/ (local[w].pc = "push" /\ Set(w,Idle))
Restart ==
    /\ Len(local) < 2 + Restarts /\ Cardinality(Live) < 2
    /\ local' = Append(local,Claim) /\ UNCHANGED <<refs, failures>>
Timeout == ~quiet /\ quiet' = TRUE /\ silent' = TRUE /\ UNCHANGED <<log, main, marker, landed, local, failures, error>>

\* quiet is elapsed time. silent is what replay infers from the
\* writer timestamps. Compaction by an unrelated stage is not a claim.
Compact ==
    /\ silent' = (quiet /\ Fault # "heartbeat")
    /\ UNCHANGED <<log, quiet, main, marker, landed, local, failures, error>>
Silence == Owner > 1 => quiet = silent

Next ==
    \/ \E w \in 1..(2+Restarts) :
         LET s == IF w \in DOMAIN local THEN local[w] ELSE Stopped IN
         Plan(w,s) \/ Read(w,s) \/ Allow(w,s) \/ Publish(w,s) \/ Recover(w,s) \/ Interrupt(w)
    \/ Restart \/ Timeout \/ Compact
    \/ (~marker \/ Live = {}) /\ UNCHANGED vars

\* Finite faults. At least one process survives or restarts and is
\* scheduled whenever continuously runnable. Silence eventually expires.
Fair == Init /\ [][Next]_vars /\ WF_vars(Timeout)
        /\ <>[](Live # {})
        /\ \A w \in 1..(2+Restarts) : WF_vars(w \in DOMAIN local /\ Run(w))
Progress == <>~marker
Protected == error # "stale"
LinearLog == error # "fork"
Once == landed <= 1 /\ marker = (landed = 0)
Durable == /\ main = landed + Cardinality(Decisions(log))
           /\ \A w \in Live : LET s == local[w] IN
               s.pc = "restored" => s.saved = Decisions(SubSeq(log,1,s.at))
NoSuccessYet == ~(landed = 1 /\ Owner = 2 /\ ~quiet /\ local[1].pc = "lost"
                  /\ local[1].filtered /\ Decisions(log) # {})
=====================================================================
