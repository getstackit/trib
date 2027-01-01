// Made-up reports for components.js, in the shape of what trib serve sends. The project is a
// shop. Times count back from now, so that nothing here gets old. Its people, changes, commits, checks
// and times are generated, by samples/generated.js.
//
// Each file in samples/ has those of one thing. A state of the whole project goes in the file of
// samples/states/ that it is most like.
import quiet from "./samples/states/quiet.js";
import busy from "./samples/states/busy.js";
import landing from "./samples/states/landing.js";
import delayed from "./samples/states/delayed.js";
import broken from "./samples/states/broken.js";
import hotfixes from "./samples/states/hotfixes.js";
import environments from "./samples/states/environments.js";

export * from "./samples/project.js";
export * from "./samples/workers.js";
export * from "./samples/work.js";
export * from "./samples/sessions.js";
export * from "./samples/landings.js";
export * from "./samples/away.js";
export * from "./samples/promotions.js";
export * from "./samples/marks.js";
export * from "./samples/events.js";
export * from "./samples/log.js";
export * from "./samples/code.js";
export * from "./samples/tests.js";

// Each of these is one state of the whole project, by what is going on.
export const states = {
  ...quiet,
  ...busy,
  ...landing,
  ...delayed,
  ...broken,
  ...hotfixes,
  ...environments,
};
