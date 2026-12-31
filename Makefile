.PHONY: test vet build run lint-openapi typegen clean

APP_NAME := coffeelog
BIN_PATH := bin/$(APP_NAME)
# Pass TEST_FLAGS=-race on hosts whose kernel supports ThreadSanitizer.
# (This arm64 Linux host reports: unsupported VMA range, Found 47 - Supported 48.)
TEST_FLAGS ?=

define OPENAPI_LINT_SCRIPT
import re, sys
from pathlib import Path

path = Path("api/openapi.yaml")
text = path.read_text(encoding="utf-8")
errors = []

for i, line in enumerate(text.splitlines(), 1):
    if "\t" in line:
        errors.append(f"line {i}: tab character found in YAML")

try:
    import yaml
except ModuleNotFoundError:
    yaml = None

if yaml is not None:
    doc = yaml.safe_load(text)
    for key in ("openapi", "info", "servers", "paths", "components"):
        if key not in doc:
            errors.append(f"missing top-level key: {key}")
    if not str(doc.get("openapi", "")).startswith("3.1"):
        errors.append(f"expected openapi 3.1.x, got {doc.get('openapi')!r}")
    def resolve(ref):
        cur = doc
        for part in ref[2:].split("/"):
            if not isinstance(cur, dict) or part not in cur:
                return False
            cur = cur[part]
        return True
    refs = set(re.findall(r"\$$ref:\s*['\"]?(#/[^'\"\s]+)", text))
    for ref in sorted(refs):
        if not resolve(ref):
            errors.append(f"unresolved ref: {ref}")
else:
    if not re.search(r"^openapi:\s*3\.1\.\d+\s*$$", text, re.M):
        errors.append("missing or non-3.1 openapi header")
    for key in ("info", "servers", "paths", "components"):
        if not re.search(rf"^{key}:\s*$$", text, re.M):
            errors.append(f"missing top-level key: {key}")
    declared = {}
    section = None
    subsection = None
    for line in text.splitlines():
        if re.match(r"^components:\s*$$", line):
            section = "components"
            continue
        if section == "components":
            if line and not line.startswith(" "):
                section = None
                continue
            m_sub = re.match(r"^  ([a-zA-Z0-9_]+):\s*$$", line)
            if m_sub:
                subsection = m_sub.group(1)
                declared.setdefault(subsection, set())
                continue
            m_name = re.match(r"^    ([a-zA-Z0-9_-]+):\s*$$", line)
            if m_name and subsection:
                declared[subsection].add(m_name.group(1))
    refs = set(re.findall(r"\$$ref:\s*['\"]?(#/[^'\"\s]+)", text))
    for ref in sorted(refs):
        parts = ref[2:].split("/")
        if len(parts) != 3 or parts[0] != "components":
            errors.append(f"unexpected ref shape: {ref}")
            continue
        if parts[2] not in declared.get(parts[1], set()):
            errors.append(f"unresolved ref: {ref}")

if re.search(r"maximum:\s*5\b", text):
    errors.append("found maximum: 5 (1-5 scales are disallowed by ADR-0003)")
if re.search(r"vibe_tag|vibeTag", text):
    errors.append("found vibe tag reference (removed by ADR-0002)")
if errors:
    for e in errors:
        print(f"lint-openapi ERROR: {e}", file=sys.stderr)
    sys.exit(1)
print(f"lint-openapi OK: {path} ({len(refs)} refs verified, mode={'pyyaml' if yaml else 'stdlib'})")
endef
export OPENAPI_LINT_SCRIPT

test:
	go test $(TEST_FLAGS) ./...

vet:
	go vet ./...

build:
	mkdir -p bin
	go build -o $(BIN_PATH) ./cmd/server

run:
	go run ./cmd/server

lint-openapi:
	@python3 -c "$$OPENAPI_LINT_SCRIPT"

typegen:
	@if [ ! -d web ]; then \
		echo "web/ not scaffolded yet; typegen will be wired in COFFEE-8" >&2; \
		exit 1; \
	fi
	cd web && npx openapi-typescript ../api/openapi.yaml -o src/api/schema.d.ts

clean:
	rm -rf bin coverage.out
