import { sendAuthenticatedRequest } from "./apiClient";

// The largest page size the API allows.
const PAGE_LIMIT = 100;

// Returns all tasks. The API sends them in pages, but the counters
// and filters need the complete list.
export async function listTasks() {
    const allTasks = [];
    let pageNumber = 1;
    let totalTasks = 0;

    do {
        const taskPage = await sendAuthenticatedRequest(
            `/tasks?page=${pageNumber}&limit=${PAGE_LIMIT}`
        );

        allTasks.push(...taskPage.data);
        totalTasks = taskPage.total;
        pageNumber += 1;
    } while ((pageNumber - 1) * PAGE_LIMIT < totalTasks);

    return allTasks;
}

export function createTask(title, status) {
    return sendAuthenticatedRequest("/tasks", {
        method: "POST",
        body: { title, status },
    });
}

// PUT replaces the whole task, so the API requires both title and status.
export function updateTask(taskId, title, status) {
    return sendAuthenticatedRequest(`/tasks/${taskId}`, {
        method: "PUT",
        body: { title, status },
    });
}

export function deleteTask(taskId) {
    return sendAuthenticatedRequest(`/tasks/${taskId}`, { method: "DELETE" });
}
