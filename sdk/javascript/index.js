/**
 * Print Agent JavaScript SDK（零依赖，浏览器 / Node 18+）。
 * 用法：
 *   const client = new PrintAgent({ baseUrl: 'http://127.0.0.1:17890', token });
 *   const job = await client.jobs.create({ file, printerId, options: { copies: 1 } });
 */

export class PrintAgentError extends Error {
  constructor(code, message, status) {
    super(message);
    this.code = code;
    this.status = status;
  }
}

export class PrintAgent {
  /** @param {{baseUrl?: string, token?: string}} opts */
  constructor(opts = {}) {
    this.baseUrl = (opts.baseUrl || 'http://127.0.0.1:17890').replace(/\/$/, '');
    this.token = opts.token || '';
  }

  setToken(token) { this.token = token; }

  async _req(method, path, body, isForm = false) {
    const headers = {};
    if (this.token) headers['Authorization'] = 'Bearer ' + this.token;
    if (body && !isForm) headers['Content-Type'] = 'application/json';
    const resp = await fetch(this.baseUrl + path, {
      method,
      headers,
      body: body ? (isForm ? body : JSON.stringify(body)) : undefined,
    });
    let data = null;
    try { data = await resp.json(); } catch { /* 非 JSON 响应 */ }
    if (!resp.ok) {
      const e = data && data.error ? data.error : { code: 'http_' + resp.status, message: resp.statusText };
      throw new PrintAgentError(e.code, e.message, resp.status);
    }
    return data ? data.data : null;
  }

  // ---- 公开端点 ----
  health() { return this._req('GET', '/api/v1/health'); }
  setupStatus() { return this._req('GET', '/api/v1/setup/status'); }
  init(username, password) { return this._req('POST', '/api/v1/setup/init', { username, password }); }
  login(username, password) { return this._req('POST', '/api/v1/auth/login', { username, password }); }
  pair(code, name) { return this._req('POST', '/api/v1/auth/pair', { code, name }); }

  // ---- 打印机 ----
  printers = {
    list: () => this._req('GET', '/api/v1/printers'),
    get: (id) => this._req('GET', `/api/v1/printers/${encodeURIComponent(id)}`),
    create: (spec) => this._req('POST', '/api/v1/printers', spec),
    rescan: () => this._req('POST', '/api/v1/printers/rescan'),
    update: (id, patch) => this._req('PATCH', `/api/v1/printers/${encodeURIComponent(id)}`, patch),
    remove: (id) => this._req('DELETE', `/api/v1/printers/${encodeURIComponent(id)}`),
    capabilities: (id) => this._req('GET', `/api/v1/printers/${encodeURIComponent(id)}/capabilities`),
    testPage: (id) => this._req('POST', `/api/v1/printers/${encodeURIComponent(id)}/test-page`),
    acl: (id) => this._req('GET', `/api/v1/printers/${encodeURIComponent(id)}/acl`),
    setAcl: (id, clientId, acl) => this._req('PUT', `/api/v1/printers/${encodeURIComponent(id)}/acl/${encodeURIComponent(clientId)}`, acl),
  };

  // ---- 任务 ----
  jobs = {
    /**
     * 创建打印任务。
     * @param {{file: Blob|File, printerId: string, options?: object, idempotencyKey?: string, onProgress?: (pct:number)=>void}} p
     */
    create: (p) => {
      const form = new FormData();
      form.append('file', p.file, p.file.name || 'document');
      form.append('printer_id', p.printerId);
      if (p.options) form.append('options', JSON.stringify(p.options));
      if (p.idempotencyKey) form.append('idempotency_key', p.idempotencyKey);
      // 需要上传进度时用 XHR（浏览器环境）
      if (p.onProgress && typeof XMLHttpRequest !== 'undefined') {
        return new Promise((resolve, reject) => {
          const xhr = new XMLHttpRequest();
          xhr.open('POST', this.baseUrl + '/api/v1/jobs');
          if (this.token) xhr.setRequestHeader('Authorization', 'Bearer ' + this.token);
          xhr.upload.onprogress = (e) => {
            if (e.lengthComputable) p.onProgress(Math.round((e.loaded / e.total) * 100));
          };
          xhr.onload = () => {
            let data = null;
            try { data = JSON.parse(xhr.responseText); } catch { }
            if (xhr.status >= 200 && xhr.status < 300) resolve(data.data);
            else {
              const e = data && data.error ? data.error : { code: 'http_' + xhr.status, message: xhr.statusText };
              reject(new PrintAgentError(e.code, e.message, xhr.status));
            }
          };
          xhr.onerror = () => reject(new PrintAgentError('network', '网络错误', 0));
          xhr.send(form);
        });
      }
      return this._req('POST', '/api/v1/jobs', form, true);
    },
    list: (params = {}) => {
      const q = new URLSearchParams(params).toString();
      return this._req('GET', '/api/v1/jobs' + (q ? '?' + q : ''));
    },
    get: (id) => this._req('GET', `/api/v1/jobs/${encodeURIComponent(id)}`),
    cancel: (id) => this._req('POST', `/api/v1/jobs/${encodeURIComponent(id)}/cancel`),
    /** 轮询等待终态。@returns {Promise<object>} */
    wait: async (id, timeoutMs = 120000, intervalMs = 1000) => {
      const deadline = Date.now() + timeoutMs;
      for (;;) {
        const j = await this.jobs.get(id);
        if (['COMPLETED', 'FAILED', 'CANCELLED', 'UNKNOWN'].includes(j.status)) return j;
        if (Date.now() > deadline) throw new PrintAgentError('timeout', '等待任务超时', 0);
        await new Promise((r) => setTimeout(r, intervalMs));
      }
    },
  };

  // ---- 管理 ----
  clients = {
    list: () => this._req('GET', '/api/v1/clients'),
    pairingCode: (scope) => this._req('POST', '/api/v1/clients/pairing-code', scope || {}),
    revoke: (id) => this._req('DELETE', `/api/v1/clients/${encodeURIComponent(id)}`),
  };
  tokens = {
    list: () => this._req('GET', '/api/v1/tokens'),
    create: (spec) => this._req('POST', '/api/v1/tokens', spec),
    revoke: (id) => this._req('DELETE', `/api/v1/tokens/${encodeURIComponent(id)}`),
  };
  settings = {
    get: () => this._req('GET', '/api/v1/settings'),
    update: (patch) => this._req('PATCH', '/api/v1/settings', patch),
  };
  audit(limit = 200) { return this._req('GET', `/api/v1/audit?limit=${limit}`); }
  discovery() { return this._req('GET', '/api/v1/discovery/printers'); }
  connectInfo() { return this._req('GET', '/api/v1/connect/info'); }
  qrUrl() { return `${this.baseUrl}/api/v1/connect/qr?token=${encodeURIComponent(this.token)}`; }

  /**
   * WebSocket 事件订阅（自动重连）。
   * @param {(ev: object) => void} onEvent
   * @returns {{close: () => void}}
   */
  events(onEvent) {
    let closed = false;
    let ws = null;
    let delay = 3000;
    const connect = () => {
      if (closed) return;
      const url = this.baseUrl.replace(/^http/, 'ws') + '/api/v1/events?token=' + encodeURIComponent(this.token);
      ws = new WebSocket(url);
      ws.onmessage = (e) => {
        try { onEvent(JSON.parse(e.data)); } catch { }
      };
      ws.onopen = () => { delay = 3000; };
      ws.onclose = () => {
        if (!closed) {
          setTimeout(connect, delay);
          delay = Math.min(delay * 2, 30000);
        }
      };
    };
    connect();
    return { close: () => { closed = true; if (ws) ws.close(); } };
  }
}

export default PrintAgent;