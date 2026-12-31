---------------------------- MODULE Promotion ----------------------------
EXTENDS Deployment, Json, Sequences

\* One watcher, five changes on main. Fast in Deployment is a static
\* upper bound. Require a real preceding fast publication as well.
Traces == JsonDeserialize("trace.json")
VARIABLES index, cursor, passed, booted, pending, authorized
rows == Traces[index].Rows
extra == <<passed,booted,pending,authorized>>
Start ==
    /\ Init /\ fast = 0..Last
    /\ index \in DOMAIN Traces /\ cursor = 1
    /\ passed = {} /\ booted = FALSE /\ pending = "" /\ authorized = 0

\* Infer the local checks at publication. These schedules have stable
\* staging during the check. The first tag establishes Deployment.Init.
StageRow(r) ==
    /\ site = r.Target /\ site \in passed
    /\ UNCHANGED <<passed,pending,authorized>>
    /\ IF ~booted
       THEN /\ tag = site /\ r.Past = <<>> /\ booted' = TRUE
            /\ cursor' = cursor+1 /\ UNCHANGED vars
       ELSE /\ Verify(1) /\ UNCHANGED booted
            /\ IF local[1].pc = "push"
               THEN /\ tag' = r.Target /\ past' = {r.Past[i] : i \in DOMAIN r.Past}
                    /\ cursor' = cursor+1
               ELSE UNCHANGED cursor

\* A request and its decision are separate publications. Close the
\* single-request projection only once Accept has actually succeeded.
Decision(r) ==
    /\ r.ID = pending /\ r.From = ask.from /\ r.Target = ask.target
    /\ UNCHANGED <<passed,booted>>
    /\ IF ask.pc = "accepted"
       THEN /\ cursor' = cursor+1 /\ pending' = "" /\ authorized' = ask.target
            /\ ask' = Idle /\ UNCHANGED <<stage,prod,error>>
       ELSE /\ UNCHANGED <<cursor,pending,authorized>>
            /\ (ReadPass \/ Review \/ Accept) /\ ask'.pc # "refused"

Advance ==
    /\ UNCHANGED index
    /\ LET r == rows[cursor] IN
       CASE r.Kind = "stage" -> StageRow(r)
         [] r.Kind = "accept" -> Decision(r)
         [] r.Kind = "ask" ->
            /\ booted /\ Request /\ ask'.target = r.Target /\ ask'.from = r.From
            /\ pending' = r.ID /\ cursor' = cursor+1 /\ UNCHANGED <<passed,booted,authorized>>
         [] r.Kind = "fast" ->
            /\ passed' = passed \cup {r.Target} /\ cursor' = cursor+1
            /\ UNCHANGED <<vars,booted,pending,authorized>>
         [] r.Kind = "site" ->
            /\ (Change \/ UNCHANGED vars) /\ site' = r.Target
            /\ cursor' = cursor+1 /\ UNCHANGED extra
         [] r.Kind = "prod" ->
            /\ (ObserveProd \/ UNCHANGED vars) /\ prod' = r.Target /\ prod' = authorized
            /\ cursor' = cursor+1 /\ UNCHANGED extra
         [] OTHER -> FALSE

Done == cursor > Len(rows)
Allowed == IF Done THEN booted /\ ask = Idle /\ prod = Last ELSE ENABLED Advance
Follow == IF Done THEN UNCHANGED <<vars,index,cursor,extra>> ELSE Advance
============================================================================
