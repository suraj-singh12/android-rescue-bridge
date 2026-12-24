// Governor persistence: small changes are flushed by an alarm, so counters
// survive a relay restart (process kill) with the same storage.
import { after } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { startRelay, upgrade, getJSON, rtest, route, sleep, suiteName } from "./harness.mjs";

const S = suiteName(import.meta.url);
const KEY = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8";
const dir = mkdtempSync(join(tmpdir(), "arr-r03-persist-"));
const vars = { RELAY_ENABLED: "1", TEST_MODE: "1", RELAY_KEY: KEY, QUOTA_FLUSH_MS: "1000" };
let relay;
after(() => { relay?.stop(); rmSync(dir, { recursive: true, force: true }); });

rtest(S, "governor counters survive a restart (alarm flush of small changes)", async (d) => {
  relay = await startRelay(vars, "persist", { persistDir: dir });
  for (let i = 0; i < 3; i++) assert.equal((await upgrade(`${relay.http}/v1/sig/${route()}?role=phone`)).status, 101);
  const before = (await getJSON(`${relay.http}/test/state`)).json;
  await sleep(2500); // > QUOTA_FLUSH_MS: the alarm writes the state row
  const flushed = (await getJSON(`${relay.http}/test/state`)).json;
  d.after_flush = { requests: flushed.requests, rows: flushed.rows };
  relay.stop();
  await sleep(500);
  relay = await startRelay(vars, "persist", { persistDir: dir });
  const afterRestart = (await getJSON(`${relay.http}/test/state`)).json;
  d.before = { requests: before.requests, upgrades: before.upgrades, rows: before.rows };
  d.same_worker_name_and_persist_dir = true;
  d.after_restart = { requests: afterRestart.requests, upgrades: afterRestart.upgrades, rows: afterRestart.rows };
  assert.equal(afterRestart.upgrades, 3);
  assert.ok(afterRestart.requests >= before.requests);
});
