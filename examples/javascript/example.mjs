// Print Agent JavaScript 调用示例（Node 18+ 或浏览器）。
// 运行：node example.mjs [文件路径]
import { PrintAgent } from '../../sdk/javascript/index.js';
import { readFileSync } from 'node:fs';

const BASE = process.env.PRINT_AGENT_URL || 'http://127.0.0.1:17890';

// 1. 登录（首次运行请先在 Web UI 完成初始化）
const client = new PrintAgent({ baseUrl: BASE });
const { token } = await client.login('admin', 'password123');
client.setToken(token);

// 2. 列出打印机
const printers = await client.printers.list();
console.log('打印机:', printers.map((p) => `${p.name} (${p.driver})`));
if (printers.length === 0) {
  console.error('无可用打印机，请先添加');
  process.exit(1);
}
const target = printers[0];

// 3. 上传文件打印（Node 环境用 Blob）
const filePath = process.argv[2] || 'sample.txt';
const data = readFileSync(filePath);
const blob = new Blob([data], { type: 'text/plain' });
blob.name = filePath.split('/').pop();

const job = await client.jobs.create({
  file: blob,
  printerId: target.id,
  options: { copies: 1, media: 'a4' },
  idempotencyKey: 'example-' + Date.now(),
});
console.log('任务已提交:', job.id, job.status);

// 4. 等待终态
const final = await client.jobs.wait(job.id, 60000);
console.log('最终状态:', final.status, final.error || '');

// 5. WebSocket 事件（浏览器环境）
// const sub = client.events((ev) => console.log('事件:', ev));
// setTimeout(() => sub.close(), 10000);