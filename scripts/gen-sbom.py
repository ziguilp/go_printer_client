#!/usr/bin/env python3
"""生成 CycloneDX 1.5 SBOM（sbom.json）：Go 模块 + 前端运行时依赖 + 原生库。"""
import json
import subprocess
import datetime
import os

os.chdir(os.path.join(os.path.dirname(__file__), ".."))

LICENSE_MAP = {
    "modernc.org": "BSD-3-Clause",
    "golang.org/x": "BSD-3-Clause",
    "github.com/ebitengine/purego": "Apache-2.0",
    "github.com/energye/systray": "Apache-2.0",
    "github.com/grandcat/zeroconf": "MIT",
    "github.com/skip2/go-qrcode": "MIT",
    "github.com/ncruces/go-strftime": "MIT",
    "github.com/dustin/go-humanize": "MIT",
    "github.com/cenkalti/backoff": "MIT",
    "github.com/mattn/go-isatty": "MIT",
    "github.com/gorilla/websocket": "BSD-2-Clause",
    "github.com/godbus/dbus": "BSD-2-Clause",
    "github.com/pkg/errors": "BSD-2-Clause",
    "github.com/google/uuid": "BSD-3-Clause",
    "github.com/google/pprof": "Apache-2.0",
    "github.com/miekg/dns": "BSD-3-Clause",
    "github.com/remyoudompheng/bigfft": "BSD-3-Clause",
    "github.com/hashicorp/golang-lru": "MPL-2.0",
}


def license_of(name: str) -> str:
    for prefix, lic in LICENSE_MAP.items():
        if name.startswith(prefix):
            return lic
    return "BSD-3-Clause"


components = []
out = subprocess.check_output(["go", "list", "-m", "all"], text=True)
for line in out.strip().splitlines()[1:]:
    parts = line.split()
    if len(parts) < 2:
        continue
    name, version = parts[0], parts[1]
    components.append({
        "type": "library",
        "name": name,
        "version": version,
        "purl": f"pkg:golang/{name}@{version}",
        "licenses": [{"license": {"id": license_of(name)}}],
    })

# 前端运行时依赖
for name, version in [("vue", "3.x"), ("vue-router", "4.x")]:
    components.append({
        "type": "library", "name": name, "version": version,
        "purl": f"pkg:npm/{name}@{version}",
        "licenses": [{"license": {"id": "MIT"}}],
    })

# 原生库
components.append({
    "type": "library", "name": "pdfium", "version": "147.0.7690",
    "licenses": [{"license": {"id": "BSD-3-Clause"}}],
    "description": "PDF 渲染原生库（随安装包附带）",
})

sbom = {
    "bomFormat": "CycloneDX",
    "specVersion": "1.5",
    "version": 1,
    "metadata": {
        "timestamp": datetime.datetime.now(datetime.timezone.utc).isoformat(),
        "component": {
            "type": "application",
            "name": "print-agent",
            "version": os.environ.get("VERSION", "1.0.0"),
            "licenses": [{"license": {"id": "Apache-2.0"}}],
        },
    },
    "components": components,
}
with open("sbom.json", "w") as f:
    json.dump(sbom, f, ensure_ascii=False, indent=2)
print(f"sbom.json: {len(components)} 个组件")