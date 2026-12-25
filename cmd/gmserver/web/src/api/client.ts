export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

async function extractErrorMessage(res: Response): Promise<string> {
  const text = (await res.text()).trim();
  if (!text) return `请求失败（HTTP ${res.status}）`;
  try {
    const parsed = JSON.parse(text) as { error?: string; message?: string };
    return parsed.error || parsed.message || text;
  } catch {
    return text;
  }
}

export async function apiFetch(url: string, init?: RequestInit): Promise<Response> {
  const res = await fetch(url, {
    credentials: 'same-origin',
    ...init,
  });
  if (res.status === 401) {
    window.location.href = '/login';
    throw new ApiError(401, '登录已过期，请重新登录');
  }
  if (!res.ok) {
    throw new ApiError(res.status, await extractErrorMessage(res));
  }
  return res;
}

export async function apiJson<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await apiFetch(url, init);
  return (await res.json()) as T;
}

export async function apiPostJson<T>(url: string, body: unknown): Promise<{ data: T; applied: boolean; response: Response }> {
  const res = await apiFetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const applied = res.headers.get('X-Config-Applied') === 'true';
  if (res.status === 204) {
    return { data: undefined as T, applied, response: res };
  }
  const data = (await res.json()) as T;
  return { data, applied, response: res };
}
