import { defineRailway, image, project, service, volume } from "railway/iac";

// prepare substitutes the same release tag in both image names.
const version = "@VERSION@";

export default defineRailway(() => {
  const data = volume("trib-data");
  const host = service("Host", {
    source: image(`ghcr.io/getstackit/trib:${version}`),
    // Railway omits literal variable values when generating a template.
    start: "tini -s -- trib-start host -workers :7338",
    deploy: {
      drainingSeconds: 35,
      limitOverride: { containers: { cpu: 1, memoryBytes: 1_000_000_000 } },
    },
    replicas: 1,
    healthcheck: "/health",
    volumeMounts: { "/data": data },
    env: {
      TRIB_PASSWORD: { generator: "${{secret(40)}}" },
      TRIB_WORK_PASSWORD: { generator: "${{secret(40)}}" },
    },
  });
  const worker = service("Worker", {
    source: image(`ghcr.io/getstackit/trib-worker:${version}`),
    start: "tini -s -- trib-start work -most 2",
    deploy: { limitOverride: { containers: { cpu: 2, memoryBytes: 4_000_000_000 } } },
    env: {
      TRIB_WATCHER: "http://${{Host.RAILWAY_PRIVATE_DOMAIN}}:7338",
      TRIB_WORK_PASSWORD: host.env.TRIB_WORK_PASSWORD,
    },
  });
  return project("TRIB", { resources: [host, worker, data] });
});
