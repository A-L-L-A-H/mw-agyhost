const fs = require('node:fs');
const path = require('node:path');

const version = process.argv[2];
if (!version) {
  console.error('usage: release-await-ci.mjs <version>');
  process.exit(2);
}
console.log(`Awaiting CI for ${version}`);
