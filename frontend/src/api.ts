async function request<T>(method: string, url: string, body?: BodyInit, contentType?: string): Promise<T> {
  const headers: Record<string, string> = {};
  if (contentType) headers["Content-Type"] = contentType;
  const res = await fetch(url, { method, body, headers });
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error((data as { error?: string }).error ?? `Error ${res.status}`);
  return data as T;
}

export const api = {
  get: <T>(url: string) => request<T>("GET", url),
  put: <T>(url: string, body: unknown) => request<T>("PUT", url, JSON.stringify(body), "application/json"),
  del: (url: string) => request<void>("DELETE", url),
  postText: <T>(url: string, text: string) => request<T>("POST", url, text, "text/plain; charset=utf-8"),
};
