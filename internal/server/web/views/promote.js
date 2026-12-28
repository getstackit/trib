// What a promotion would change.
import { view as viewPromotion } from "../promote.js";

export default { key: "promote", about: (_, view) => ({ stage: view.stage }), draw: page => viewPromotion(page.data) };
