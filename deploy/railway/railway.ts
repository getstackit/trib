import { defineRailway, image, project, service, volume } from "railway/iac";

// create substitutes the same release tag in both image names.
const version = "@VERSION@";

export default defineRailway(() => {
  const data = volume("trib-data");
  const host = service("Host", {
    source: image(`ghcr.io/getstackit/trib:${version}`),
    start: "tini -- trib-start host",
    replicas: 1,
    healthcheck: "/health",
    volumeMounts: { "/data": data },
    env: {
      PORT: "8080",
      TRIB_PASSWORD: { generator: "${{secret(40)}}" },
      TRIB_WORK_PASSWORD: { generator: "${{secret(40)}}" },
      TRIB_WORKERS: ":7338",
      RAILWAY_DEPLOYMENT_DRAINING_SECONDS: "35",
    },
  });
  const worker = service("Worker", {
    source: image(`ghcr.io/getstackit/trib-worker:${version}`),
    env: {
      TRIB_WATCHER: "http://${{Host.RAILWAY_PRIVATE_DOMAIN}}:7338",
      TRIB_WORK_PASSWORD: host.env.TRIB_WORK_PASSWORD,
      TRIB_MOST: "2",
    },
  });
  return project("TRIB", { resources: [host, worker, data] });
});
