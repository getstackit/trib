import project from "./railway.ts";

const services = project().resources.filter(resource => resource.type === "service");

// The SDK models a reference as an edge. Marketplace templates store the expression.
function expression(variable) {
  switch (variable.type) {
    case "literal": return variable.value;
    case "raw":
      if (!variable.value.generator) throw new Error("Expected a generated password");
      return variable.value.generator;
    case "reference": return "${{" + variable.resource.slice("service.".length) + "." + variable.output + "}}";
    default: throw new Error("Unknown Railway variable type");
  }
}

export function changes({ data, errors }) {
  const template = data?.template;
  if (errors?.length || template?.code !== "trib" || template.status !== "PUBLISHED" ||
      !template.serializedConfig?.services) {
    throw new Error("Could not read the published TRIB template from Railway");
  }

  // Railway assigns fresh IDs to services, volumes and domains on each export.
  const live = Object.values(template.serializedConfig.services);
  const edits = [];
  if (live.length !== services.length) edits.push("Keep only Host and Worker");
  for (const expected of services) {
    const { name, deploy, variables } = expected;
    const found = live.filter(s => s.name === name);
    if (found.length !== 1) {
      edits.push(`Keep exactly one ${name} service`);
      continue;
    }
    const [actual] = found;
    const set = (field, value, want) => {
      if (value !== want) edits.push(`${name} ${field} should be ${want}`);
    };
    set("image", actual.source?.image, expected.source.image);
    set("start command", actual.deploy?.startCommand, deploy.startCommand);
    set("health check", actual.deploy?.healthcheckPath ?? "off", deploy.healthcheckPath ?? "off");
    // Replica limits belong to deployed services. The marketplace editor
    // omits the override entirely. Still check any override it does publish.
    if (actual.deploy?.limitOverride != null) {
      const limits = actual.deploy.limitOverride.containers;
      set("CPU limit (vCPU)", limits?.cpu, deploy.limitOverride.containers.cpu);
      set("memory limit (bytes)", limits?.memoryBytes, deploy.limitOverride.containers.memoryBytes);
    }

    // Never echo values returned by the API, even for a public template.
    for (const [key, variable] of Object.entries(variables)) {
      const input = actual.variables?.[key];
      set(key, input?.defaultValue, expression(variable));
      if (input?.isOptional) edits.push(`Make ${name} ${key} required`);
    }
    if (Object.keys(actual.variables ?? {}).some(key => !Object.hasOwn(variables, key))) {
      edits.push(`${name} should define only ${Object.keys(variables).join(", ")}`);
    }
    const mounts = volumes => Object.values(volumes ?? {}).map(v => v.mountPath).sort().join(", ");
    set("volume mounts", mounts(actual.volumeMounts) || "none", mounts(expected.volumeAttachments) || "none");

    // create adds the public domain after applying railway.ts.
    const network = actual.networking ?? {};
    const ports = Object.values(network.serviceDomains ?? {}).map(d => d.port);
    set("public ports", ports.join(", ") || "none", name === "Host" ? "8080" : "none");
    if (Object.keys(network.tcpProxies ?? {}).length || Object.keys(network.customDomains ?? {}).length) {
      edits.push(`Remove ${name} TCP proxies and custom domains`);
    }
  }
  return edits;
}

export function summary(edits) {
  if (!edits.length) return "The [TRIB template](https://railway.com/deploy/trib) matches this release.";
  return [
    "### Publish both images together in the [Railway template editor](https://railway.com/workspace/templates/f66b73d9-1707-42f2-80f4-e89f338c9a90)",
    "",
    ...edits.map(edit => `- [ ] \`${edit}\``),
    "",
    "Save the template. TRIB checks the public listing every five minutes until it matches.",
  ].join("\n");
}

export async function check(report = false) {
  const response = await fetch("https://backboard.railway.com/graphql/v2", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ query: '{ template(code: "trib") { code status serializedConfig } }' }),
    signal: AbortSignal.timeout(30000),
  });
  if (!response.ok) throw new Error(`Railway returned HTTP ${response.status}`);
  const edits = changes(await response.json());
  if (report) {
    console.log(summary(edits));
  } else if (edits.length) {
    console.error("Edit the existing TRIB template in Railway and publish these changes:");
    for (const edit of edits) console.error(" -", edit);
    process.exitCode = 1;
  } else {
    console.log("Verified https://railway.com/deploy/trib against", services.map(s => s.source.image).join(", "));
  }
}
