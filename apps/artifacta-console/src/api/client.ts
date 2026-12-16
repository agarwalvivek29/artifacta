// Same-origin fetch client. The session is the HttpOnly hn_session cookie, so
// the console never sees or stores a token (spec 46, Security).

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

export async function api<T>(
  method: string,
  url: string,
  body?: unknown,
): Promise<T> {
  const init: RequestInit = {
    method,
    credentials: "same-origin",
    headers: { Accept: "application/json" },
  };
  if (body !== undefined) {
    init.headers = { ...init.headers, "Content-Type": "application/json" };
    init.body = JSON.stringify(body);
  }
  const res = await fetch(url, init);
  if (!res.ok)
    throw new ApiError(
      res.status,
      (await res.text().catch(() => "")) || res.statusText,
    );
  if (res.status === 204) return undefined as T;
  const ct = res.headers.get("Content-Type") || "";
  return (ct.includes("json") ? res.json() : res.text()) as Promise<T>;
}

export const enc = encodeURIComponent;
