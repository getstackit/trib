------------------------ MODULE ContinuityTrace -----------------------
EXTENDS Continuity, Json, Sequences

Traces == JsonDeserialize("trace.json")
VARIABLES index, cursor
rows == Traces[index]
Begin == Init /\ index \in DOMAIN Traces /\ cursor = 1
Advance ==
    /\ UNCHANGED index /\ cursor' = cursor + 1
    /\ LET r == rows[cursor] IN
       /\ CASE r.Action = "Repair" -> Repair
            [] r.Action = "Land" -> Land
            [] r.Action = "Compact" -> Compact
            [] r.Action = "Launch" -> Launch
            [] r.Action = "ArmCrash" -> ArmCrash
            [] r.Action = "Collect" -> Collect
            [] r.Action = "Confirm" -> Confirm
            [] r.Action = "Crash" -> Crash
            [] r.Action = "Restart" -> Restart
            [] OTHER -> FALSE
       /\ queue' = r.Queue /\ marker' = r.Marker /\ restored' = r.Restored
       /\ phase' = r.Phase /\ effects' = r.Effects
Done == cursor > Len(rows)
Allowed == IF Done THEN Settled ELSE ENABLED Advance
Follow == IF Done THEN UNCHANGED <<vars,index,cursor>> ELSE Advance
========================================================================
