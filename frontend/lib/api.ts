/**
 * Base API client. The backend session cookie is the source of truth, so we
 * always include credentials. Errors come back in the shape:
 *   { error: { code: string, message: string } }
 */

export class ApiError extends Error {
  code: string;
  status: number;
  constructor(opts: { code: string; message: string; status: number }) {
    super(opts.message);
    this.code = opts.code;
    this.status = opts.status;
  }
}

type ApiOptions = Omit<RequestInit, "body"> & { body?: unknown };

const BASE = "/api"; // proxied to backend via next.config rewrites

export async function api<T = unknown>(path: string, opts: ApiOptions = {}): Promise<T> {
  const { body, headers, ...rest } = opts;

  const res = await fetch(`${BASE}${path}`, {
    credentials: "include",
    headers: {
      "Content-Type": "application/json",
      Accept: "application/json",
      ...(headers ?? {}),
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
    ...rest,
  });

  if (res.status === 204) return undefined as T;

  const text = await res.text();
  const data = text ? JSON.parse(text) : undefined;

  if (!res.ok) {
    const err = (data && data.error) ?? { code: "unknown", message: res.statusText };
    throw new ApiError({ code: err.code, message: err.message, status: res.status });
  }

  return data as T;
}
