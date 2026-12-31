import { clearTokens, getTokens, saveTokens } from "./tokenStorage";

const API_BASE_URL = "http://localhost:8080";

// An error with the HTTP status and the error code sent by the API.
// The status is 0 when there was no response.
export class ApiError extends Error {
    constructor(status, code, message) {
        super(message);
        this.name = "ApiError";
        this.status = status;
        this.code = code;
    }
}

function createSessionExpiredError() {
    return new ApiError(
        401,
        "session_expired",
        "Your session has expired. Please log in again."
    );
}

// Sends a request and returns the response body, or null if there is none.
export async function sendRequest(path, { method = "GET", body, accessToken } = {}) {
    const headers = {};

    if (body !== undefined) {
        headers["Content-Type"] = "application/json";
    }

    if (accessToken) {
        headers.Authorization = `Bearer ${accessToken}`;
    }

    let response;

    try {
        response = await fetch(API_BASE_URL + path, {
            method,
            headers,
            body: body === undefined ? undefined : JSON.stringify(body),
        });
    } catch {
        // A stopped server and a CORS error look the same to JavaScript.
        // Only the browser console shows which one it was.
        throw new ApiError(
            0,
            "network_error",
            "Cannot reach the API. Check that it is running and allows this origin."
        );
    }

    if (response.status === 204) {
        return null;
    }

    // If the body is not JSON, use null instead of failing here.
    const responseBody = await response.json().catch(() => null);

    if (!response.ok || responseBody === null) {
        throw new ApiError(
            response.status,
            responseBody?.error?.code ?? "unexpected_response",
            responseBody?.error?.message ?? "The API sent an unexpected response."
        );
    }

    return responseBody;
}

// Exchanges the refresh token for a new pair of tokens.
async function refreshTokens() {
    const refreshToken = getTokens()?.refreshToken;

    if (!refreshToken) {
        throw createSessionExpiredError();
    }

    // The user may log out while the request is running. In that case its
    // result must not change the stored tokens.
    const isStillCurrent = () => getTokens()?.refreshToken === refreshToken;

    try {
        const tokenResponse = await sendRequest("/auth/refresh", {
            method: "POST",
            body: { refresh_token: refreshToken },
        });

        if (isStillCurrent()) {
            saveTokens(tokenResponse);
        }
    } catch (error) {
        const refreshTokenRejected = error.status === 400 || error.status === 401;

        // After a network or server error the token may still be valid.
        if (!refreshTokenRejected) {
            throw error;
        }

        if (isStillCurrent()) {
            clearTokens();
        }

        throw createSessionExpiredError();
    }
}

let refreshPromise = null;

// Each refresh token works only once, so requests that fail at the same
// time must share one refresh instead of each starting their own.
function refreshTokensOnce() {
    if (refreshPromise === null) {
        refreshPromise = refreshTokens().finally(() => {
            refreshPromise = null;
        });
    }

    return refreshPromise;
}

// Sends a request with the access token. If the API rejects the token,
// it refreshes the tokens and tries the request one more time.
export async function sendAuthenticatedRequest(path, options = {}) {
    const accessToken = getTokens()?.accessToken;

    if (!accessToken) {
        throw createSessionExpiredError();
    }

    try {
        return await sendRequest(path, { ...options, accessToken });
    } catch (error) {
        if (error.status !== 401) {
            throw error;
        }
    }

    // Another request may have refreshed the tokens in the meantime.
    if (getTokens()?.accessToken === accessToken) {
        await refreshTokensOnce();
    }

    const newAccessToken = getTokens()?.accessToken;

    if (!newAccessToken) {
        throw createSessionExpiredError();
    }

    return sendRequest(path, { ...options, accessToken: newAccessToken });
}
