#!/usr/bin/env bash
# Contract tests for deployment and CI wiring (task-061): internal paths stay
# unrouted, /mcp reaches mcp-service, every backend gets the internal token and
# the account-service URL, and every directory in services/ is wired into the
# build. Text parsing only; nothing is built or applied.
#
# Usage: tools/routing_test.sh [repo-root]
set -uo pipefail

ROOT="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"

python3 -I - "$ROOT" <<'PY'
import json
import os
import re
import sys

root = sys.argv[1]
passed = 0
failed = 0

HOSTS = ["homehub.tumidanski.me", "home-hub.tumidanski.com"]
ACCOUNT_URL = "http://account-service:8080"
COMPOSE_TOKEN = "${INTERNAL_SERVICE_TOKEN:?set INTERNAL_SERVICE_TOKEN in .env}"


def check(desc, ok):
    global passed, failed
    if ok:
        passed += 1
    else:
        failed += 1
        print("FAIL: " + desc)
    return bool(ok)


def read(path):
    try:
        with open(os.path.join(root, path), encoding="utf-8") as f:
            return f.read()
    except OSError:
        check(path + " is readable", False)
        return ""


def code_lines(text):
    """The lines of a YAML or nginx file, without blanks and comment lines."""
    return [l for l in text.splitlines() if l.strip() and not l.lstrip().startswith("#")]


def indent(line):
    return len(line) - len(line.lstrip(" "))


def block(lines, start):
    """The lines indented under lines[start]."""
    out = []
    for line in lines[start + 1:]:
        if indent(line) <= indent(lines[start]):
            break
        out.append(line)
    return out


def scalar(value):
    return value.strip().strip("\"'")


services = sorted(
    d for d in os.listdir(os.path.join(root, "services"))
    if os.path.isdir(os.path.join(root, "services", d))
)
check("services/ lists account-service and mcp-service",
      {"account-service", "mcp-service"} <= set(services))

# ---- ingress ----------------------------------------------------------------
ingress = code_lines(read("deploy/k8s/ingress.yaml"))
for line in ingress:
    m = re.match(r"\s*(?:-\s+)?path:\s*(\S+)", line)
    if m:
        check("ingress.yaml routes no internal path: " + line.strip(),
              not scalar(m.group(1)).startswith("/internal"))

hosts = {}
for i, line in enumerate(ingress):
    m = re.match(r"\s*-\s+host:\s*(\S+)", line)
    if m:
        hosts[scalar(m.group(1))] = block(ingress, i)
for host in HOSTS:
    if not check("ingress.yaml has host " + host, host in hosts):
        continue
    lines = hosts[host]
    paths = []
    for i, line in enumerate(lines):
        m = re.match(r"\s*-\s+path:\s*(\S+)", line)
        if m:
            backend = " ".join(l.strip() for l in block(lines, i))
            paths.append((scalar(m.group(1)), backend))
    names = [p for p, _ in paths]
    if not check("ingress host %s routes /mcp once" % host, names.count("/mcp") == 1):
        continue
    backend = paths[names.index("/mcp")][1]
    check("ingress host %s sends /mcp to mcp-service:8080" % host,
          re.search(r"service: name: mcp-service port: number: 8080\b", backend))
    check("ingress host %s lists /mcp before /" % host,
          "/" in names and names.index("/mcp") < names.index("/"))

# ---- nginx ------------------------------------------------------------------
nginx = code_lines(read("deploy/compose/nginx.conf"))
locations = []
for i, line in enumerate(nginx):
    m = re.match(r"\s*location\s+(?:(?:=|~\*|~|\^~)\s+)?([^\s{]+)", line)
    if m:
        path = scalar(m.group(1))
        check("nginx.conf routes no internal path: " + line.strip(),
              not path.lstrip("^").startswith("/internal"))
        locations.append((path, [l.strip() for l in block(nginx, i)]))
names = [p for p, _ in locations]
if check("nginx.conf has one location /mcp", names.count("/mcp") == 1):
    body = locations[names.index("/mcp")][1]
    check("nginx.conf has location /mcp before location /",
          "/" in names and names.index("/mcp") < names.index("/"))
    var = None
    for l in body:
        m = re.match(r"set (\$\w+) http://mcp-service:8080;$", l)
        if m:
            var = m.group(1)
    check("nginx.conf proxies /mcp to mcp-service:8080 through a variable",
          var and "proxy_pass %s;" % var in body)
    check("nginx.conf turns buffering off for /mcp", "proxy_buffering off;" in body)
    check("nginx.conf reads /mcp for up to 60s", "proxy_read_timeout 60s;" in body)

# ---- Kubernetes manifests ---------------------------------------------------
for svc in services:
    path = "deploy/k8s/%s.yaml" % svc
    lines = code_lines(read(path))
    env = {}
    for i, line in enumerate(lines):
        m = re.match(r"\s*-\s+name:\s*([A-Z][A-Z0-9_]*)\s*$", line)
        if m:
            env[m.group(1)] = [l.strip() for l in block(lines, i)]
    token = env.get("INTERNAL_SERVICE_TOKEN")
    if check(path + " sets INTERNAL_SERVICE_TOKEN", token is not None):
        check(path + " reads the token from Secret internal-service-token",
              token == ["valueFrom:", "secretKeyRef:", "name: internal-service-token",
                        "key: INTERNAL_SERVICE_TOKEN"]
              or token == ["valueFrom:", "secretKeyRef:", "name: internal-service-token",
                           "key: INTERNAL_SERVICE_TOKEN", "optional: false"])
        check(path + " does not make the token optional", "optional: true" not in token)
    if svc != "account-service":
        check(path + " sets ACCOUNT_SERVICE_URL to " + ACCOUNT_URL,
              [scalar(l.split(":", 1)[1]) for l in env.get("ACCOUNT_SERVICE_URL", [])
               if l.startswith("value:")] == [ACCOUNT_URL])

for dirpath, _, files in os.walk(os.path.join(root, "deploy")):
    for name in sorted(files):
        rel = os.path.relpath(os.path.join(dirpath, name), root)
        check(rel + " does not mention ACCOUNT_BASE_URL", "ACCOUNT_BASE_URL" not in read(rel))

# ---- Compose ----------------------------------------------------------------
compose = code_lines(read("deploy/compose/docker-compose.yml"))
backends = {}
if "services:" in compose:
    top = block(compose, compose.index("services:"))
    for i, line in enumerate(top):
        m = re.match(r"  ([\w-]+):\s*$", line)
        if m:
            backends[m.group(1)] = [l.strip() for l in block(top, i)]
for svc in services:
    if not check("docker-compose.yml defines " + svc, svc in backends):
        continue
    body = backends[svc]
    tokens = [l for l in body if re.match(r"(-\s+)?INTERNAL_SERVICE_TOKEN\b", l)]
    check("docker-compose.yml requires INTERNAL_SERVICE_TOKEN for " + svc,
          tokens == ["- INTERNAL_SERVICE_TOKEN=" + COMPOSE_TOKEN])
    if svc != "account-service":
        check("docker-compose.yml sets ACCOUNT_SERVICE_URL for " + svc,
              "- ACCOUNT_SERVICE_URL=" + ACCOUNT_URL in body)

# ---- go.work and verify.sh --------------------------------------------------
gowork = [l.strip() for l in code_lines(read("go.work"))]
m = re.search(r"^DOCKER_IMAGES=\(\n(.*?)^\)", read("tools/verify.sh"), re.M | re.S)
images = re.findall(r'^\s*"([^"]+)"', m.group(1), re.M) if m else []
for svc in services:
    check("go.work uses ./services/" + svc, "./services/" + svc in gowork)
    check("tools/verify.sh DOCKER_IMAGES builds " + svc,
          "%s|services/%s/Dockerfile|." % (svc, svc) in images)

# ---- workflows --------------------------------------------------------------
for path in (".forgejo/workflows/pr-validation.yml", ".forgejo/workflows/main-build.yml"):
    lines = code_lines(read(path))
    filters = {}
    for i, line in enumerate(lines):
        if line.strip() == "filters: |":
            entries = block(lines, i)
            for j, entry in enumerate(entries):
                m = re.match(r"\s*([\w-]+):\s*$", entry)
                if m:
                    filters[m.group(1)] = [scalar(l.strip()[2:]) for l in block(entries, j)]
    matrix = {}
    for line in lines:
        if line.strip().startswith('{"service":'):
            try:
                row = json.loads(line.strip().rstrip(","))
            except ValueError:
                check("%s matrix row is JSON: %s" % (path, line.strip()), False)
                continue
            matrix[row.get("service")] = row
    for svc in services:
        keys = [k for k, v in filters.items() if "services/%s/**" % svc in v]
        check("%s has a path filter for %s that includes shared/go" % (path, svc),
              len(keys) == 1 and "shared/go/**" in filters[keys[0]])
        row = matrix.get(svc)
        if check("%s has a matrix row for %s" % (path, svc), row is not None):
            check("%s matrix row for %s names its Dockerfile and filter key" % (path, svc),
                  row.get("dockerfile") == "services/%s/Dockerfile" % svc
                  and row.get("context") == "." and keys == [row.get("changed")])

print("routing_test: %d passed, %d failed" % (passed, failed))
sys.exit(1 if failed else 0)
PY
