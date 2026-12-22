import semanticRelease, { getLogger, resolveConfig, resolveEnvCi } from "@semantic-release/core";

export async function release(overrides = {}, cwd = process.cwd()) {
  const { env, stdout, stderr } = process;
  const context = { cwd, env, stdout, stderr, envCi: resolveEnvCi({ env, cwd }) };
  context.logger = getLogger(context);
  const { options, plugins } = await resolveConfig(context, overrides, { buildPlugins: true });
  context.options = options;
  return semanticRelease({ context, plugins });
}

if (import.meta.main) {
  if (process.env.GITHUB_EVENT_NAME !== "push" || process.env.GITHUB_REF !== "refs/heads/master") {
    throw new Error("Bandar publishing requires a GitHub Actions push to master");
  }
  await release();
}
