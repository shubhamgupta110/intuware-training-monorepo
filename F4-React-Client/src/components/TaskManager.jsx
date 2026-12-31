import { useState, useEffect } from "react";

import Header from "./Header";
import TaskForm from "./TaskForm";
import TaskFilters from "./TaskFilters";
import TaskCounters from "./TaskCounters";
import TaskBoard from "./TaskBoard";
import KanbanBoard from "./KanbanBoard";
import * as taskApi from "../api/taskApi";

function TaskManager({ onLogout, onSessionExpired }) {
    const [tasks, setTasks] = useState([]);
    const [isLoading, setIsLoading] = useState(true);
    const [loadFailed, setLoadFailed] = useState(false);
    const [loadAttempt, setLoadAttempt] = useState(1);
    const [isSaving, setIsSaving] = useState(false);
    const [errorMessage, setErrorMessage] = useState("");

    const [currentFilter, setCurrentFilter] = useState("all");
    const [currentView, setCurrentView] = useState("list");
    const [currentSort, setCurrentSort] = useState("default");
    const [lastAction, setLastAction] = useState(null);

    function handleApiError(error) {
        if (error.code === "session_expired") {
            onSessionExpired(error.message);
            return;
        }

        setErrorMessage(error.message);
    }

    // Loads the tasks at the start and again after every click on Retry.
    useEffect(() => {
        // Set when the component is removed, for example after a logout.
        // The response is then no longer needed.
        let isCancelled = false;

        async function loadTasks() {
            try {
                const loadedTasks = await taskApi.listTasks();

                if (!isCancelled) {
                    setTasks(loadedTasks);
                }
            } catch (error) {
                if (!isCancelled) {
                    setLoadFailed(true);
                    handleApiError(error);
                }
            } finally {
                if (!isCancelled) {
                    setIsLoading(false);
                }
            }
        }

        loadTasks();

        return () => {
            isCancelled = true;
        };
        // Only a new attempt should load the tasks again, not every render.
        // oxlint-disable-next-line react-hooks/exhaustive-deps
    }, [loadAttempt]);

    function retryLoading() {
        setErrorMessage("");
        setLoadFailed(false);
        setIsLoading(true);
        setLoadAttempt(previousAttempt => previousAttempt + 1);
    }

    // Runs one change through the API. The buttons are disabled meanwhile, so
    // changes cannot overlap. Returns true if the change was successful.
    async function runTaskAction(action, taskId) {
        setErrorMessage("");
        setIsSaving(true);

        try {
            await action();
            return true;
        } catch (error) {
            if (error.code === "not_found") {
                removeTask(taskId);
                setLastAction(null);
            }

            handleApiError(error);
            return false;
        } finally {
            setIsSaving(false);
        }
    }

    function removeTask(taskId) {
        setTasks(previousTasks =>
            previousTasks.filter(task => task.id !== taskId)
        );
    }

    function replaceTask(updatedTask) {
        setTasks(previousTasks =>
            previousTasks.map(task =>
                task.id === updatedTask.id ? updatedTask : task
            )
        );
    }

    function addTask(title) {
        return runTaskAction(async () => {
            const createdTask = await taskApi.createTask(title, "todo");
            setTasks(previousTasks => [...previousTasks, createdTask]);
        });
    }

    function changeTaskStatus(task, newStatus) {
        return runTaskAction(async () => {
            replaceTask(await taskApi.updateTask(task.id, task.title, newStatus));
        }, task.id);
    }

    function deleteTask(task) {
        return runTaskAction(async () => {
            await taskApi.deleteTask(task.id);
            removeTask(task.id);
            setLastAction({ type: "delete", task: task });
        }, task.id);
    }

    async function editTask(task, newTitle) {
        if (task.title === newTitle) return true;

        return runTaskAction(async () => {
            replaceTask(await taskApi.updateTask(task.id, newTitle, task.status));
            setLastAction({
                type: "edit",
                taskId: task.id,
                oldTitle: task.title,
            });
        }, task.id);
    }

    function undoLastAction() {
        if (!lastAction) return;

        if (lastAction.type === "delete") {
            // The API cannot restore a deleted task, so this creates it again.
            // It gets a new ID and moves to the end of the list.
            runTaskAction(async () => {
                const { title, status } = lastAction.task;
                const createdTask = await taskApi.createTask(title, status);
                setTasks(previousTasks => [...previousTasks, createdTask]);
                setLastAction(null);
            });
        } else if (lastAction.type === "edit") {
            const { taskId, oldTitle } = lastAction;

            runTaskAction(async () => {
                // The status may have changed since the edit, so keep the current one.
                const { status } = tasks.find(task => task.id === taskId);
                replaceTask(await taskApi.updateTask(taskId, oldTitle, status));
                setLastAction(null);
            }, taskId);
        }
    }

    const filteredTasks = tasks.filter(
        task => currentFilter === "all" || task.status === currentFilter
    );

    const sortedTasks = [...filteredTasks];

    if (currentSort === "az") {
        sortedTasks.sort((a, b) =>
            a.title.localeCompare(b.title)
        );
    } else if (currentSort === "za") {
        sortedTasks.sort((a, b) =>
            b.title.localeCompare(a.title)
        );
    }

    const logoutButton = (
        <div>
            <button onClick={onLogout} disabled={isSaving}>
                Log Out
            </button>
        </div>
    );

    if (isLoading) {
        return (
            <div>
                {logoutButton}
                <p>Loading tasks...</p>
            </div>
        );
    }

    if (loadFailed) {
        return (
            <div>
                {logoutButton}
                <p role="alert">{errorMessage}</p>
                <button onClick={retryLoading}>Retry</button>
            </div>
        );
    }

    return (
        <div>
            {logoutButton}

            <Header totalTasks={tasks.length} />

            <TaskCounters tasks={tasks} />

            {errorMessage && <p role="alert">{errorMessage}</p>}

            <TaskForm onAddTask={addTask} isSaving={isSaving} />

            <TaskFilters
                currentFilter={currentFilter}
                onFilterChange={setCurrentFilter}
            />

            <div>
                <label htmlFor="sort-tasks">Sort Tasks: </label>

                <select
                    id="sort-tasks"
                    value={currentSort}
                    onChange={event => setCurrentSort(event.target.value)}
                >
                    <option value="default">Default</option>
                    <option value="az">A-Z</option>
                    <option value="za">Z-A</option>
                </select>
            </div>

            <div>
                <button
                    onClick={undoLastAction}
                    disabled={!lastAction || isSaving}
                >
                    Undo Last Action
                </button>
            </div>

            <div>
                <button onClick={() => setCurrentView("list")}>
                    List View
                </button>

                <button onClick={() => setCurrentView("kanban")}>
                    Kanban View
                </button>
            </div>

            {currentView === "list" ? (
                <TaskBoard
                    tasks={sortedTasks}
                    isSaving={isSaving}
                    onStatusChange={changeTaskStatus}
                    onDeleteTask={deleteTask}
                    onEditTask={editTask}
                />
            ) : (
                <KanbanBoard
                    tasks={sortedTasks}
                    isSaving={isSaving}
                    onStatusChange={changeTaskStatus}
                    onDeleteTask={deleteTask}
                    onEditTask={editTask}
                />
            )}
        </div>
    );
}

export default TaskManager;
