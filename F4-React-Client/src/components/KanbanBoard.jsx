import TaskList from "./TaskList";
import { taskStatuses } from "../taskStatuses";

function KanbanBoard({ tasks, isSaving, onStatusChange, onDeleteTask, onEditTask }) {
    return (
        <section>
            <h2>Kanban Board</h2>

            <div>
                {taskStatuses.map(status => (
                    <div key={status.value}>
                        <h3>{status.label}</h3>
                        <TaskList
                            tasks={tasks.filter(task => task.status === status.value)}
                            isSaving={isSaving}
                            onStatusChange={onStatusChange}
                            onDeleteTask={onDeleteTask}
                            onEditTask={onEditTask}
                        />
                    </div>
                ))}
            </div>
        </section>
    );
}

export default KanbanBoard;
