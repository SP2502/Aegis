#!/usr/bin/env python3
"""Generate only the audited operation allowlist; wire DTOs are hand-typed/tested."""
from pathlib import Path
import re
root=Path(__file__).resolve().parents[2]
api=root/'internal/api'
operations=set()
for p in api.glob('*.go'):
    if p.name.endswith('_test.go'): continue
    for op in re.findall(r'"((?:system|protection|module|rules|dns|safesearch|config|commitment|events|intelligence|network)\.[A-Za-z]+)"',p.read_text()):
        operations.add(op)
operations -= {'events.subscribe'}
output=Path(__file__).resolve().parents[1]/'lib/core/backend/operations.g.dart'
output.write_text('// GENERATED from existing internal/api dispatch; do not invent endpoints.\nconst backendOperations = <String>{\n'+''.join("  '%s',\n"%op for op in sorted(operations))+'};\n')
print(len(operations),'existing operations generated')
