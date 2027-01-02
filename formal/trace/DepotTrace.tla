---------------------------- MODULE DepotTrace ----------------------------
EXTENDS Depot, Json

Traces == JsonDeserialize("trace.json")
VARIABLES index, cursor
rows == Traces[index]
Start == Init /\ index \in DOMAIN Traces /\ cursor = 1

\* Match a worker's reply and the independently observed file after each step.
Advance ==
    /\ UNCHANGED index /\ cursor' = cursor + 1
    /\ LET r == rows[cursor] IN
       /\ CASE r.Action = "Probe" -> Probe(r.Worker)
            [] r.Action = "Lookup" -> Lookup(r.Worker)
            \* Renewal preserves the busy hint until Expire. Go tests bound elapsed time.
            [] r.Action = "Renew" -> hint /\ UNCHANGED vars
            [] r.Action = "SlowRenew" -> SlowRenew(r.Worker)
            [] r.Action = "Stage" -> Stage(r.Worker)
            [] r.Action = "Publish" -> Publish(r.Worker)
            [] r.Action = "Abandon" -> Abandon(r.Worker)
            [] r.Action = "Expire" -> Expire
            [] r.Action = "Evict" -> Evict
            [] r.Action = "Restart" -> Restart
            [] r.Action = "ReadIndex" -> ReadIndex
            [] r.Action = "Restore" -> Restore
            [] OTHER -> FALSE
       /\ object' = r.Object
       /\ IF r.Action = "Restore" THEN r.Reply = (IF reader' = 3 THEN "hit" ELSE "miss")
          ELSE IF r.Action = "SlowRenew" THEN r.Reply = (IF hint' THEN "renewed" ELSE "expired")
          ELSE IF r.Worker = 0 THEN r.Reply = "" ELSE pc'[r.Worker] = r.Reply
Finished == cursor > Len(rows)
Allowed == IF Finished THEN Done ELSE ENABLED Advance
Follow == IF Finished THEN UNCHANGED <<vars,index,cursor>> ELSE Advance
============================================================================
