import fs from 'node:fs';
import path from 'node:path';

const root = process.cwd();
const workflows = path.join(root, '.github', 'workflows');
const files = fs.existsSync(workflows)
  ? fs.readdirSync(workflows).filter((f) => f.endsWith('.yml') || f.endsWith('.yaml'))
  : [];
const bad = [];
for (const file of files) {
  const text = fs.readFileSync(path.join(workflows, file), 'utf8');
  for (const match of text.matchAll(/uses:\s*([^\s@]+)@([^\s]+)/g)) {
    const action = match[1];
    const ref = match[2];
    if (!/^[0-9a-f]{40}$/.test(ref)) bad.push(`${file}: ${action}@${ref}`);
  }
}
if (bad.length) {
  console.error('Unpinned GitHub Actions:');
  for (const line of bad) console.error(`- ${line}`);
  process.exit(1);
}
console.log(`Pinned actions OK (${files.length} workflow files)`);
