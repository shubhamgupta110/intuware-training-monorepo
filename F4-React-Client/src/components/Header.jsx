function Header({ totalTasks }) {
    return (
        <header>
            <h1>My Task Board</h1>
            <p>Manage your daily tasks</p>
            <p>Total Tasks: {totalTasks}</p>
        </header>
    );
}

export default Header;