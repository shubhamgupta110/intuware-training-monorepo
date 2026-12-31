import { useState } from "react";

import { taskStatuses } from "../taskStatuses";

function TaskList({ tasks, isSaving, onStatusChange, onDeleteTask, onEditTask }) {
    const [editingTaskId, setEditingTaskId] = useState(null);
    const [editedTitle, setEditedTitle] = useState("");

    function handleEdit(task) {
        setEditingTaskId(task.id);
        setEditedTitle(task.title);
    }

    async function handleSave(task) {
        const newTitle = editedTitle.trim();

        if (newTitle === "") {
            return;
        }

        const taskSaved = await onEditTask(task, newTitle);

        // After an error, keep the editor open so the user can try again.
        if (taskSaved) {
            handleCancel();
        }
    }

    function handleCancel() {
        setEditingTaskId(null);
        setEditedTitle("");
    }

    return (
        <div>
            {tasks.length === 0 ? (
                <p>No tasks found.</p>
            ) : (
                tasks.map((task) => (
                    <div key={task.id}>
                        {editingTaskId === task.id ? (
                            <>
                                <input
                                    type="text"
                                    value={editedTitle}
                                    onChange={(event) =>
                                        setEditedTitle(event.target.value)
                                    }
                                    readOnly={isSaving}
                                />

                                <button
                                    onClick={() => handleSave(task)}
                                    disabled={isSaving}
                                >
                                    Save
                                </button>

                                <button onClick={handleCancel} disabled={isSaving}>
                                    Cancel
                                </button>
                            </>
                        ) : (
                            <>
                                <span
                                    style={{
                                        textDecoration: task.status === "done"
                                            ? "line-through"
                                            : "none",
                                    }}
                                >
                                    {task.title}
                                </span>

                                <button
                                    onClick={() => handleEdit(task)}
                                    disabled={isSaving}
                                >
                                    Edit
                                </button>

                                <select
                                    aria-label={`Status of ${task.title}`}
                                    value={task.status}
                                    onChange={(event) =>
                                        onStatusChange(task, event.target.value)
                                    }
                                    disabled={isSaving}
                                >
                                    {taskStatuses.map((status) => (
                                        <option key={status.value} value={status.value}>
                                            {status.label}
                                        </option>
                                    ))}
                                </select>

                                <button
                                    onClick={() => onDeleteTask(task)}
                                    disabled={isSaving}
                                >
                                    Delete
                                </button>
                            </>
                        )}
                    </div>
                ))
            )}
        </div>
    );
}

export default TaskList;
