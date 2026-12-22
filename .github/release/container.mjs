import { execFileSync } from "node:child_process";

function run(command, args) {
  execFileSync(command, args, { stdio: "inherit" });
}

function imageFor(version) {
  const repository = process.env.GITHUB_REPOSITORY?.toLowerCase();
  if (!repository || !/^[a-z0-9_.-]+\/[a-z0-9_.-]+$/.test(repository)) {
    throw new Error("Expected a valid GITHUB_REPOSITORY for the GHCR image");
  }
  return `ghcr.io/${repository}:${version}`;
}

export function verifyRelease(_config, { cwd, lastRelease, nextRelease }) {
  if (process.env.BANDAR_RELEASE_SEED !== "1") return;
  if (lastRelease.gitTag !== "v0.0.0" || nextRelease.version !== "0.1.0-beta.1") {
    throw new Error(`Unexpected first Bandar release: ${nextRelease.version}`);
  }
  // semantic-release has already calculated the version and commit range.
  // Remove the temporary baseline before it pushes release tags.
  execFileSync("git", ["tag", "-d", "v0.0.0"], { cwd, stdio: "inherit" });
  // Link the first changelog to the real baseline commit.
  delete lastRelease.gitTag;
}

export function prepare(_config, { nextRelease }) {
  const { version, gitHead } = nextRelease;
  run("docker", [
    "build", "--platform", "linux/amd64",
    "--build-arg", `BANDAR_VERSION=${version}`,
    "--label", `org.opencontainers.image.source=https://github.com/${process.env.GITHUB_REPOSITORY}`,
    "--label", `org.opencontainers.image.version=${version}`,
    "--label", `org.opencontainers.image.revision=${gitHead}`,
    "--tag", imageFor(version), ".",
  ]);
  const actual = execFileSync("docker", ["run", "--rm", imageFor(version), "version"], { encoding: "utf8" }).trim();
  if (actual !== version) {
    throw new Error(`Expected container version ${version}, got ${actual}`);
  }
}

export function publish(_config, { nextRelease }) {
  const image = imageFor(nextRelease.version);
  run("docker", ["push", image]);
  return { name: image };
}
