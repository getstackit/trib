----------------------- MODULE PublicationTrace -----------------------
EXTENDS Publication, Json

Traces == JsonDeserialize("trace.json")
VARIABLES index, cursor
rows == Traces[index]
Start == Init /\ index \in DOMAIN Traces /\ cursor = 1
Advance ==
    /\ UNCHANGED index /\ cursor' = cursor + 1
    /\ LET r == rows[cursor] IN
       /\ CASE r.Action = "MirrorFailure" -> MirrorFailure
            [] r.Action = "LostReply" -> LostReply
            [] r.Action = "Rejected" -> Rejected
            [] r.Action = "Other" -> Other
            [] r.Action = "Compact" -> Compact
            [] r.Action = "Refresh" -> Refresh
            [] r.Action = "ReadFailure" -> ReadFailure
            [] r.Action = "Retry" -> Retry
            [] OTHER -> FALSE
       /\ log' = r.Log /\ receipt' = r.Receipt
       /\ r.Failed = (r.Action \notin {"Retry", "Other", "Compact", "Refresh"})
Done == cursor > Len(rows)
Allowed == IF Done THEN phase = "done" ELSE ENABLED Advance
Follow == IF Done THEN UNCHANGED <<vars,index,cursor>> ELSE Advance
========================================================================
