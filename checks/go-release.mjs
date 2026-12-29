import { execFileSync } from 'node:child_process';
import { readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

export function buildWindows(root, entry, out, licenses) {
  return buildGo(root, entry, out, licenses, 'windows', 'amd64');
}

export function buildGo(root, entry, out, licenses, os, arch) {
  const go = (...args) =>
    execFileSync('go', args, {
      cwd: root,
      encoding: 'utf8',
      windowsHide: true,
      timeout: 360000,
      env: { ...process.env, GOOS: os, GOARCH: arch, CGO_ENABLED: '0' },
    }).trim();
  const standard = go('env', 'GOROOT');
  const modules = new Set(
    go(
      'list',
      '-deps',
      '-f',
      '{{if and .Module (not .Module.Main)}}{{.Module.Path}}|{{.Module.Version}}|{{.Module.Dir}}{{end}}',
      entry
    )
      .split(/\r?\n/)
      .filter(Boolean)
  );
  const lines = [
    '# Go runtime and dependency notices',
    '',
    go('version'),
    '',
    readFileSync(join(standard, 'LICENSE'), 'utf8'),
  ];
  for (const record of [...modules].sort()) {
    const [name, version, dir] = record.split('|');
    const docs = readdirSync(dir, { withFileTypes: true }).filter(
      (e) => e.isFile() && /^(?:license|copying|notice)(?:[.-]|$)/i.test(e.name)
    );
    if (!docs.length) throw Error('Missing license information for ' + name);
    lines.push('', '## ' + name + ' ' + version);
    for (const e of docs) lines.push('', '### ' + e.name, '', readFileSync(join(dir, e.name), 'utf8'));
  }
  writeFileSync(licenses, lines.join('\n'));
  go('build', '-trimpath', '-buildvcs=false', '-ldflags=-s -w', '-o', out, entry);
}
