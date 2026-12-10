// The coverage gate counts every script the package ships. This test loads the
// whole shipped set, discovered from assets/ rather than hand-listed, so a new
// file is measured as uncovered instead of silently dropping out of the
// denominator.

import assert from "node:assert/strict";
import { readdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

const assetsDir = fileURLToPath(new URL("../../assets/", import.meta.url));

// shippedScripts lists every JavaScript file under the asset directory, so the
// set follows what the packer would carry.
function shippedScripts(dir) {
  return readdirSync(dir, { withFileTypes: true })
    .flatMap((entry) => {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) return shippedScripts(full);
      return entry.name.endsWith(".js") ? [full] : [];
    })
    .sort();
}

test("shipped_assets__all_load_so_coverage_counts_every_file", async () => {
  const scripts = shippedScripts(assetsDir);
  assert.ok(scripts.length > 0, "the package must ship at least one script");
  const loaded = [];
  for (const script of scripts) {
    const module = await import(pathToFileURL(script).href);
    assert.equal(typeof module, "object", `${path.relative(assetsDir, script)} must load as a module`);
    loaded.push(script);
  }
  assert.deepEqual(loaded, scripts, "every shipped script must be loaded, in the discovered set");
  // The gate reads this manifest to check that the coverage run covered the
  // whole shipped set, not just as many files.
  if (process.env.JS_COVERAGE_LOADED) {
    writeFileSync(process.env.JS_COVERAGE_LOADED, `${scripts.map((script) => path.relative(process.cwd(), script)).join("\n")}\n`);
  }
});
