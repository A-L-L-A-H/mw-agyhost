#!/usr/bin/env node
// release-await-ci.mjs
//
// Polls GitHub Actions workflow runs for a given tag until the CI workflow
// succeeds or a timeout is reached. Used by promote.yml to gate promotion
// of a release candidate.
//
// Usage: node .github/scripts/release-await-ci.mjs <version-tag>
//
// Requires GITHUB_TOKEN env var with repo scope (provided by Actions automatically).

import https from 'node:https';

const version = process.argv[2];
if (!version) {
  console.error('usage: release-await-ci.mjs <version-tag>');
  process.exit(2);
}

const owner = 'A-L-L-A-H';
const repo = 'mw-agyhost';
const token = process.env.GITHUB_TOKEN;
if (!token) {
  console.error('GITHUB_TOKEN not set');
  process.exit(1);
}

const POLL_INTERVAL_MS = 30_000;
const TIMEOUT_MS = 15 * 60 * 1000; // 15 minutes

const start = Date.now();
let seenRunIds = new Set();

function ghRequest(path) {
  return new Promise((resolve, reject) => {
    const req = https.request(
      {
        hostname: 'api.github.com',
        path: `/repos/${owner}/${repo}${path}`,
        headers: {
          'User-Agent': 'mw-agyhost-release-await-ci',
          'Accept': 'application/vnd.github+json',
          'Authorization': `Bearer ${token}`,
          'X-GitHub-Api-Version': '2022-11-28',
        },
      },
      (res) => {
        let data = '';
        res.on('data', (chunk) => (data += chunk));
        res.on('end', () => {
          if (res.statusCode >= 400) {
            reject(new Error(`HTTP ${res.statusCode}: ${data}`));
          } else {
            try {
              resolve(JSON.parse(data));
            } catch (e) {
              reject(e);
            }
          }
        });
      },
    );
    req.on('error', reject);
    req.end();
  });
}

async function waitForCi() {
  console.log(`[await-ci] Watching CI for ${version} (timeout ${TIMEOUT_MS / 60000} min)`);
  while (Date.now() - start < TIMEOUT_MS) {
    try {
      const runs = await ghRequest(
        `/actions/runs?branch=${encodeURIComponent(version)}&per_page=20`,
      );
      for (const run of runs.workflow_runs) {
        if (seenRunIds.has(run.id)) continue;
        seenRunIds.add(run.id);
        if (run.name === 'ci' || run.name?.startsWith('ci')) {
          console.log(`[await-ci] CI run #${run.id}: ${run.status} / ${run.conclusion ?? 'pending'}`);
          if (run.conclusion === 'success') {
            console.log('[await-ci] CI succeeded');
            return true;
          }
          if (run.conclusion === 'failure' || run.conclusion === 'cancelled') {
            console.error('[await-ci] CI failed or was cancelled');
            return false;
          }
        }
      }
    } catch (e) {
      console.warn(`[await-ci] API error: ${e.message}`);
    }
    await new Promise((r) => setTimeout(r, POLL_INTERVAL_MS));
  }
  console.error('[await-ci] Timeout waiting for CI');
  return false;
}

const ok = await waitForCi();
process.exit(ok ? 0 : 1);
