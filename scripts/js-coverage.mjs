#!/usr/bin/env node
// Counts line coverage for every script the package ships, from the LCOV
// report the test run writes. The shipped set is discovered from assets/ on
// disk (the same set the packer walks), and each file is looked up by its full
// relative path, so a report with the same number of different files cannot
// pass. A script no test loaded is reported with zero hits over its source
// lines, and when the loader manifest is supplied the run fails if the loader
// did not cover the whole shipped set.

import { existsSync, readFileSync, readdirSync } from "node:fs";
import path from "node:path";

const [lcovArg, minArg, rootArg = process.cwd(), loadedArg] = process.argv.slice(2);

function fail(message) {
  console.error(`js coverage: ${message}`);
  process.exit(1);
}

if (!lcovArg) fail("usage: js-coverage.mjs <lcov-file> <minimum> [root] [loaded-list]");
const minimum = Number(minArg ?? 80);
const root = path.resolve(rootArg);
const lcovPath = path.resolve(lcovArg);
if (!existsSync(lcovPath)) fail(`no LCOV report at ${lcovPath}`);

function sourceLines(relative) {
  const text = readFileSync(path.join(root, relative), "utf8");
  return text.endsWith("\n") ? text.split("\n").length - 1 : text.split("\n").length;
}

// LCOV counts are decimal integers. Number("") is 0, so an empty field would
// silently count as a hit and has to be rejected before any arithmetic.
function integer(text) {
  const trimmed = text.trim();
  return /^-?\d+$/.test(trimmed) ? Number(trimmed) : NaN;
}

function shippedScripts(dir) {
  return readdirSync(dir, { withFileTypes: true })
    .flatMap((entry) => {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) return shippedScripts(full);
      return entry.name.endsWith(".js") ? [full] : [];
    })
    .map((full) => path.relative(root, full))
    .sort();
}

const shipped = shippedScripts(path.join(root, "assets"));
if (!shipped.length) fail("no shipped JavaScript assets found");

// The LCOV record keeps the full relative path of each file. A record is a
// usable measurement only when it carries a complete integer count pair
// (`LF`/`LH`) or one `DA` reading per reported line: a missing, non-integer
// or out-of-range count would otherwise contribute 0/0 and let a non-empty
// script disappear from the denominator.
const entries = new Map();
const malformed = [];
let current = null;
for (const line of readFileSync(lcovPath, "utf8").split("\n")) {
  if (line.startsWith("SF:")) {
    current = { path: line.slice(3).trim() };
  } else if (current) {
    if (line.startsWith("LF:")) current.lf = integer(line.slice(3));
    if (line.startsWith("LH:")) current.lh = integer(line.slice(3));
    if (line.startsWith("DA:")) {
      const [number, hits] = line.slice(3).split(",");
      if (!current.lines) current.lines = new Map();
      const lineNumber = integer(number);
      const hitCount = integer(hits);
      if (!Number.isInteger(lineNumber) || lineNumber <= 0 || !Number.isInteger(hitCount) || hitCount < 0) {
        current.badDa = true;
      }
      current.lines.set(lineNumber, hitCount > 0);
    }
    if (line.startsWith("end_of_record")) {
      const relative = current.path.startsWith("/") ? path.relative(root, current.path) : current.path.replace(/^\.\//, "");
      if (!shipped.includes(relative)) {
        fail(`the report carries ${relative}, which the package does not ship`);
      }
      let total;
      let hit;
      if (current.lf !== undefined || current.lh !== undefined) {
        total = current.lf;
        hit = current.lh;
      } else if (current.lines !== undefined) {
        total = current.lines.size;
        hit = [...current.lines.values()].filter((counted) => counted).length;
      }
      const sourceTotal = sourceLines(relative);
      const outsideSource =
        current.lines && [...current.lines.keys()].find((number) => number > sourceTotal);
      if (
        current.badDa ||
        !Number.isInteger(total) ||
        !Number.isInteger(hit) ||
        total <= 0 ||
        hit < 0 ||
        hit > total
      ) {
        malformed.push(`${relative} has no usable line counts`);
      } else if (outsideSource !== undefined) {
        malformed.push(`${relative} reports line ${outsideSource} outside its ${sourceTotal}-line source`);
      } else if (total !== sourceTotal) {
        malformed.push(`${relative} reports ${total} lines but its source has ${sourceTotal}`);
      } else {
        entries.set(relative, { total, hit });
      }
      current = null;
    }
  }
}
if (malformed.length) fail(malformed.join("; "));

const notReported = shipped.filter((relative) => !entries.has(relative));

if (loadedArg) {
  if (!existsSync(loadedArg)) fail(`no loader manifest at ${loadedArg}`);
  const loaded = new Set(
    readFileSync(loadedArg, "utf8")
      .split("\n")
      .map((entry) => entry.trim())
      .filter(Boolean),
  );
  const notLoaded = shipped.filter((relative) => !loaded.has(relative));
  if (notLoaded.length) fail(`the loader did not load ${notLoaded.join(", ")}`);
  // The loader promises every shipped script was loaded, so a report that omits
  // one is an incomplete report rather than an unloaded file.
  if (notReported.length) fail(`the report does not cover ${notReported.join(", ")}`);
} else {
  // Without the loader manifest a missing entry is a script no test loaded: it
  // counts as zero hits over its own source lines and stays in the denominator.
  for (const relative of notReported) {
    entries.set(relative, { total: sourceLines(relative), hit: 0 });
    console.log(`${relative} has no coverage record; counted as 0 hits`);
  }
}

let hitTotal = 0;
let lineTotal = 0;
for (const relative of shipped) {
  const { total, hit } = entries.get(relative);
  hitTotal += hit;
  lineTotal += total;
  const percent = total ? (100 * hit) / total : 0;
  console.log(`${relative.padEnd(30)} ${hit}/${total} ${percent.toFixed(2)}%`);
}

const percent = lineTotal ? (100 * hitTotal) / lineTotal : 0;
console.log(`js coverage: ${hitTotal}/${lineTotal} lines (${percent.toFixed(2)}%), minimum ${minimum}%`);
if (percent < minimum) fail(`${percent.toFixed(2)}% line coverage is below the ${minimum}% minimum`);
