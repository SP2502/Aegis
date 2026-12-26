#!/usr/bin/env python3
"""Portable acceptance only. Never installs a service or changes host networking."""
import argparse
import datetime
import json
import os
import platform
import re
import tempfile
from pathlib import Path
import shutil
import subprocess
import sys
import time

ROOT = Path(__file__).resolve().parents[1]
p = argparse.ArgumentParser(description=__doc__)
p.add_argument('--output', default='docs/validation/phase5')
p.add_argument('--benchmarks', action='store_true')
a = p.parse_args()
out = ROOT / a.output
out.mkdir(parents=True, exist_ok=True)
results = []


def run(label, command, cwd=ROOT, env=None, timeout=600, require_empty=False):
    start = time.monotonic()
    try:
        with (out / (label + '.log')).open('w') as log:
            done = subprocess.run(command, cwd=cwd, env=env, stdout=log,
                                  stderr=subprocess.STDOUT, timeout=timeout)
        result = 'PASS' if done.returncode == 0 else 'FAIL'
        if require_empty and (out / (label + '.log')).read_text().strip():
            result = 'FAIL'
    except (OSError, subprocess.TimeoutExpired) as exc:
        (out / (label + '.log')).write_text(str(exc))
        result = 'BLOCKED'
    results.append(dict(check=label, command=command, result=result,
                        seconds=round(time.monotonic() - start, 3)))
    print(label + ': ' + result, flush=True)


if not shutil.which('go'):
    run('toolchain', ['go', 'version'])
else:
    run('environment', ['go', 'version'])
    # Check formatting without silently modifying source during acceptance.
    run('fmt', ['gofmt', '-l', '.'], require_empty=True)
    powershell = shutil.which('pwsh') or shutil.which('powershell')
    if powershell:
        with tempfile.TemporaryDirectory(prefix='aegis-ps-parse-') as directory:
            temp = Path(directory)
            for source in (ROOT / 'scripts').glob('*.ps1'):
                shutil.copy(source, temp / source.name)
            native = (ROOT / 'bridge/networking/platform_windows.go').read_text()
            for name, body in re.findall(r'const (\w+) = `([^`]+)`', native):
                (temp / ('embedded-' + name + '.ps1')).write_text(body)
            parser = temp / 'parse.ps1'
            parser.write_text("""param([string]$Directory)
$ErrorActionPreference='Stop'
Get-ChildItem -LiteralPath $Directory -Filter '*.ps1' | ForEach-Object {
 $tokens=$null;$errors=$null
 [void][System.Management.Automation.Language.Parser]::ParseFile($_.FullName,[ref]$tokens,[ref]$errors)
 if ($errors.Count -gt 0) { throw ($errors | Out-String) }
 Write-Output ($_.Name+': PARSE PASS')
}
""")
            run('powershell-parse', [powershell, '-NoProfile', '-NonInteractive',
                                    '-File', str(parser), '-Directory', directory])
        run('powershell-harness', [powershell, '-NoProfile', '-NonInteractive',
                                  '-File', 'scripts/test-windows-harness.ps1'])
    else:
        results.append(dict(check='powershell-parse-and-harness', result='SKIP',
                            prerequisite='PowerShell runtime (pwsh or powershell)'))
    run('vet', ['go', 'vet', './...'])
    run('test', ['go', 'test', '-v', './...'])
    run('race', ['go', 'test', '-race', './...'])
    cloud = ROOT / 'third_party/aegis-intelligence'
    run('cloud-vet', ['go', 'vet', './pkg/...'], cloud)
    run('cloud-race', ['go', 'test', '-race', './pkg/...'], cloud)
    run('smoke', [sys.executable, 'scripts/smoke.py'])
    for package, target, label in [('./enforcement/dns', 'FuzzDNSPacket', 'dns-fuzz'),
                                   ('./enforcement/dns', 'FuzzSafeSearchTarget', 'target-fuzz'),
                                   ('./transport/protocol', 'FuzzParse', 'ipc-fuzz')]:
        run(label, ['go', 'test', package, '-run=^$', '-fuzz=' + target,
                    '-fuzztime=3s', '-parallel=2'])
    for system in ['windows', 'linux', 'darwin']:
        for arch in ['amd64', 'arm64']:
            env = dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED='0')
            run('build-' + system + '-' + arch, ['go', 'build', './...'], env=env)
    env = dict(os.environ, GOOS='windows', GOARCH='amd64', CGO_ENABLED='0')
    # Compile native-only tests; executing them still requires Windows.
    for package, label in [('./bridge/windows/service', 'service'),
                           ('./transport/local', 'pipe'), ('./bridge/networking', 'network')]:
        run('windows-test-build-' + label,
            ['go', 'test', '-c', '-o', str(out / (label + '.test.exe')), package], env=env)
        (out / (label + '.test.exe')).unlink(missing_ok=True)
    if a.benchmarks:
        run('benchmarks', ['go', 'test', './core/policy', './enforcement/dns',
                          '-run=^$', '-bench=Benchmark(Exact|SafeSearch.*|AllowedDNS|BlockedDNS|ConcurrentPolicy)$',
                          '-benchmem', '-benchtime=200ms'])

report = dict(platform=platform.platform(), architecture=platform.machine(), logical_cpus=os.cpu_count(),
              captured_at_utc=datetime.datetime.now(datetime.timezone.utc).isoformat(),
              scope='Portable tests and compilation only; no native Windows/browser evidence',
              checks=results,
              pending=['Windows SCM/ACL/tokens, native PowerShell execution, DNS activation/restoration',
                       'Crash/reboot recovery, browser routing/provider behavior',
                       'Genuine signed release, Windows private memory/CPU/update peaks'])
(out / 'acceptance.json').write_text(json.dumps(report, indent=2) + '\n')
sys.exit(0 if all(r['result'] in ('PASS', 'SKIP') for r in results) else 1)
