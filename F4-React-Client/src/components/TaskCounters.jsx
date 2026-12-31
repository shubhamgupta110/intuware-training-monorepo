import { taskStatuses } from "../taskStatuses";

function TaskCounters({ tasks }) {
    return (
        <div>
            <p>Total Tasks: {tasks.length}</p>

            {taskStatuses.map(status => (
                <p key={status.value}>
                    {status.label}: {tasks.filter(task => task.status === status.value).length}
                </p>
            ))}
        </div>
    );
}

export default TaskCounters;
