import { useState } from "react";

import AuthForm from "./components/AuthForm";
import TaskManager from "./components/TaskManager";
import { logout } from "./api/authApi";
import { getTokens } from "./api/tokenStorage";

import "./App.css";

function App() {
    const [isLoggedIn, setIsLoggedIn] = useState(() => getTokens() !== null);
    const [sessionMessage, setSessionMessage] = useState("");

    function handleLoggedIn() {
        setSessionMessage("");
        setIsLoggedIn(true);
    }

    function handleLogout() {
        logout();
        setIsLoggedIn(false);
    }

    function handleSessionExpired(message) {
        setSessionMessage(message);
        setIsLoggedIn(false);
    }

    // Logging out removes TaskManager from the page. This also clears its
    // state, so the next user never sees the tasks of the previous one.
    return isLoggedIn ? (
        <TaskManager
            onLogout={handleLogout}
            onSessionExpired={handleSessionExpired}
        />
    ) : (
        <AuthForm
            sessionMessage={sessionMessage}
            onLoggedIn={handleLoggedIn}
        />
    );
}

export default App;
