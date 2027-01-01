// What the places of work are called, by what the code calls them. go generate writes this from
// internal/engine/places.go, so change that instead. `one` is said of a single piece of work.
export const names = {
  drafts: { name: "in progress", one: "in progress", path: "in-progress", former: [] },
  back: { name: "handed back", one: "handed back", path: "handed-back", former: [] },
  review: { name: "to approve", one: "to approve", path: "to-approve", former: [] },
  line: { name: "queued", one: "queued", path: "queued", former: [] },
  held: { name: "held", one: "held", path: "", former: [] },
  aside: { name: "set aside", one: "set aside", path: "set-aside", former: [] },
  ahead: { name: "checking ahead", one: "checking ahead", path: "checking-ahead", former: [] },
  recovery: { name: "triaging", one: "triaging", path: "triaging", former: ["finding-the-cause"] },
  checking: { name: "landing", one: "being checked", path: "landing", former: [] },
};

// Dashboard paths from internal/ui/routes.go.
export const places = {"away":"away","depot":"depot","environments":"releases","events":"events","groups":"groups","main":"history","quarantine":"quarantine","tests":"tests","workers":"workers"};
export const kinds = {"commit":"commits","dial":"dials","output":"output","promote":"promote","releases":"releases","rollback":"rollback","run":"runs","stage":"stages","worker":"workers"};
export const former = {"environments":"environments","needs":"events"};

// Promotion answer size from internal/engine/promote.go.
export const maxPromotionAnswerBytes = 200;
