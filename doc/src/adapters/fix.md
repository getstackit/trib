# Fixers

An operator runs `trib fix team` to send an available repair to `trib-fix-team`.
Follow the [claim and handoff rules](../agents.md#writing-a-fixer) before starting a job.

```json
{"version":1,"ask":"fix","target":"main","branch":"catalog","commit":"abc123","request":"abc456",
 "owner":"fix/team/def","until":"2026-12-25T01:00:00Z","card":{"version":1,"kind":"handed-back","why":"test failed"}}
```

```json
{"accepted":true}
```
