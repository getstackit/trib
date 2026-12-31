# Graph

Use the [Go driver](../graph.md#go-driver) or [write a driver](../graph.md#writing-a-driver) for `trib impact -graph`.
For a planned edit, read the requested tree and account for the changed paths in `files`.

```json
{"version":1,"ask":"graph","tree":"efbf2344e42a876e5df073195e17f4491480df42","planned":true,
 "files":["web/style.css"],"checks":[{"name":"web","run":"make web"}]}
```

Include transitive inputs. Set `covers_changes` only if you considered every changed path for this check.

```json
{"checks":[{"name":"web","files":["Makefile","web/style.css","shared/base.css"],"covers_changes":true}]}
```
