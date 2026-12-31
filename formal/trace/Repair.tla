------------------------------ MODULE Repair ------------------------------
EXTENDS Quarantine, Json, Sequences, FiniteSets

\* Two independent pairs pushed to main by sim_quarantine_trace_test.go.
\* Other clients' landings do not touch those files. Infer Inspect, Plan
\* and Notify between observed pushes. Keep crash and recovery separate.
Traces == JsonDeserialize("trace.json")
VARIABLES index, cursor
trace == Traces[index]
rows == trace.Rows
Begin == Init /\ index \in DOMAIN Traces /\ cursor = 1
Consume == cursor' = cursor+1
Matches(seq, items) ==
    /\ Len(seq) = Cardinality(items)
    /\ {seq[i] : i \in DOMAIN seq} = items

\* The repair commit names the latest range. Only the matching report
\* from the SAME transaction carries forward earlier undecided changes.
Publication(r) ==
    /\ Push /\ head' = head+1 /\ Consume
    /\ Matches(r.Live, returned')
    /\ IF local.pc = "repair"
       THEN /\ r.Kind = "repair" /\ Matches(r.Items, Pair(round'))
            /\ r.Current /\ Matches(r.Suspects, report'.suspects)
       ELSE /\ r.Kind = "restore" /\ Matches(r.Items, local.items)

Advance ==
    /\ UNCHANGED index
    /\ LET r == rows[cursor] IN
       CASE r.Kind = "restart" ->
              IF local.pc = "down" THEN Resume /\ Consume
              ELSE /\ local.pc = "notify" /\ round = Breaks
                   /\ (trace.After = "put back") = (returned = Good)
                   /\ Crash /\ UNCHANGED cursor
         [] local.pc = "notify" -> Notify /\ UNCHANGED cursor
         [] r.Kind = "break" ->
              /\ Break /\ Consume /\ r.Items = <<2*round+1>>
              /\ Matches(r.Live, Pair(round+1) \cup returned)
         [] local.pc \in {"repair","restore"} -> Publication(r)
         [] OTHER -> (Inspect \/ Plan) /\ UNCHANGED cursor

Done == cursor > Len(rows)
Allowed == IF Done THEN round = Breaks /\ ~broken /\ returned = Good /\ crashes = 1
           ELSE ENABLED Advance
Follow == IF Done THEN UNCHANGED <<vars,index,cursor>> ELSE Advance
============================================================================
