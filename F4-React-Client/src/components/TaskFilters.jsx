import { taskStatuses } from "../taskStatuses";

function TaskFilters({ currentFilter, onFilterChange }) {
    return (
        <div>
            <button
                onClick={() => onFilterChange("all")}
                disabled={currentFilter === "all"}
            >
                All
            </button>

            {taskStatuses.map(status => (
                <button
                    key={status.value}
                    onClick={() => onFilterChange(status.value)}
                    disabled={currentFilter === status.value}
                >
                    {status.label}
                </button>
            ))}
        </div>
    );
}

export default TaskFilters;
