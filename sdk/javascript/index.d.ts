export interface PrintAgentOptions { baseUrl?: string; token?: string; }
export interface JobOptions {
  media?: string; sides?: string; color?: boolean; resolution?: string;
  fit_page?: boolean; raw?: boolean; hold?: boolean;
}
export interface Job {
  id: string; printer_id: string; status: 'RECEIVED'|'QUEUED'|'PRINTING'|'SUBMITTED'|'COMPLETED'|'FAILED'|'CANCELLED'|'UNKNOWN';
  document_name: string; document_format: string; copies: number; error?: string;
  created_at: string; updated_at: string; submitted_at?: string; completed_at?: string;
  options: JobOptions; idempotency_key?: string; driver_job_id?: string; retry_count: number;
}
export interface Printer {
  id: string; name: string; driver: 'winspool'|'cups'|'raw'|'ipp'|'mock'; uri: string;
  config: { host?: string; port?: number; queue?: string; insecure_skip_verify?: boolean; device_uri?: string };
  capabilities: Capabilities; is_system: boolean; enabled: boolean;
}
export interface Capabilities {
  formats: string[]|null; media: string[]|null; sides: string[]|null; color: boolean;
  resolutions: string[]|null; copies_max: number; make_model: string;
  state: string; state_reason: string[]|null; accepting: boolean;
}
export interface CreateJobParams {
  file: Blob; printerId: string; options?: JobOptions; idempotencyKey?: string;
  onProgress?: (pct: number) => void;
}
export declare class PrintAgentError extends Error { code: string; status: number; }
export declare class PrintAgent {
  constructor(opts?: PrintAgentOptions);
  baseUrl: string; token: string;
  setToken(token: string): void;
  health(): Promise<{ status: string; version: string; mode: string; tls: boolean }>;
  setupStatus(): Promise<{ initialized: boolean }>;
  init(username: string, password: string): Promise<{ token: string; role: string }>;
  login(username: string, password: string): Promise<{ token: string; role: string }>;
  pair(code: string, name?: string): Promise<{ token: string; client_id: string; role: string; expires_in_hours: number }>;
  printers: {
    list(): Promise<Printer[]>;
    get(id: string): Promise<Printer>;
    create(spec: { name: string; driver: string; uri?: string; config?: object }): Promise<Printer>;
    rescan(): Promise<{ added: number }>;
    update(id: string, patch: { name?: string; enabled?: boolean }): Promise<Printer>;
    remove(id: string): Promise<{ deleted: boolean }>;
    capabilities(id: string): Promise<Capabilities>;
    testPage(id: string): Promise<Job>;
    acl(id: string): Promise<{ printer_id: string; client_id: string; can_print: boolean; can_raw: boolean }[]>;
    setAcl(id: string, clientId: string, acl: { can_print: boolean; can_raw: boolean }): Promise<object>;
  };
  jobs: {
    create(p: CreateJobParams): Promise<Job>;
    list(params?: { status?: string; printer_id?: string; limit?: number }): Promise<Job[]>;
    get(id: string): Promise<Job>;
    cancel(id: string): Promise<Job>;
    wait(id: string, timeoutMs?: number, intervalMs?: number): Promise<Job>;
  };
  clients: {
    list(): Promise<object[]>;
    pairingCode(scope?: { printers?: string[]; raw?: boolean; ttl_hours?: number }): Promise<{ code: string; expires_at: string; scope: object }>;
    revoke(id: string): Promise<{ revoked: boolean }>;
  };
  tokens: {
    list(): Promise<object[]>;
    create(spec: { name: string; role?: string; raw_allowed?: boolean; ttl_hours?: number }): Promise<{ token: string; name: string; role: string }>;
    revoke(id: string): Promise<{ revoked: boolean }>;
  };
  settings: { get(): Promise<object>; update(patch: object): Promise<{ saved: boolean; restart_required: boolean }>; };
  audit(limit?: number): Promise<object[]>;
  discovery(): Promise<{ name: string; host: string; port: number; type: string; queue: string; make_model?: string }[]>;
  connectInfo(): Promise<{ mode: string; urls: string[]; tls: boolean; mdns_name: string; security_warning?: string }>;
  qrUrl(): string;
  events(onEvent: (ev: { type: string; job_id?: string; printer_id?: string; status?: string; time?: string }) => void): { close(): void };
}
export default PrintAgent;