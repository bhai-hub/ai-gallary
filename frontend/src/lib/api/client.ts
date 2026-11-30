import { getFirebaseAuth } from "@/lib/firebase/client";
import type { ApiEnvelope, ApiMeta } from "./types";

const DEFAULT_API_BASE_URL =
  process.env.NODE_ENV === "production"
    ? "https://ai-gallary.onrender.com/api/v1"
    : "http://localhost:8080/api/v1";

const API_BASE_URL = (process.env.NEXT_PUBLIC_API_URL || DEFAULT_API_BASE_URL).replace(/\/+$/, "");

export class ApiClientError extends Error {
  status: number;
  code: string;
  requestId?: string;

  constructor(status: number, code: string, message: string, requestId?: string) {
    super(message);
    this.status = status;
    this.code = code;
    this.requestId = requestId;
  }
}

async function getBearerToken(forceRefresh = false): Promise<string | null> {
  const auth = getFirebaseAuth();
  const user = auth?.currentUser;
  if (!user) return null;
  return user.getIdToken(forceRefresh);
}

interface RequestOptions extends Omit<RequestInit, "body"> {
  body?: unknown;
  requireAuth?: boolean;
}

export async function apiRequestWithMeta<T>(
  path: string,
  options: RequestOptions = {}
): Promise<{ data: T; meta?: ApiMeta }> {
  const { body, requireAuth = true, headers, ...rest } = options;

  const execFetch = async (forceRefresh: boolean): Promise<Response> => {
    const token = requireAuth ? await getBearerToken(forceRefresh) : null;
    if (requireAuth && !token) {
      throw new ApiClientError(401, "UNAUTHENTICATED", "Sign in required to access this resource.");
    }

    const reqHeaders = new Headers(headers);
    if (body !== undefined && !(body instanceof FormData)) {
      reqHeaders.set("Content-Type", "application/json");
    }
    if (token) {
      reqHeaders.set("Authorization", `Bearer ${token}`);
    }

    return fetch(`${API_BASE_URL}${path}`, {
      ...rest,
      headers: reqHeaders,
      body: body === undefined ? undefined : body instanceof FormData ? body : JSON.stringify(body),
    });
  };

  let res = await execFetch(false);
  if (res.status === 401 && requireAuth) {
    // Attempt one forced Firebase ID token refresh on 401.
    res = await execFetch(true);
  }

  let parsed: ApiEnvelope<T> | null = null;
  try {
    parsed = (await res.json()) as ApiEnvelope<T>;
  } catch {
    // Handled below when parsed is null
  }

  if (!res.ok || !parsed?.success) {
    throw new ApiClientError(
      res.status,
      parsed?.error?.code || "API_ERROR",
      parsed?.error?.message || `Request failed with status ${res.status}`,
      parsed?.request_id
    );
  }

  return { data: parsed.data, meta: parsed.meta };
}

export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const res = await apiRequestWithMeta<T>(path, options);
  return res.data;
}
