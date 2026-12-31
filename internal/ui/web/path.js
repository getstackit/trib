// Says what order the stages are in. One that doesn't say what it comes after follows the one above
// it, so several can come after the same one, such as an app each.
const before = (stages, i) => {
  const at = stages.findIndex(s => s.name === (stages[i].after ?? stages[i].environment?.after));
  return at >= 0 && at < i ? at : i - 1;
};

// pathTo lists the stages that a commit passes on its way to one, the first of them first.
export function pathTo(stages, name) {
  const path = [];
  for (let i = before(stages, stages.findIndex(s => s.name === name)); i >= 0; i = before(stages, i)) path.unshift(stages[i]);
  return path;
}

// isLive says whether people use what is there: nothing comes after it.
export const isLive = (stages, level) => Boolean(stages[level].environment) && !stages.some((_, i) => before(stages, i) === level);

// levelOf is the last stage that the commit at a place has passed, or -1. One that people use counts
// more than one on the way to another.
export function levelOf(stages, at) {
  const passed = s => s.tagged && at >= s.behind, live = stages.findLastIndex((s, i) => passed(s) && isLive(stages, i));
  return live >= 0 ? live : stages.findLastIndex(passed);
}
