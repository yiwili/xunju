import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import {
  copyFileSync,
  createReadStream,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  realpathSync,
  rmSync,
  writeFileSync,
  openSync,
  readSync,
  closeSync,
} from 'node:fs';
import { basename, dirname, join, resolve } from 'node:path';
import { create, list } from 'tar';
import { buildGo } from './go-release.mjs';

const root = resolve(import.meta.dirname, '..');
const project = 'xunju';
const version = JSON.parse(readFileSync(join(root, 'package.json'))).version;
const dist = join(root, 'dist');
const artifacts = resolve(process.env.XJ_QA || join(dist, 'checks'));
for (const dir of [artifacts, dist]) mkdirSync(dir, { recursive: true });
const arg = process.argv.indexOf('--arch');
const arch = arg < 0 ? (process.arch === 'arm64' ? 'arm64' : 'amd64') : process.argv[arg + 1];
assert(['all', 'amd64', 'arm64'].includes(arch), 'Use --arch amd64, arm64 or all');
const releaseFiles = [
  'README.md',
  'start.sh',
  'BRIDGE.md',
  'DESIGN.md',
  'CREDITS.md',
  'PUBLISH.md',
  'SOURCES.md',
  'browser/extract.js',
  'browser/manifest.json',
  'browser/popup.css',
  'browser/popup.html',
  'browser/popup.js',
];

function copy(src, dest) {
  assert(lstatSync(src).isFile(), 'Expected a regular file: ' + src);
  mkdirSync(dirname(dest), { recursive: true });
  if (src.endsWith('.sh')) writeFileSync(dest, readFileSync(src, 'utf8').replace(/\r\n/g, '\n'));
  else copyFileSync(src, dest);
}
async function checksum(file, algorithm = 'sha256', encoding = 'hex') {
  const hash = createHash(algorithm);
  for await (const chunk of createReadStream(file)) hash.update(chunk);
  return hash.digest(encoding);
}
function files(dir, base = '') {
  const out = [];
  for (const e of readdirSync(join(dir, base), { withFileTypes: true })) {
    const rel = base ? base + '/' + e.name : e.name;
    assert(!e.isSymbolicLink() && !e.name.includes('\\'), 'Unexpected link or path: ' + rel);
    if (e.isDirectory()) out.push(...files(dir, rel));
    else {
      assert(e.isFile());
      out.push(rel);
    }
  }
  return out;
}
function elf(file, arch) {
  const fd = openSync(file, 'r'),
    header = Buffer.alloc(20);
  try {
    assert.equal(readSync(fd, header, 0, header.length, 0), header.length);
  } finally {
    closeSync(fd);
  }
  assert.equal(header.subarray(0, 6).toString('hex'), '7f454c460201');
  assert.equal(header.readUInt16LE(18), arch === 'arm64' ? 183 : 62);
}
function mode(path) {
  return [project, 'start.sh'].includes(path) ? 0o755 : 0o644;
}
async function archive(work, product, arch, extra = '') {
  const prefix = project + '-v' + version + '-linux-' + arch + extra;
  const name = prefix + '.tar.gz',
    file = join(work, name);
  const manifest = files(product).sort();
  for (const relative of manifest) {
    assert(
      !/(^|\/)(?:\.git|\.qa|\.env(?:\..+)?)(\/|$)|\.(?:zip|log|sqlite|db|session|key|pem|pfx|cookies|exe|dll|cmd|ps1)$/i.test(
        relative,
      ),
      'Unexpected release file ' + relative,
    );
    if (!relative.includes('node_modules/') && /\.(?:html|js|mjs|json|sh|md|css)$/.test(relative)) {
      const code = readFileSync(join(product, relative), 'utf8');
      assert(
        !/(?:sj[capxm]|bha|xj[pcqa])_[\w.-]{36,}|sk-[\w-]{30,}|-----BEGIN [A-Z ]*PRIVATE KEY-----|[A-Z]:\\Users\\[^\\]+\\/i.test(
          code,
        ),
        'Private content in ' + relative,
      );
    }
  }
  await create(
    {
      cwd: product,
      file,
      prefix,
      portable: true,
      noMtime: true,
      gzip: { level: 1 },
      strict: true,
      onWriteEntry(entry) {
        entry.mode = mode(entry.path);
      },
    },
    manifest,
  );
  const actual = [];
  await list({
    file,
    strict: true,
    onEntry(entry) {
      assert.equal(entry.type, 'File');
      assert(entry.path.startsWith(prefix + '/'));
      const path = entry.path.slice(prefix.length + 1);
      assert.equal(entry.mode & 0o777, mode(path), path);
      actual.push(path);
    },
  });
  assert.deepEqual(actual.sort(), manifest);
  const hash = await checksum(file);
  copyFileSync(file, join(dist, name));
  writeFileSync(join(dist, name + '.sha256'), hash + '  ' + name + '\n');
  console.log('Verified', name, manifest.length, 'files', lstatSync(file).size, 'bytes');
}

for (const target of arch === 'all' ? ['amd64', 'arm64'] : [arch]) {
  const work = mkdtempSync(join(artifacts, 'linux-')),
    product = join(work, 'app');
  try {
    for (const f of releaseFiles) copy(join(root, f), join(product, f));
    buildGo(root, '.', join(product, project), join(product, 'GO-LICENSES.md'), 'linux', target);
    elf(join(product, project), target);
    await archive(work, product, target);
  } finally {
    const path = realpathSync(work);
    if (dirname(path) === realpathSync(artifacts) && /^linux-[\w-]{6}$/.test(basename(path)))
      rmSync(path, { recursive: true, force: true, maxRetries: 4, retryDelay: 300 });
  }
}
