# Print Agent JavaScript SDK

零依赖，浏览器与 Node 18+ 通用。ESM 模块。

## 安装

复制 `index.js` / `index.d.ts` 到项目，或本地引用：

```js
import { PrintAgent } from './sdk/javascript/index.js';
```

## 快速开始

```js
const client = new PrintAgent({ baseUrl: 'http://127.0.0.1:17890' });
const { token } = await client.login('admin', 'password123');
client.setToken(token);

const printers = await client.printers.list();
const job = await client.jobs.create({
  file,                          // File / Blob
  printerId: printers[0].id,
  options: { copies: 1, media: 'a4' },
  idempotencyKey: 'order-123',   // 幂等：重复提交返回同一任务
  onProgress: (pct) => console.log(pct),
});
const final = await client.jobs.wait(job.id);
console.log(final.status);       // COMPLETED / FAILED / UNKNOWN ...
```

## 事件订阅（浏览器）

```js
const sub = client.events((ev) => {
  if (ev.type === 'job.status') console.log(ev.job_id, ev.status);
});
// sub.close()
```

## 手机配对

```js
const { token } = await client.pair('123456', 'iPhone');
```

完整 API 见项目根 `api/openapi.yaml`；示例见 `examples/javascript/`。