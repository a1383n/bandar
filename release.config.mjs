export default {
  branches: ["stable", { name: "master", prerelease: "beta" }],
  tagFormat: "v${version}",
  plugins: [
    ["@semantic-release/commit-analyzer", {
      releaseRules: [{ breaking: true, release: "minor" }],
    }],
    ["@semantic-release/release-notes-generator", {
      linkCompare: process.env.BANDAR_RELEASE_SEED !== "1",
    }],
    "@semantic-release/changelog",
    "./.github/release/container.mjs",
    ["@semantic-release/git", {
      assets: ["CHANGELOG.md"],
      message: "chore(release): v${nextRelease.version} [skip ci]\n\n${nextRelease.notes}",
    }],
    ["@semantic-release/github", {
      successComment: false,
      failComment: false,
      releasedLabels: false,
    }],
  ],
};
