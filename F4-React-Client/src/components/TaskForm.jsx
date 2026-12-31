function TaskForm({ onAddTask, isSaving }) {
    async function handleSubmit(event) {
        event.preventDefault();

        const form = event.target;
        const taskTitle = form.elements.task.value.trim();

        if (taskTitle === "") {
            return;
        }

        const taskAdded = await onAddTask(taskTitle);

        // After an error, keep the text so the user can try again.
        if (taskAdded) {
            form.reset();
        }
    }

    return (
        <form onSubmit={handleSubmit}>
            <input
                type="text"
                name="task"
                placeholder="Enter a new task"
                readOnly={isSaving}
            />

            <button type="submit" disabled={isSaving}>Add Task</button>
        </form>
    );
}

export default TaskForm;
