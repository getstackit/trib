---------------------------- MODULE Replay ----------------------------
EXTENDS Landing, Json

\* Two good clients, one request each. Local steps are hidden. Each
\* visible step must match one complete publication from party.arrived.
AllPass(tree) == TRUE
Trace == JsonDeserialize("trace.json")
Visible(tx) == tx.Main # "" \/ Len(tx.Markers) > 0
Pushes == SelectSeq(Trace.Pushes, Visible)
Branch(i) == IF i = B THEN "client1-0" ELSE "client0-0"

VARIABLES cursor, head, ids, copies
observed == <<cursor,head,ids,copies>>
Begin ==
    /\ Init /\ cursor = 0 /\ head = Trace.Initial
    /\ ids = [i \in IDs |-> ""]
    /\ copies = [i \in IDs |-> {}]

\* publishRequest can retry under refs/heads after losing a reply.
\* Only the first publication creates a logical request. An extra
\* identical copy and cleanup of a redundant copy are stuttering steps.
Marker(tx,m,i) ==
    /\ m.Branch = Branch(i)
    /\ m.Old = (IF m.Fallback \in copies[i] THEN ids[i] ELSE "")
    /\ UNCHANGED head
    /\ IF m.New # ""
       THEN /\ tx.Writer = 0 /\ tx.Atomic
            /\ copies' = [copies EXCEPT ![i] = @ \cup {m.Fallback}]
            /\ IF ids[i] = ""
               THEN /\ Submit(i) /\ ids' = [ids EXCEPT ![i] = m.New]
                    /\ \A j \in IDs : ids[j] # m.New
               ELSE /\ ids[i] = m.New /\ UNCHANGED <<vars,ids>>
       ELSE /\ tx.Writer > 0 /\ m.Old # ""
            /\ Cardinality(copies[i]) > 1 \/ i \in Landed
            /\ copies' = [copies EXCEPT ![i] = @ \ {m.Fallback}]
            /\ UNCHANGED <<vars,ids>>

\* Match both the leased deletions and the independent Trib-Landed
\* trailers on main's first-parent history against the verified batch.
Consume(tx,w,s) ==
    /\ s.pc = "push" /\ tx.Atomic /\ tx.Base = head /\ tx.Main # head
    /\ Len(tx.Landed) = Cardinality(s.batch) /\ Len(tx.Markers) = Len(tx.Landed)
    /\ \A i \in s.batch :
          /\ \E j \in DOMAIN tx.Landed : tx.Landed[j] = ids[i]
          /\ \E m \in {tx.Markers[j] : j \in DOMAIN tx.Markers} :
              /\ m.Branch = Branch(i) /\ m.Old = ids[i] /\ m.New = ""
              /\ m.Fallback \in copies[i]
    /\ Push(w,s) /\ (workers'[w].pc = "lost") = tx.Lost
    /\ head' = tx.Main /\ UNCHANGED ids
    /\ copies' = [i \in IDs |-> copies[i] \
        {tx.Markers[j].Fallback : j \in {k \in DOMAIN tx.Markers : tx.Markers[k].Branch = Branch(i)}}]

Follow ==
    \/ /\ Next /\ UNCHANGED <<refs,main,history,observed>>
    \/ /\ cursor < Len(Pushes) /\ cursor' = cursor + 1
       /\ LET tx == Pushes[cursor'] IN
          IF tx.Main = ""
          THEN /\ Len(tx.Markers) = 1
               /\ \E i \in IDs : Marker(tx,tx.Markers[1],i)
          ELSE /\ tx.Writer \in DOMAIN workers
               /\ Consume(tx,tx.Writer,workers[tx.Writer])

Unmatched == ~(cursor = Len(Pushes) /\ Landed = IDs /\ main = {"A","B"})
=======================================================================
