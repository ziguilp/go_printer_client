#!/usr/bin/env python3
"""Print Agent Python 调用示例（仅依赖 requests：pip install requests）。

运行：python example.py /path/to/document.pdf
"""
import os
import sys
import time
import uuid

import requests

BASE = os.environ.get("PRINT_AGENT_URL", "http://127.0.0.1:17890")


def main() -> None:
    s = requests.Session()
    s.headers["Content-Type"] = "application/json"

    # 1. 登录
    r = s.post(f"{BASE}/api/v1/auth/login", json={"username": "admin", "password": "password123"})
    r.raise_for_status()
    token = r.json()["data"]["token"]
    s.headers["Authorization"] = f"Bearer {token}"
    del s.headers["Content-Type"]  # 上传时由 requests 自动设置 multipart 边界

    # 2. 打印机列表
    printers = s.get(f"{BASE}/api/v1/printers").json()["data"]
    if not printers:
        sys.exit("无可用打印机")
    target = printers[0]
    print(f"使用打印机: {target['name']} ({target['driver']})")

    # 3. 上传打印
    path = sys.argv[1] if len(sys.argv) > 1 else "sample.txt"
    with open(path, "rb") as f:
        r = s.post(
            f"{BASE}/api/v1/jobs",
            files={"file": (os.path.basename(path), f)},
            data={
                "printer_id": target["id"],
                "options": '{"copies": 1, "media": "a4"}',
                "idempotency_key": f"py-{uuid.uuid4()}",
            },
        )
    r.raise_for_status()
    job = r.json()["data"]
    print(f"任务: {job['id']} ({job['status']})")

    # 4. 轮询终态
    for _ in range(60):
        j = s.get(f"{BASE}/api/v1/jobs/{job['id']}").json()["data"]
        if j["status"] in ("COMPLETED", "FAILED", "CANCELLED", "UNKNOWN"):
            print(f"最终状态: {j['status']} {j.get('error', '')}")
            return
        time.sleep(1)
    print("等待超时")


if __name__ == "__main__":
    main()