import assert from "node:assert/strict";
import test from "node:test";
import { changes, summary } from "./template.mjs";

function listing() {
  const services = {
    a: {
      name: "Worker",
      source: { image: "ghcr.io/getstackit/trib-worker:1.2.3" },
      deploy: {
        startCommand: "tini -s -- trib-start work -most 1",
        healthcheckPath: null,
        limitOverride: { containers: { cpu: 2, memoryBytes: 4_000_000_000 } },
      },
      variables: {
        TRIB_WATCHER: { defaultValue: "http://${{Host.RAILWAY_PRIVATE_DOMAIN}}:7338" },
        TRIB_WORK_PASSWORD: { defaultValue: "${{Host.TRIB_WORK_PASSWORD}}" },
      },
    },
    b: {
      name: "Host",
      source: { image: "ghcr.io/getstackit/trib:1.2.3" },
      deploy: {
        startCommand: "tini -s -- trib-start host -workers :7338",
        healthcheckPath: "/health",
        limitOverride: { containers: { cpu: 1, memoryBytes: 1_000_000_000 } },
      },
      variables: {
        TRIB_PASSWORD: { defaultValue: "${{secret(40)}}" },
        TRIB_WORK_PASSWORD: { defaultValue: "${{secret(40)}}" },
      },
      volumeMounts: { data: { mountPath: "/data" } },
      networking: { serviceDomains: { public: { port: 8080 } } },
    },
  };
  return { code: "trib", status: "PUBLISHED", serializedConfig: { services } };
}

test("match a published release by service name", () => {
  assert.deepEqual(changes({ data: { template: listing() } }), []);
});

test("report both stale images and missing or oversized limits together", () => {
  const template = listing();
  const { a, b } = template.serializedConfig.services;
  a.source.image = "latest";
  a.deploy.startCommand = "tini -s -- trib-start work -most 2";
  b.source.image = "previous";
  delete a.deploy.limitOverride;
  b.deploy.limitOverride.containers.cpu = 32;
  assert.deepEqual(changes({ data: { template } }), [
    "Host image should be ghcr.io/getstackit/trib:1.2.3",
    "Host CPU limit (vCPU) should be 1",
    "Worker image should be ghcr.io/getstackit/trib-worker:1.2.3",
    "Worker start command should be tini -s -- trib-start work -most 1",
    "Worker CPU limit (vCPU) should be 2",
    "Worker memory limit (bytes) should be 4000000000",
  ]);
});

test("protect worker access and persistent data without logging actual variables", () => {
  const template = listing();
  const { a, b } = template.serializedConfig.services;
  a.variables.TRIB_WORK_PASSWORD.defaultValue = "sensitive";
  a.networking = b.networking;
  delete b.volumeMounts;
  const report = changes({ data: { template } }).join("\n");
  assert.match(report, /TRIB_WORK_PASSWORD/);
  assert.doesNotMatch(report, /sensitive/);
  assert.match(report, /Worker public ports/);
  assert.match(report, /Host volume mounts/);
});

test("reject partial errors, drafts and duplicate services", () => {
  const template = listing();
  assert.throws(() => changes({ data: { template }, errors: [{}] }), /published/);
  template.status = "DRAFT";
  assert.throws(() => changes({ data: { template } }), /published/);
  template.status = "PUBLISHED";
  template.serializedConfig.services.a.name = "Host";
  assert.ok(changes({ data: { template } }).length);
});

test("the release checklist shows only expected settings, including the two exact pins", () => {
  const template = listing();
  for (const service of Object.values(template.serializedConfig.services)) service.source.image = "old";
  const report = summary(changes({ data: { template } }));
  assert.match(report, /railway.com\/workspace\/templates/);
  assert.match(report, /trib:1\.2\.3/);
  assert.match(report, /trib-worker:1\.2\.3/);
  assert.doesNotMatch(report, /old/);
  assert.doesNotMatch(summary([]), /editor/);
});
