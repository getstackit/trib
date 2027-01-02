---------------------------- MODULE ResizeTrace ----------------------------
EXTENDS Resize, Json

Traces == JsonDeserialize("trace.json")
VARIABLES index, cursor
rows == Traces[index]
Start == Init /\ index \in DOMAIN Traces /\ cursor = 1
Advance ==
    /\ UNCHANGED index /\ cursor' = cursor + 1
    /\ LET r == rows[cursor] IN
       CASE r.Action = "PageReady" -> PageReady
         [] r.Action = "StartResize" -> StartResize
         [] r.Action = "FinishResize" -> FinishResize
         [] r.Action = "Skip" -> Skip
         [] r.Action = "Undated" -> Undated
         [] r.Action = "Replace" -> Replace
         [] r.Action = "Poll" -> Poll /\ decision' = r.Decision
         [] OTHER -> FALSE
Done == cursor > Len(rows)
Allowed == IF Done THEN decision # "waiting" ELSE ENABLED Advance
Follow == IF Done THEN UNCHANGED <<vars,index,cursor>> ELSE Advance
============================================================================
