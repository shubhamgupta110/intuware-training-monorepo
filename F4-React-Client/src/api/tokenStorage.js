// sessionStorage survives a page refresh and is cleared when the tab closes.
// Any script running on the page can read it, so never render untrusted HTML.
const ACCESS_TOKEN_KEY = "accessToken";
const REFRESH_TOKEN_KEY = "refreshToken";

// Returns both tokens, or null when nobody is logged in.
export function getTokens() {
    const accessToken = sessionStorage.getItem(ACCESS_TOKEN_KEY);
    const refreshToken = sessionStorage.getItem(REFRESH_TOKEN_KEY);

    if (!accessToken || !refreshToken) {
        return null;
    }

    return { accessToken, refreshToken };
}

// Saves the tokens from a register, login or refresh response.
export function saveTokens(tokenResponse) {
    sessionStorage.setItem(ACCESS_TOKEN_KEY, tokenResponse.access_token);
    sessionStorage.setItem(REFRESH_TOKEN_KEY, tokenResponse.refresh_token);
}

export function clearTokens() {
    sessionStorage.removeItem(ACCESS_TOKEN_KEY);
    sessionStorage.removeItem(REFRESH_TOKEN_KEY);
}
