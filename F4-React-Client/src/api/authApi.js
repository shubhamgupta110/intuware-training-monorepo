import { sendRequest } from "./apiClient";
import { clearTokens, saveTokens } from "./tokenStorage";

// The register response already contains tokens, so no login is needed after it.
export async function register(email, password) {
    const tokenResponse = await sendRequest("/auth/register", {
        method: "POST",
        body: { email, password },
    });

    saveTokens(tokenResponse);
}

export async function login(email, password) {
    const tokenResponse = await sendRequest("/auth/login", {
        method: "POST",
        body: { email, password },
    });

    saveTokens(tokenResponse);
}

// The API has no logout endpoint, so this only removes the tokens from the browser.
export function logout() {
    clearTokens();
}
