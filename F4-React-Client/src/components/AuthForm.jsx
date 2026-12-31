import { useState } from "react";

import { login, register } from "../api/authApi";

function AuthForm({ sessionMessage, onLoggedIn }) {
    const [isRegistering, setIsRegistering] = useState(false);
    const [email, setEmail] = useState("");
    const [password, setPassword] = useState("");
    const [errorMessage, setErrorMessage] = useState(sessionMessage);
    const [isSubmitting, setIsSubmitting] = useState(false);

    const formTitle = isRegistering ? "Register" : "Log In";

    async function handleSubmit(event) {
        event.preventDefault();
        setErrorMessage("");
        setIsSubmitting(true);

        try {
            if (isRegistering) {
                await register(email, password);
            } else {
                await login(email, password);
            }

            onLoggedIn();
        } catch (error) {
            setErrorMessage(error.message);
            setIsSubmitting(false);
        }
    }

    function handleModeChange() {
        setIsRegistering(!isRegistering);
        setErrorMessage("");
    }

    return (
        <section>
            <h1>My Task Board</h1>
            <h2>{formTitle}</h2>

            {errorMessage && <p role="alert">{errorMessage}</p>}

            <form onSubmit={handleSubmit}>
                <div>
                    <label htmlFor="email">Email: </label>
                    <input
                        id="email"
                        type="email"
                        autoComplete="email"
                        value={email}
                        onChange={event => setEmail(event.target.value)}
                        required
                    />
                </div>

                <div>
                    <label htmlFor="password">Password: </label>
                    <input
                        id="password"
                        type="password"
                        autoComplete={isRegistering ? "new-password" : "current-password"}
                        value={password}
                        onChange={event => setPassword(event.target.value)}
                        required
                    />
                </div>

                <button type="submit" disabled={isSubmitting}>
                    {formTitle}
                </button>
            </form>

            <button onClick={handleModeChange} disabled={isSubmitting}>
                {isRegistering
                    ? "Already have an account? Log in"
                    : "No account yet? Register"}
            </button>
        </section>
    );
}

export default AuthForm;
