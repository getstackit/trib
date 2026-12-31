-------------------------- MODULE Quarantine --------------------------
EXTENDS Naturals
CONSTANTS Breaks, Crashes, Fault

\* One queue owner at a time. Each break adds two first-parent commits,
\* an independent good change and a reproducible culprit. With waiting
\* work a repair appends a commit restoring the last verified tree.
Pair(i) == {2*i-1, 2*i}
Good == {2*i : i \in 1..Breaks}
Removed(n) == UNION {Pair(i) : i \in 1..n}
VARIABLES head, broken, round, report, returned, local, crashes, error
refs == <<head,broken,round,report,returned>>
vars == <<refs,local,crashes,error>>
Queue(n,items) == [id |-> n, suspects |-> items]
Idle(items) == [pc |-> "idle", items |-> items]
Init ==
    /\ head = 0 /\ broken = FALSE /\ round = 0 /\ report = Queue(0,{})
    /\ returned = {} /\ local = Idle({}) /\ crashes = 0 /\ error = ""

Break ==
    /\ ~broken /\ round < Breaks /\ broken' = TRUE /\ head' = head+1
    /\ UNCHANGED <<round,report,returned,local,crashes,error>>
Move(s) == local' = s /\ UNCHANGED <<refs,crashes,error>>
Inspect ==
    /\ local.pc = "idle" /\ (broken \/ local.items # {})
    /\ Move([pc |-> IF broken THEN "retry" ELSE "sort", base |-> head, items |-> local.items])

\* quarantine.go quarantine confirms failure. sort tests replayed changes
\* on a side branch. A real push still has to lease the checked head.
Plan ==
    \/ local.pc = "retry" /\ Move([local EXCEPT !.pc = "repair"])
    \/ local.pc = "sort" /\
       Move([pc |-> "restore", base |-> local.base,
             items |-> IF Fault = "culprit" THEN local.items ELSE local.items \cap Good])
Push ==
    /\ local.pc \in {"repair","restore"}
    /\ IF local.base # head /\ Fault # "lease" THEN Move(Idle(local.items))
       ELSE /\ head' = head+1 /\ UNCHANGED crashes
            /\ error' = CASE local.base # head -> "overwrite"
                          [] local.pc = "restore" /\ local.items \cap returned # {} -> "twice"
                          [] OTHER -> error
            /\ IF local.pc = "repair"
               THEN LET n == round+1
                        items == local.items \cup Pair(n)
                    IN /\ round' = n /\ broken' = FALSE /\ UNCHANGED returned
                       \* landing_push.go push includes the new queue report.
                       \* Before the fix this was the previous quarantine.
                       /\ report' = IF Fault = "late" THEN report ELSE Queue(n,items)
                       /\ local' = [pc |-> "notify", items |-> items]
               ELSE /\ returned' = returned \cup local.items
                    /\ local' = [pc |-> "notify", items |-> {}]
                    /\ UNCHANGED <<round,broken,report>>
Notify ==
    /\ local.pc = "notify" /\ report' = Queue(round,local.items) /\ local' = Idle(local.items)
    /\ UNCHANGED <<head,broken,round,returned,crashes,error>>

\* lander.restoreQueue and resume. Commit trailers identify the latest
\* range even without its report. Only the matching report carries older
\* undecided changes. Put-back trailers survive a lost acknowledgement.
Crash ==
    /\ local.pc # "down" /\ crashes < Crashes
    /\ crashes' = crashes+1 /\ local' = [pc |-> "down"] /\ UNCHANGED <<refs,error>>
Resume ==
    /\ local.pc = "down"
    /\ LET suspects == IF report.id = round THEN report.suspects ELSE Pair(round)
       IN Move(Idle(IF Fault = "again" THEN suspects ELSE suspects \ returned))

Work == Inspect \/ Plan \/ Push \/ Notify \/ Resume
Next == Work \/ Break \/ Crash \/ UNCHANGED vars
Spec == Init /\ [][Next]_vars /\ WF_vars(Work)
NoOverwrite == error # "overwrite"
NoDuplicate == error # "twice"
SafeTree == returned \subseteq Good
Tracked == local.pc = "idle" => ((Removed(round) \cap Good) \ returned) \subseteq local.items
Drained == <>([](~broken /\ (Removed(round) \cap Good) \subseteq returned))
NoSuccessYet == ~(round = Breaks /\ crashes > 0 /\ returned = Good /\ local = Idle({}))
======================================================================
