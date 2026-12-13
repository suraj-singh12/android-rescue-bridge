// Start the loopback workspace and authorized synthetic ADB with a private test home.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { spawn } = require("node:child_process");

const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
async function until(read, check, name, timeout = 20000) {
  const deadline = performance.now() + timeout;
  while (performance.now() < deadline) {
    const value = await read();
    if (check(value)) return value;
    await wait(60);
  }
  throw Error("Timed out: " + name);
}
async function fixture(root, { largeCatalog = true } = {}) {
  const scratch = fs.mkdtempSync(path.join(os.tmpdir(), "issue45-browser-"));
  const control = path.join(scratch, "control.json");
  const log = fs.openSync(path.join(scratch, "server.log"), "w");
  const child = spawn("python3", ["-B", "scripts/workspace_browser_fixture.py", control,
    "--app-root", path.resolve(root), "--native-shell", ...(largeCatalog ? ["--large-catalog"] : [])],
    { env: { ...process.env, ANDROID_RESCUE_SIM_COPY_DELAY: ".04" }, stdio: ["ignore", log, log] });
  fs.closeSync(log);
  const info = await until(() => fs.existsSync(control) && JSON.parse(fs.readFileSync(control)), Boolean, "fixture start", 120000);
  const phone = path.dirname(info.state);
  const large = path.join(phone, "sdcard", "Downloads", "background copy.mp4");
  const handle = fs.openSync(large, "w");
  fs.ftruncateSync(handle, 80 * 1024 * 1024);
  fs.closeSync(handle);
  for (const relative of ["Music/recording.ogg", "Backups/backup.ZIP", "Android/media/demo/app-media.sample",
    "Download/untyped-download.sample"]) {
    const filepath = path.join(phone, "sdcard", relative);
    fs.mkdirSync(path.dirname(filepath), { recursive: true });
    fs.writeFileSync(filepath, "synthetic coverage fixture");
  }
  const request = async (url, data, headers = {}) => {
    const response = await fetch(info.url + url, {
      method: data === undefined ? "GET" : "POST",
      headers: { "X-Rescue-Token": info.token, "Content-Type": "application/json", ...headers },
      body: data === undefined ? undefined : JSON.stringify(data),
    });
    return { code: response.status, json: await response.json().catch(() => null) };
  };
  const state = async () => (await request("/api/state")).json;
  const adbLog = () => fs.existsSync(path.join(phone, "adb-calls.log")) ?
    fs.readFileSync(path.join(phone, "adb-calls.log"), "utf8").trim().split("\n") : [];
  const initial = await request("/api/connect", { serial: "SIMULATOR-001" });
  assert.equal(initial.code, 200);
  return {
    child, info, phone, request, state, adbLog,
    set(changes) {
      fs.writeFileSync(info.state + ".new", JSON.stringify({ ...JSON.parse(fs.readFileSync(info.state)), ...changes }));
      fs.renameSync(info.state + ".new", info.state);
    },
    async close() {
      const exited = new Promise(resolve => child.once("exit", resolve));
      child.kill("SIGINT");
      await Promise.race([exited, wait(4000)]);
      if (child.exitCode === null) child.kill();
      fs.rmSync(scratch, { recursive: true, force: true });
    },
  };
}
module.exports = { fixture, wait, until };
