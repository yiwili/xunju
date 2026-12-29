import { buildWindows } from './go-release.mjs';
import {
  readFileSync,
  writeFileSync,
  existsSync,
  readdirSync,
  mkdirSync,
  copyFileSync,
  realpathSync,
  mkdtempSync,
  rmSync,
  lstatSync,
} from 'node:fs';
import { join, resolve, relative, dirname, basename } from 'node:path';
import { fileURLToPath } from 'node:url';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import assert from 'node:assert/strict';

const root = fileURLToPath(new URL('../', import.meta.url));
const qa = resolve(process.env.XJ_QA || join(root, 'dist/checks'));
const output = join(root, 'dist');
mkdirSync(qa, { recursive: true });
mkdirSync(output, { recursive: true });
const stage = mkdtempSync(join(qa, 'xunju-build-'));
const product = join(stage, 'app'),
  verify = join(stage, 'fresh');
const version = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')).version;
const filename = 'xunju-v' + version + '-windows-x64.zip';
const arc = join(stage, filename);
const files = [
  'README.md',
  'DESIGN.md',
  'CREDITS.md',
  'PUBLISH.md',
  'SOURCES.md',
  'BRIDGE.md',
  'start.cmd',
  'start.sh',
  '.gitattributes',
  'go.mod',
  'go.sum',
  '.gitignore',
  'package.json',
  'package-lock.json',
  ...readdirSync(root).filter((s) => /^[a-z_]+\.go$/.test(s)),
  ...'app.js discovery.js index.html location.js mark.svg media.js mobile.css publish.js rooms.js settings.js styles.css ui.js'
    .split(' ')
    .map((x) => 'web/' + x),
  ...'18470967 19650953 19889112 4208390 6186821 6312353 7031735 8092165'
    .split(' ')
    .map((id) => 'web/photos/' + id + '.jpg'),
  ...'extract.js manifest.json popup.css popup.html popup.js'.split(' ').map((x) => 'browser/' + x),
  ...'go-release import-pages import package-linux release ui'.split(' ').map((x) => 'checks/' + x + '.mjs'),
];
const digest = (p) => createHash('sha256').update(readFileSync(p)).digest('hex');
const opts = { windowsHide: true, timeout: 180000, stdio: 'inherit' };
const tar = process.platform === 'win32' ? 'tar.exe' : 'bsdtar';
try {
  for (const f of files) {
    const src = join(root, f),
      dst = join(product, f);
    assert(lstatSync(src).isFile() && !lstatSync(src).isSymbolicLink());
    if (!f.endsWith('.jpg')) {
      const v = readFileSync(src, 'utf8');
      if (
        /(?:(?:sj[cap]|xj[pcqa])_[\w-]{40,}|sk-[\w-]{30,}|-----BEGIN [A-Z ]*PRIVATE KEY-----|gitee\.com|[A-Z]:\\Users\\[^\\]+\\)/i.test(
          v
        )
      )
        throw Error('Private data check failed for ' + f);
    }
    if (/\.m?js$/.test(f)) execFileSync(process.execPath, ['--check', src], opts);
    mkdirSync(dirname(dst), { recursive: true });
    if (f.endsWith('.cmd')) writeFileSync(dst, readFileSync(src, 'utf8').replace(/\r?\n/g, '\r\n'));
    else copyFileSync(src, dst);
  }
  assert.equal(JSON.parse(readFileSync(join(product, 'browser/manifest.json'), 'utf8')).version, version);
  assert(readFileSync(join(product, 'common.go'), 'utf8').includes('const Version = "' + version + '"'));
  buildWindows(product, '.', join(product, 'xunju.exe'), join(product, 'GO-LICENSES.md'));
  files.push('xunju.exe', 'GO-LICENSES.md');
  files.sort();
  const list = join(stage, 'list.txt');
  writeFileSync(list, files.join('\n') + '\n');
  execFileSync(tar, ['-a', '-cf', relative(product, arc), '-T', relative(product, list)], {
    ...opts,
    cwd: product,
  });
  const content = execFileSync(tar, ['-tf', filename], { cwd: stage, windowsHide: true, encoding: 'utf8' })
    .trim()
    .split(/\r?\n/)
    .sort();
  assert.deepEqual(content, files);
  mkdirSync(verify);
  execFileSync(tar, ['-xf', filename, '-C', basename(verify)], { ...opts, cwd: stage });
  for (const f of files) assert.equal(digest(join(verify, f)), digest(join(product, f)), f);
  execFileSync('go', ['test', '-count=1', '-timeout=120s', './...'], { ...opts, cwd: verify });
  for (const browser of ['chrome', 'edge'])
    execFileSync(process.execPath, ['checks/ui.mjs', browser], {
      ...opts,
      cwd: root,
      env: { ...process.env, XJ_EXE: join(verify, 'xunju.exe'), XJ_QA: qa },
    });
  copyFileSync(arc, join(output, filename));
  writeFileSync(join(output, filename + '.sha256'), digest(arc) + '  ' + filename + '\n');
  console.log('Verified release', filename, files.length, 'files', lstatSync(arc).size, 'bytes');
} finally {
  const target = realpathSync(stage);
  if (dirname(target) === realpathSync(qa) && /^xunju-build-[\w-]{6}$/.test(basename(target)))
    rmSync(target, { recursive: true, force: true });
}
