--------------------------- MODULE Completion ---------------------------
EXTENDS Naturals
CONSTANT Fault
\* Two watchers observed the first deployment succeed. A slow watcher
\* can read a fresh tag after a replacement has already completed.
VARIABLES revision, tag, sample, target
vars == <<revision, tag, sample, target>>
Init == /\ revision = 0 /\ tag = "base" /\ sample = "none"
        /\ target \in {"rollback","hotfix","promotion"}
First == /\ revision = 0 /\ revision' = 1 /\ tag' = "first"
         /\ UNCHANGED <<sample,target>>
Replace == /\ revision = 1 /\ revision' = 2 /\ tag' = target
           /\ UNCHANGED <<sample,target>>
Read == /\ sample' = tag /\ UNCHANGED <<revision,tag,target>>
Reply ==
    /\ sample = tag
    /\ IF revision = 0 THEN First
       ELSE /\ tag' = IF Fault = "split" THEN "first" ELSE tag
            /\ UNCHANGED <<revision,sample,target>>
Next == First \/ Replace \/ Read \/ Reply
Consistent == revision = 2 => tag = target
=========================================================================
