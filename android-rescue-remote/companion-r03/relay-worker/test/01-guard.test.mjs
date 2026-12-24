// Fail-closed deployment guard: RELAY_ENABLED default, /healthz, and the
// static check-deploy-disabled script.
import { before, after } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { cpSync, mkdtempSync, readFileSync, writeFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { startRelay, upgrade, getJSON, rtest, route, suiteName, ROOT } from "./harness.mjs";
import { mintToken, keyFromB64url } from "../scripts/mint-token.mjs";

const S = suiteName(import.meta.url);
const KEY = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8";
let relay;

// No --var RELAY_ENABLED: the wrangler.toml default ("0") applies. TEST_MODE
// and a valid key are set to show that neither bypasses the guard.
before(async () => { relay = await startRelay({ TEST_MODE: "1", RELAY_KEY: KEY }, "guard"); });
after(() => relay?.stop());

rtest(S, "disabled: /healthz reports enabled:false", async (d) => {
  const r = await getJSON(`${relay.http}/healthz`);
  d.status = r.status; d.body = r.json;
  assert.equal(r.status, 200);
  assert.equal(r.json.enabled, false);
});

rtest(S, "disabled: every other route returns 503 relay_disabled", async (d) => {
  const rt = route();
  const tok = mintToken(keyFromB64url(KEY), rt, Math.floor(Date.now() / 1000) + 600);
  const checks = [];
  for (const path of [`/v1/data/${rt}?role=phone`, `/v1/sig/${rt}?role=phone`, `/v1/data/${rt}?role=desktop&tok=${tok}`]) {
    const r = await upgrade(`${relay.http}${path}`);
    checks.push({ path: path.replace(tok, "<tok>"), upgrade: true, status: r.status, body: r.json });
  }
  for (const path of ["/", "/test/quota?state=exhausted", "/test/clock?offset_s=1", "/test/state", "/v1/data/short", "/healthz/x"]) {
    const r = await getJSON(`${relay.http}${path}`);
    checks.push({ path, status: r.status, body: r.json });
  }
  d.checks = checks;
  for (const c of checks) {
    assert.equal(c.status, 503, c.path);
    assert.deepEqual(c.body, { error: "relay_disabled" }, c.path);
  }
});

function runGuard(dir) {
  const r = spawnSync(process.execPath, [join(ROOT, "scripts", "check-deploy-disabled.mjs"), dir], { encoding: "utf8" });
  return { code: r.status, out: (r.stdout + r.stderr).trim() };
}

rtest(S, "check-deploy-disabled passes on the repository config", async (d) => {
  const r = runGuard(ROOT);
  d.result = r;
  assert.equal(r.code, 0, r.out);
});

rtest(S, "check-deploy-disabled fails on mutated copies", async (d) => {
  const toml = readFileSync(join(ROOT, "wrangler.toml"), "utf8");
  const pkg = JSON.parse(readFileSync(join(ROOT, "package.json"), "utf8"));
  const mutations = {
    relay_enabled: { toml: toml.replace(/^RELAY_ENABLED = "0"/m, 'RELAY_ENABLED = "1"') },
    relay_enabled_missing: { toml: toml.replace(/^RELAY_ENABLED = "0".*$/m, "") },
    workers_dev_true: { toml: toml.replace(/^workers_dev = false/m, "workers_dev = true") },
    workers_dev_missing: { toml: toml.replace(/^workers_dev = false/m, "") },
    preview_urls_true: { toml: toml.replace(/^preview_urls = false/m, "preview_urls = true") },
    routes_array: { toml: toml.replace(/^workers_dev = false/m, 'workers_dev = false\nroutes = ["relay.example.com/*"]') },
    route_string: { toml: toml.replace(/^workers_dev = false/m, 'workers_dev = false\nroute = "relay.example.com/*"') },
    custom_domain_table: { toml: toml + '\n[[routes]]\npattern = "relay.example.com"\ncustom_domain = true\n' },
    env_section_enables: { toml: toml + '\n[env.prod]\nworkers_dev = true\n[env.prod.vars]\nRELAY_ENABLED = "1"\n' },
    relay_key_in_vars: { toml: toml.replace(/^TEST_MODE = "0"/m, 'TEST_MODE = "0"\nRELAY_KEY = "secret"') },
    test_mode_on: { toml: toml.replace(/^TEST_MODE = "0"/m, 'TEST_MODE = "1"') },
    deploy_script: { pkg: { ...pkg, scripts: { ...pkg.scripts, deploy: "wrangler deploy" } } },
    hidden_deploy_command: { pkg: { ...pkg, scripts: { ...pkg.scripts, ship: "npx wrangler deploy --minify" } } },
  };
  d.mutations = {};
  for (const [name, m] of Object.entries(mutations)) {
    const dir = mkdtempSync(join(tmpdir(), `arr-guard-${name}-`));
    try {
      cpSync(join(ROOT, "wrangler.toml"), join(dir, "wrangler.toml"));
      cpSync(join(ROOT, "package.json"), join(dir, "package.json"));
      if (m.toml !== undefined) { assert.notEqual(m.toml, toml, `${name}: mutation applied`); writeFileSync(join(dir, "wrangler.toml"), m.toml); }
      if (m.pkg) writeFileSync(join(dir, "package.json"), JSON.stringify(m.pkg, null, 2));
      const r = runGuard(dir);
      d.mutations[name] = { code: r.code, out: r.out.split("\n").slice(1).join(" | ") };
      assert.notEqual(r.code, 0, `${name} should fail: ${r.out}`);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  }
});
