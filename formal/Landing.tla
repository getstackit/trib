--------------------------- MODULE Landing ---------------------------
EXTENDS Naturals, FiniteSets, Sequences
CONSTANTS Watchers, Attempts, Fault

\* A's clients each hand over the SAME commit under a fresh marker.
\* B is an independent submission. X is an unrelated push to main.
\* A rewrite withdraws A until a new handover. No marker resurrection.
A == 1..Attempts
B == Attempts + 1
\* Request 2 pins B in its marker. It cannot join B's batch.
Ordered(base,batch) == Attempts < 2 \/ 2 \notin batch \/ "B" \in base
IDs == A \cup {B}
Work(i) == IF i = B THEN "B" ELSE "A"
Works(ids) == {Work(i) : i \in ids}
HasA(t) == t \in {"tip", "ahead"}
Tree(base, batch) == base \cup Works(batch)
\* A alone breaks the build. B fixes it even if A is the first merge.
Pass(t) == "A" \notin t \/ "B" \in t \/ "X" \in t

VARIABLES tip, refs, clients, main, owed, history, workers, error
remote == <<tip, refs, clients, main, owed, history, error>>
vars == <<remote, workers>>
Idle == [pc |-> "idle"]
Init ==
    /\ tip = "absent" /\ refs = {} /\ main = {}
    /\ clients = [i \in IDs |-> [pc |-> "new"]]
    /\ owed = {} /\ history = <<>> /\ error = ""
    /\ workers = [w \in 1..Watchers |-> Idle]

\* requests.go publishRequest reads the expected marker before git.Push.
Slot(i) == IF i = B THEN refs \cap {B} ELSE refs \cap A
Prepare(i) ==
    /\ clients[i].pc = "new" /\ Work(i) \notin main
    /\ clients' = [clients EXCEPT ![i] = [pc |-> "ready", old |-> Slot(i)]]
    /\ UNCHANGED <<tip, refs, main, owed, history, workers, error>>
Submit(i) ==
    /\ clients[i].pc = "ready"
    /\ clients[i].old = Slot(i)
    /\ i = B \/ tip \in {"absent","tip"}
    /\ clients' = [clients EXCEPT ![i] = [pc |-> "done"]]
    /\ refs' = (refs \ Slot(i)) \cup {i}
    /\ tip' = IF i = B THEN tip ELSE "tip"
    /\ owed' = (owed \ Slot(i)) \cup (IF Work(i) \in main THEN {} ELSE {i})
    /\ UNCHANGED <<main, history, workers, error>>

Advance ==
    /\ tip = "tip" /\ tip' = "ahead"
    /\ UNCHANGED <<refs, clients, main, owed, history, workers, error>>
Rewrite ==
    /\ HasA(tip) /\ tip' = "absent"
    /\ owed' = owed \ A
    /\ UNCHANGED <<refs, clients, main, history, workers, error>>
Withdraw ==
    /\ refs \cap A # {}
    /\ refs' = refs \ A /\ owed' = owed \ A
    /\ UNCHANGED <<tip, clients, main, history, workers, error>>
External ==
    /\ "X" \notin main /\ main' = main \cup {"X"}
    /\ UNCHANGED <<refs, clients, tip, owed, history, workers, error>>

Set(w, s) == workers' = [workers EXCEPT ![w] = s]
Local(w, s) == Set(w, s) /\ UNCHANGED remote

\* Repo.scan and includeEarlier see a local mirror assembled over time.
\* B's source never goes away, so only its marker needs observing.
Scan(w, s) ==
    \/ s.pc = "idle" /\ Local(w, [pc |-> "branch", base |-> main])
    \/ s.pc = "branch" /\ Local(w, [pc |-> "readA", base |-> s.base, saw |-> tip])
    \/ s.pc = "readA" /\ Local(w, [pc |-> "markers", base |-> s.base, saw |-> s.saw, a |-> refs \cap A])
    \/ /\ s.pc = "markers"
       /\ LET seen == s.a \cup (refs \cap {B})
              stale == {i \in seen : (Work(i) \in s.base /\ Fault # "resubmit") \/ (i \in A /\ ~HasA(s.saw))}
          IN \/ \E i \in stale :
                    Local(w, [pc |-> "confirm", saw |-> s.saw, id |-> i])
             \/ \E batch \in (SUBSET (seen \ stale)) \ {{}} :
                    /\ (Fault = "order" \/ Ordered(s.base,batch))
                    /\ Local(w, [pc |-> "check", base |-> s.base, batch |-> batch])

\* cleanRequests (acd706604). RemoteRefs and leased deletion are separate.
Cleanup(w, s) ==
    \/ /\ s.pc = "confirm" /\ (Fault = "partial" \/ s.id = B \/ s.saw = tip)
       /\ Local(w, [pc |-> "delete", id |-> s.id])
    \/ /\ s.pc = "delete" /\ (s.id \in refs \/ Fault = "cleanup")
       /\ refs' = refs \ Slot(s.id) /\ Set(w, Idle)
       /\ UNCHANGED <<tip, clients, main, owed, history, error>>

\* prepareLanding, guardRequests and apply. Branches are observed again
\* but only main and the markers are leased in landing_push.go.
Check(w, s) ==
    \/ /\ s.pc = "check"
       /\ LET tree == Tree(s.base, s.batch)
          IN /\ Pass(tree) \/ Fault = "unchecked"
             /\ Local(w, [pc |-> "guard", base |-> s.base, batch |-> s.batch,
                           passed |-> IF Pass(tree) THEN tree ELSE {}])
    \/ /\ s.pc = "guard" /\ (s.batch \cap A = {} \/ HasA(tip))
       /\ Local(w, [s EXCEPT !.pc = "leases"])
    \/ /\ s.pc = "leases" /\ (s.batch \cap A) \subseteq refs
       /\ Local(w, [s EXCEPT !.pc = "leaseB"])
    \/ /\ s.pc = "leaseB" /\ (s.batch \cap {B}) \subseteq refs
       /\ Local(w, [s EXCEPT !.pc = "push"])

Landed == UNION {history[j] : j \in DOMAIN history}
Push(w, s) ==
    /\ s.pc = "push"
    /\ main = s.base \/ Fault = "base"
    /\ s.batch \subseteq refs \/ (Fault = "marker" /\ Works(s.batch) \subseteq Works(refs))
    /\ main' = Tree(s.base, s.batch)
    /\ refs' = refs \ {i \in refs : Work(i) \in Works(s.batch)}
    /\ owed' = owed \ s.batch
    /\ history' = Append(history, s.batch)
    /\ error' = CASE main # s.base -> "main"
                   [] ~(s.batch \subseteq refs) -> "marker"
                   [] s.passed # main' -> "check"
                   [] OTHER -> error
    /\ UNCHANGED <<clients, tip>>
    /\ Set(w, Idle) \/ Set(w, [pc |-> "lost", batch |-> s.batch, base |-> s.base])

\* recoverPush recognizes the merge even after further pushes. A crash
\* discards the entire plan. Rejected leases and failed checks also rescan.
Recover(w, s) ==
    \/ s.pc = "lost" /\ Local(w, [pc |-> "resolve", found |-> s.batch \subseteq Landed,
                                   base |-> s.base, batch |-> s.batch])
    \/ s.pc = "resolve" /\ Local(w, IF s.found THEN Idle ELSE [s EXCEPT !.pc = "guard"])
    \/ s.pc # "idle" /\ Local(w, Idle)

Next ==
    \/ \E i \in IDs : Prepare(i) \/ Submit(i)
    \/ Advance \/ Rewrite \/ Withdraw \/ External
    \/ \E w \in 1..Watchers :
        LET s == workers[w] IN
        Scan(w,s) \/ Cleanup(w,s) \/ Check(w,s) \/ Push(w,s) \/ Recover(w,s)

\* After disruptions stop, one watcher keeps taking steps. If a passing
\* choice recurs at selection, it must eventually take one. A broken A
\* on its own can wait forever. B can always pass.
Step == LET s == workers[1] IN Scan(1,s) \/ Check(1,s) \/ Cleanup(1,s) \/ Push(1,s)
PickPassing == /\ workers[1].pc = "markers" /\ Scan(1,workers[1])
               /\ workers'[1].pc = "check"
               /\ Pass(Tree(workers'[1].base, workers'[1].batch))
Reset == Recover(1,workers[1]) /\ ENABLED Step
Fair == Init /\ [][Next]_vars /\ WF_vars(Step \/ Recover(1,workers[1]))
        /\ SF_vars(PickPassing) /\ <>[][~Reset]_vars
Drain == <>[](owed = {} \/ ~Pass(Tree(main, owed)) \/ (owed = {2} /\ ~Ordered(main,owed)))
Prerequisite == \A w \in 1..Watchers :
    workers[w].pc = "check" => Ordered(workers[w].base, workers[w].batch)

NoSilentLoss == owed \subseteq refs
Once == \A j,k \in DOMAIN history : j # k => Works(history[j]) \cap Works(history[k]) = {}
MarkerMatched == error # "marker"
MainMatched == error # "main"
FinalTreeChecked == error # "check"
NoSuccessYet == ~(\E w \in 1..Watchers :
    workers[w].pc = "resolve" /\ workers[w].found /\ Cardinality(workers[w].batch) = 2 /\ tip = "ahead")
======================================================================
