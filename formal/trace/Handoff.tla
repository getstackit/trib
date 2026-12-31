--------------------------- MODULE Handoff ---------------------------
EXTENDS Takeover, Json

\* Project one atomic landing at a time onto Takeover's single request.
\* Writer 1's initial queue claim establishes Takeover.Init. Later
\* claims are observed in the log, even when no queue ref changed.
Trace == JsonDeserialize("trace.json")
VARIABLE cursor
Begin ==
    /\ Init /\ Trace[1].Claim /\ Trace[1].Writer = 1
    /\ cursor = 1

Match(tx,w,s) ==
    /\ s.pc = "push" /\ Publish(w,s)
    /\ IF tx.Claim
       THEN s.kind = "claim" /\ Owner' = w /\ Len(log') = Len(log)+1
       ELSE /\ s.kind = "land" /\ main' = main+1
            /\ (local'[w].pc = "lost") = tx.Lost
            \* An unchanged report may be omitted. An observed write
            \* requires permission, even when the landing itself is legal.
            /\ tx.Report => s.writes

Follow ==
    /\ cursor < Len(Trace)
    /\ LET tx == Trace[cursor+1] IN
       \/ /\ Next /\ UNCHANGED <<main,log,cursor>>
          /\ quiet' => (quiet \/ tx.Quiet)
       \/ /\ cursor' = cursor + 1 /\ tx.Writer \in DOMAIN local
          /\ Match(tx,tx.Writer,local[tx.Writer])

Unmatched == ~(cursor = Len(Trace) /\ landed = 1)
======================================================================
