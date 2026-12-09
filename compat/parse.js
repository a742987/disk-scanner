#!/usr/bin/env node
/* Minimal v1.2-era envelope parser (FR-19 reference consumer).
 * Unknown fields are ignored; required legacy keys are enforced; a non-zero
 * exit blocks a release. */
'use strict';
const fs = require('fs');

const STATUSES = new Set(['ok', 'timeout', 'interrupted', 'failed']);
const STAT_KEYS = ['dirs_seen', 'dirs_scanned', 'files_seen', 'inaccessible'];
const ROW_KEYS = ['bytes', 'human_size', 'files', 'inaccessible_entries', 'path'];

function fail(msg) {
  console.error('compat-node: FAIL: ' + msg);
  process.exit(1);
}
const isInt = (v) => typeof v === 'number' && Number.isInteger(v);
const isNum = (v) => typeof v === 'number' && Number.isFinite(v);
const isStr = (v) => typeof v === 'string';

function check(env, where) {
  if (!env || typeof env !== 'object' || Array.isArray(env)) fail(`${where}: envelope is not an object`);
  if (env.schema_version !== 2) fail(`${where}: schema_version != 2`);
  for (const key of ['tool', 'version', 'root']) if (!isStr(env[key])) fail(`${where}: ${key} missing or not a string`);
  if (!isInt(env.threshold_bytes) || !isInt(env.workers)) fail(`${where}: threshold_bytes/workers must be integers`);
  if (typeof env.complete !== 'boolean') fail(`${where}: complete is not a bool`);
  if (!STATUSES.has(env.status)) fail(`${where}: bad status ${JSON.stringify(env.status)}`);
  if (!isNum(env.elapsed_seconds)) fail(`${where}: elapsed_seconds is not a number`);
  if (!env.stats || typeof env.stats !== 'object') fail(`${where}: stats is not an object`);
  for (const key of STAT_KEYS) if (!isInt(env.stats[key])) fail(`${where}: stats.${key} is not an integer`);
  if (!Array.isArray(env.results)) fail(`${where}: results is not an array`);
  env.results.forEach((row, i) => {
    if (!row || typeof row !== 'object') fail(`${where}: results[${i}] is not an object`);
    for (const key of ROW_KEYS) if (!(key in row)) fail(`${where}: results[${i}] missing legacy key ${key}`);
    for (const key of ['bytes', 'files', 'inaccessible_entries']) if (!isInt(row[key])) fail(`${where}: results[${i}].${key} is not an integer`);
    for (const key of ['human_size', 'path']) if (!isStr(row[key])) fail(`${where}: results[${i}].${key} is not a string`);
  });
  if (!Array.isArray(env.access_errors)) fail(`${where}: access_errors is not an array`);
  env.access_errors.forEach((err, i) => {
    if (!err || !isStr(err.path) || !isStr(err.error)) fail(`${where}: access_errors[${i}] must have string path/error`);
  });
  if (!isInt(env.access_errors_total) || typeof env.access_errors_truncated !== 'boolean') {
    fail(`${where}: access_errors_total/truncated missing or wrong type`);
  }
  if (env.status !== 'ok' && !isStr(env.error)) fail(`${where}: non-ok envelope must carry error text`);
}

function main(paths) {
  if (paths.length === 0) fail('usage: parse.js ENVELOPE.json...');
  let total = 0;
  for (const path of paths) {
    let data;
    try {
      data = JSON.parse(fs.readFileSync(path, 'utf8').replace(/^\uFEFF/, ''));
    } catch (err) {
      fail(`${path}: cannot parse JSON: ${err.message}`);
    }
    const envs = Array.isArray(data) ? data : [data];
    envs.forEach((env, i) => check(env, `${path}[${i}]`));
    total += envs.length;
  }
  console.log(`compat-node: OK (${total} envelope(s) from ${paths.length} file(s))`);
}

main(process.argv.slice(2));