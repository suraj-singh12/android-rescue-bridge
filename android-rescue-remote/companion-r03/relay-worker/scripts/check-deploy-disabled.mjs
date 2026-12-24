#!/usr/bin/env node
// Fails (exit 1) if the relay configuration in <dir> (default: the package
// root) could expose the relay on a Cloudflare deployment. No dependencies.
//
// Checks wrangler.toml (top level and every [env.*] section):
//   - [vars] RELAY_ENABLED must be present and "0"
//   - TEST_MODE / ALLOW_NO_TOKEN must not be "1"; RELAY_KEY must not be a plain var
//   - workers_dev must be present and false; preview_urls must not be true
//   - no route / routes / [[routes]] / custom_domain / zone_id / zone_name
// Checks package.json:
//   - no "deploy"/"publish"-like script, and no script invoking
//     `wrangler deploy|publish|versions|secret|login|triggers`
//
// Usage: node scripts/check-deploy-disabled.mjs [dir]

import { readFileSync } from "node:fs";
import { join, resolve, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const dir = resolve(process.argv[2] ?? join(dirname(fileURLToPath(import.meta.url)), ".."));
const problems = [];

function stripComment(line) {
  let out = "", q = null;
  for (const ch of line) {
    if (q) { if (ch === q) q = null; }
    else if (ch === '"' || ch === "'") q = ch;
    else if (ch === "#") break;
    out += ch;
  }
  return out.trim();
}

function unquote(v) {
  v = v.trim();
  if ((v.startsWith('"') && v.endsWith('"')) || (v.startsWith("'") && v.endsWith("'"))) return v.slice(1, -1);
  return v;
}

// Minimal TOML reader: records every `key = value` with its table path.
function readToml(text) {
  const entries = [];
  const tables = [];
  let table = "";
  for (const raw of text.split(/\r?\n/)) {
    const line = stripComment(raw);
    if (!line) continue;
    const h = line.match(/^\[\[?\s*([^\]]+?)\s*\]\]?$/);
    if (h) { table = h[1]; tables.push(table); continue; }
    const kv = line.match(/^([A-Za-z0-9_."-]+)\s*=\s*(.*)$/);
    if (kv) entries.push({ table, key: unquote(kv[1]), value: kv[2].trim() });
  }
  return { entries, tables };
}

let toml;
try {
  toml = readToml(readFileSync(join(dir, "wrangler.toml"), "utf8"));
} catch (e) {
  problems.push(`cannot read wrangler.toml: ${e.message}`);
}

if (toml) {
  const { entries, tables } = toml;
  // Scopes: "" (top level) and every env name.
  const envOf = (table) => {
    const m = table.match(/^env\.([^.]+)(?:\.(.*))?$/);
    return m ? { env: m[1], rest: m[2] ?? "" } : { env: "", rest: table };
  };
  const scopes = new Set([""]);
  for (const t of tables) { const e = envOf(t).env; if (e) scopes.add(e); }

  for (const { table, key, value } of entries) {
    const { env, rest } = envOf(table);
    const where = env ? `[env.${env}${rest ? "." + rest : ""}]` : table ? `[${table}]` : "top level";
    const v = unquote(value);
    // Inline `vars = { ... }` tables are not used here; flag them so a value cannot hide.
    if (rest === "" && key === "vars") problems.push(`${where}: inline vars table is not allowed (use [vars])`);
    if (rest === "" && /^(route|routes)$/.test(key)) problems.push(`${where}: ${key} is set`);
    if (/(^|\.)custom_domain$/.test(key) && v !== "false") problems.push(`${where}: custom_domain is set`);
    if (/^(zone_id|zone_name)$/.test(key)) problems.push(`${where}: ${key} is set`);
    if (rest === "" && key === "workers_dev" && v !== "false") problems.push(`${where}: workers_dev = ${v}`);
    if (rest === "" && key === "preview_urls" && v !== "false") problems.push(`${where}: preview_urls = ${v}`);
    if (rest === "vars") {
      if (key === "RELAY_ENABLED" && v !== "0") problems.push(`${where}: RELAY_ENABLED = ${value} (must be "0")`);
      if ((key === "TEST_MODE" || key === "ALLOW_NO_TOKEN") && v === "1") problems.push(`${where}: ${key} = "1"`);
      if (key === "RELAY_KEY") problems.push(`${where}: RELAY_KEY must be a secret, not a var`);
    }
  }
  for (const t of tables) {
    const { rest } = envOf(t);
    if (rest === "routes" || rest === "route" || /(^|\.)routes$/.test(rest)) problems.push(`[[${t}]] table is present`);
  }
  for (const scope of scopes) {
    const inScope = (e) => envOf(e.table).env === scope;
    const top = entries.filter((e) => inScope(e) && envOf(e.table).rest === "");
    const vars = entries.filter((e) => inScope(e) && envOf(e.table).rest === "vars");
    const label = scope ? `[env.${scope}]` : "top level";
    if (scope === "") {
      if (!top.some((e) => e.key === "workers_dev")) problems.push(`${label}: workers_dev must be explicitly false`);
      if (!vars.some((e) => e.key === "RELAY_ENABLED")) problems.push(`${label}: [vars] RELAY_ENABLED = "0" is missing`);
    }
  }
}

try {
  const pkg = JSON.parse(readFileSync(join(dir, "package.json"), "utf8"));
  for (const [name, cmd] of Object.entries(pkg.scripts ?? {})) {
    if (/deploy|publish|release|upload/i.test(name)) problems.push(`package.json: script "${name}" looks like a deployment`);
    if (/wrangler\s+(deploy|publish|versions|secret|login|triggers|pages\s+deploy)/i.test(String(cmd))) {
      problems.push(`package.json: script "${name}" runs "${cmd}"`);
    }
  }
} catch (e) {
  problems.push(`cannot read package.json: ${e.message}`);
}

if (problems.length) {
  console.error(`deploy guard FAILED for ${dir}:`);
  for (const p of problems) console.error(`  - ${p}`);
  process.exit(1);
}
console.log(`deploy guard OK for ${dir}: RELAY_ENABLED="0", workers_dev=false, no routes/custom domains, no deploy script`);
