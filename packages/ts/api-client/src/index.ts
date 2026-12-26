import { ERROR_CODES, ERROR_FALLBACK_MESSAGES, type Envelope } from "@guard-care/contracts";

export class ApiError extends Error {
  code: number;
  status: number;
  body: unknown;
  requestId?: string;

  constructor(message: string, code: number, status: number, body: unknown, requestId?: string) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.status = status;
    this.body = body;
    this.requestId = requestId;
  }
}

export interface ApiClientOptions {
  baseUrl: string;
  getAccessToken?: () => string | null;
  /** Called on 401 to refresh; return a new access token or null. */
  onRefresh?: () => Promise<string | null>;
  onUnauthorized?: () => void;
}

export interface RequestOptions {
  auth?: boolean;
  query?: Record<string, string | number | undefined | null>;
  signal?: AbortSignal;
  /** Extra request headers, e.g. Idempotency-Key for write endpoints. */
  headers?: Record<string, string>;
}

export class ApiClient {
  constructor(private readonly options: ApiClientOptions) {}

  private buildUrl(path: string, query?: RequestOptions["query"]): string {
    const base = this.options.baseUrl.replace(/\/+$/, "");
    const p = path.startsWith("/") ? path : `/${path}`;
    const raw = base + p;
    const pairs: string[] = [];
    if (query) {
      for (const [k, v] of Object.entries(query)) {
        if (v !== undefined && v !== null && v !== "") {
          pairs.push(`${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`);
        }
      }
    }
    const qs = pairs.length ? `?${pairs.join("&")}` : "";
    // Absolute base (production config) or same-origin relative base (dev proxy).
    if (/^https?:\/\//i.test(raw)) {
      const url = new URL(raw);
      url.search = qs;
      return url.toString();
    }
    return raw + qs;
  }

  private async rawRequest<T>(method: string, path: string, body: unknown, opts: RequestOptions, token: string | null): Promise<T> {
    const headers: Record<string, string> = { Accept: "application/json" };
    if (body !== undefined) headers["Content-Type"] = "application/json";
    if (opts.auth !== false && token) headers.Authorization = `Bearer ${token}`;
    if (opts.headers) Object.assign(headers, opts.headers);
    let res: Response;
    try {
      res = await fetch(this.buildUrl(path, opts.query), {
        method,
        headers,
        body: body !== undefined ? JSON.stringify(body) : undefined,
        signal: opts.signal,
      });
    } catch (e) {
      throw new ApiError("网络异常，请检查服务是否启动后重试", 0, 0, null);
    }
    const requestId = res.headers.get("X-Request-Id") ?? undefined;
    let payload: Envelope<T> | null = null;
    try {
      payload = (await res.json()) as Envelope<T>;
    } catch {
      payload = null;
    }
    if (!payload) {
      throw new ApiError(res.ok ? "响应格式异常" : `服务异常（HTTP ${res.status}）`, 50000, res.status, null, requestId);
    }
    if (!res.ok || payload.code !== 0) {
      const fallback = ERROR_FALLBACK_MESSAGES[payload.code] ?? "请求失败，请稍后重试";
      const message = payload.message && payload.message !== "ok" ? payload.message : fallback;
      throw new ApiError(message, payload.code, res.status, payload.body, requestId);
    }
    return payload.body;
  }

  async request<T>(method: string, path: string, body?: unknown, opts: RequestOptions = {}): Promise<T> {
    const token = opts.auth === false ? null : (this.options.getAccessToken?.() ?? null);
    try {
      return await this.rawRequest<T>(method, path, body, opts, token);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401 && opts.auth !== false && this.options.onRefresh) {
        const isRefreshable =
          e.code === ERROR_CODES.UNAUTHORIZED || e.code === ERROR_CODES.REFRESH_TOKEN_INVALID;
        if (isRefreshable) {
          const newToken = await this.options.onRefresh();
          if (newToken) {
            return this.rawRequest<T>(method, path, body, opts, newToken);
          }
        }
        this.options.onUnauthorized?.();
      }
      throw e;
    }
  }

  get<T>(path: string, opts?: RequestOptions): Promise<T> {
    return this.request<T>("GET", path, undefined, opts);
  }
  post<T>(path: string, body?: unknown, opts?: RequestOptions): Promise<T> {
    return this.request<T>("POST", path, body, opts);
  }
  patch<T>(path: string, body?: unknown, opts?: RequestOptions): Promise<T> {
    return this.request<T>("PATCH", path, body, opts);
  }
  put<T>(path: string, body?: unknown, opts?: RequestOptions): Promise<T> {
    return this.request<T>("PUT", path, body, opts);
  }
}
