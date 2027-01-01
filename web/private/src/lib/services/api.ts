import { t } from "@/i18n/index.svelte";
import { fetchWithAuth } from "@/utils/auth";
import { apiUrl } from "@/services/api-base";

export { apiUrl, API_BASE_URL } from "@/services/api-base";

interface ApiResponse<T = any> {
  data: T;
  message?: string;
}

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    /** Tells the errors apart, see pkg/utils/webutil/codes.go. */
    public code?: string,
    /** What the error answer has besides the message. */
    public data?: any
  ) {
    super(message);
    this.name = "ApiError";
  }
}

/**
 * Backend error format: { success, message, data: { error } } (webutil.Response).
 * Prefer the detailed data.error over the generic message. A role that is too low is translated:
 * any button can meet it.
 */
export function extractErrorMessage(errorData: any, status: number): string {
  if (errorData?.code === "forbidden") {
    return t("errors.forbidden");
  }
  return errorData?.data?.error || errorData?.error || errorData?.message || `HTTP ${status}`;
}

/** What to tell about too many requests or a busy server, and when to try again. Null for every other answer. */
export function rateLimitText(response: Response): string | null {
  const isBusy = response.status === 503 && response.headers.has("Retry-After");
  if (response.status !== 429 && !isBusy) {
    return null;
  }
  const seconds = Number(response.headers.get("Retry-After")) || 60;
  return t("errors.rateLimited", { minutes: Math.ceil(seconds / 60) });
}

/** The reason of a refusal that any request can meet, and the fallback for other errors. */
export function refusalText(error: unknown, fallback: string): string {
  return error instanceof ApiError && ["forbidden", "rate_limited"].includes(error.code ?? "")
    ? error.message
    : fallback;
}

/** What to show in place of data that did not load. */
export function loadErrorText(error: unknown): string {
  return refusalText(error, t("errors.loadFailed"));
}

/** The error of an answer that is not a success. */
export async function apiError(response: Response): Promise<ApiError> {
  const errorData = await response.json().catch(() => ({}));
  return new ApiError(
    response.status,
    rateLimitText(response) ?? extractErrorMessage(errorData, response.status),
    errorData.code,
    errorData.data
  );
}

async function apiRequest<T = any>(endpoint: string, options: RequestInit = {}): Promise<T> {
  const finalUrl = apiUrl(endpoint);

  const config: RequestInit = {
    headers: {
      // The browser names a form itself, with its boundary.
      ...(options.body instanceof FormData ? {} : { "Content-Type": "application/json" }),
      ...options.headers
    },
    credentials: "include",
    ...options
  };

  const response = await fetchWithAuth(finalUrl, config);

  if (!response.ok) {
    throw await apiError(response);
  }

  const body = await response.text(); // empty if there is nothing to tell, e.g. after a deletion
  return (body ? JSON.parse(body) : {}) as T;
}

export async function apiGet<T = any>(endpoint: string): Promise<ApiResponse<T>> {
  return apiRequest(endpoint, { method: "GET" });
}

function requestBody(data: unknown): BodyInit | undefined {
  return data instanceof FormData ? data : data ? JSON.stringify(data) : undefined;
}

/** data is sent as JSON, a FormData as it is. */
export async function apiPost<T = any>(endpoint: string, data?: any, init?: RequestInit): Promise<ApiResponse<T>> {
  return apiRequest(endpoint, { ...init, method: "POST", body: requestBody(data) });
}

/** data as with apiPost */
export async function apiPut<T = any>(endpoint: string, data?: any, init?: RequestInit): Promise<ApiResponse<T>> {
  return apiRequest(endpoint, { ...init, method: "PUT", body: requestBody(data) });
}

export async function apiPatch<T = any>(endpoint: string, data?: any): Promise<ApiResponse<T>> {
  return apiRequest(endpoint, {
    method: "PATCH",
    body: data ? JSON.stringify(data) : undefined
  });
}

export async function apiDelete<T = any>(endpoint: string, init?: RequestInit): Promise<ApiResponse<T>> {
  return apiRequest(endpoint, { ...init, method: "DELETE" });
}
