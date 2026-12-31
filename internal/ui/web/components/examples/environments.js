import * as environments from "../../environments.js";
import { states } from "../samples.js";
import { listed, opened } from "./tools.js";

export default {
  name: "Releases",
  about: "Where each version runs, what comes next and which checks it needs.",
  code: "environments.js",
  examples: [
    ["Four channels", () => listed(environments.view(states.environments()))],
    ["Two apps that are released apart", () => listed(opened("details", environments.view(states.apps())))],
    ["Waiting for a landing, with a full check running", () => listed(environments.view(states.releaseProof()))],
    ["What each channel requires, before a version is up for it", () => listed(opened("details", environments.view(states.releaseProof())))],
    ["Waiting for somebody’s answer", () => listed(environments.view(states.releaseProof(false, [])))],
    ["Both requirements passed", () => listed(environments.view(states.releaseProof(true)))],
    ["Publishing a version", () => listed(environments.view(states.publishing()))],
    ["Requirements", () => listed(opened("details", environments.view(states.environments())))],
    ["Deployment in progress", () => listed(environments.view(states.deploying()))],
    ["A request is refused during a deployment", () => listed(environments.view(states.deployRefused()))],
    ["A service differs and staging stopped answering", () => listed(environments.view(states.drift()))],
    ["A hotfix and main are ready", () => listed(environments.view(states.hotfixReady()))],
    ["The candidate lacks a live hotfix", () => listed(environments.view(states.lacks()))],
  ],
};
