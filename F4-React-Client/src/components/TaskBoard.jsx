import TaskList from "./TaskList";

function TaskBoard({ tasks, isSaving, onStatusChange, onDeleteTask, onEditTask }) {
    return (
        <section>
            <h2>My Tasks</h2>

            <TaskList
                tasks={tasks}
                isSaving={isSaving}
                onStatusChange={onStatusChange}
                onDeleteTask={onDeleteTask}
                onEditTask={onEditTask}
            />
        </section>
    );
}

export default TaskBoard;
