---------------------------- MODULE Recovery ----------------------------
EXTENDS Rollout, Json, Sequences

\* One effectful release step. Each row is sampled after promoter.round
\* and completion of any local process, before the next round collects it.
Traces == JsonDeserialize("trace.json")
VARIABLES index, cursor
trace == Traces[index]
rows == trace.Rows
\* Both fixtures start and collect. Interruption adds a poll and a refusal.
retryAt == IF trace.Interrupted THEN 5 ELSE 3
worker == IF cuts = 0 THEN 1 ELSE 2
job == workers[worker]
request == rows[IF id = 1 THEN 1 ELSE retryAt]
Begin == Init /\ index \in DOMAIN Traces /\ cursor = 1

Effects ==
    LET first == <<rows[1].ID, trace.Candidate>> IN
        IF id = 1 THEN first ELSE first \o <<request.ID, trace.Candidate>>
Same(r) ==
    /\ r.ID = request.ID /\ r.Automatic = request.Automatic
    /\ r.Commit = trace.Candidate /\ r.Plan = trace.Candidate
    /\ r.Effects = Effects
NextRow == cursor' = cursor+1

\* Infer Read and Claim. Compare the durable attempt token with the
\* process the Go watcher actually started, and the log with both IDs.
Launch(r) ==
    /\ Start(worker, job) /\ NextRow
    /\ Same(r) /\ r.State = "deploying" /\ ~r.Uncertain
    /\ r.Running = "release" /\ r.Done = 0 /\ r.Attempt # "" /\ r.Local = r.Attempt
    /\ IF id = 1 THEN r.Automatic
       ELSE /\ r.ID # rows[1].ID /\ r.Attempt # rows[1].Attempt
            /\ trace.Interrupted \/ r.Automatic

Outcome(r) ==
    /\ Same(r) /\ NextRow
    /\ IF id = 1
       THEN /\ r.State = "failed" /\ r.Done = 0
            /\ IF trace.Interrupted
               THEN Interrupted(worker,job) /\ r.Uncertain /\ r.Local = ""
               ELSE Finish(worker,job) /\ phase' = "failed" /\ ~r.Uncertain
       ELSE /\ Finish(worker,job) /\ phase' = "confirm"
            /\ r.State = "deploying" /\ ~r.Uncertain /\ r.Done = 1
            /\ r.Running = "" /\ r.Live # trace.Candidate

\* After a restart the first automatic poll must leave the failed
\* promotion alone. Even an explicit queued automatic ask is refused.
Held(r) ==
    /\ ~(ENABLED Retry(TRUE)) /\ NextRow /\ r.Effects = Effects
    /\ IF cursor = 3
       THEN UNCHANGED vars /\ Same(r) /\ r.State = "failed" /\ r.Uncertain
       ELSE /\ Refuse /\ r.State = "refused" /\ r.Automatic /\ r.Commit = trace.Candidate
            /\ r.ID # request.ID /\ r.ID # rows[retryAt].ID

Confirmation(r) ==
    /\ Same(r) /\ r.Done = 1 /\ ~r.Uncertain /\ NextRow
    /\ IF r.State = "deploying" THEN UNCHANGED vars
       ELSE Publish(worker,job) /\ r.State = "done" /\ phase' = "done"

Advance ==
    /\ UNCHANGED index
    /\ LET r == rows[cursor] IN
       CASE phase = "ready" ->
              UNCHANGED cursor /\ (Read(worker,job) \/ Claim(worker,job))
         [] job.pc = "start" -> Launch(r)
         [] phase = "running" ->
              IF trace.Interrupted /\ id = 1 /\ cuts = 0
              THEN Crash(worker) /\ UNCHANGED cursor
              ELSE IF job = Idle THEN Read(worker,job) /\ UNCHANGED cursor ELSE Outcome(r)
         [] phase \in {"failed","unknown"} ->
              IF cursor < retryAt THEN Held(r)
              ELSE Retry(r.Automatic) /\ UNCHANGED cursor
         [] phase = "confirm" ->
              IF r.State = "deploying" \/ job.pc = "publish" THEN Confirmation(r)
              ELSE /\ UNCHANGED cursor
                   /\ IF job = Idle THEN Read(worker,job)
                      ELSE Observe(worker,job) /\ workers'[worker].match = (r.Live = trace.Candidate)
         [] OTHER -> FALSE

Done == cursor > Len(rows)
Allowed == IF Done THEN phase = "done" ELSE ENABLED Advance
Follow == IF Done THEN UNCHANGED <<vars,index,cursor>> ELSE Advance
============================================================================
