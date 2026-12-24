package api

import (
	"sort"
	"sync"
)

// Allowed task statuses.
const (
	StatusTodo       = "todo"
	StatusInProgress = "in_progress"
	StatusDone       = "done"
)

// Task is a single to-do item.
type Task struct {
	ID      int    `json:"id"`
	OwnerID string `json:"-"` // the user it belongs to; never sent to clients
	Title   string `json:"title"`
	Status  string `json:"status"`
}

// TaskStore is an in-memory, concurrency-safe store of tasks.
// It stores Task values (not pointers), so everything it returns is a copy.
// Every method works only on the tasks of the given owner. A task of another
// owner is treated as if it did not exist.
// Inputs are assumed to be validated by the caller (the HTTP handlers).
type TaskStore struct {
	mutex  sync.RWMutex
	tasks  map[int]Task
	nextID int
}

// NewTaskStore returns an empty store whose first assigned ID is 1.
func NewTaskStore() *TaskStore {
	return &TaskStore{
		tasks:  make(map[int]Task),
		nextID: 1,
	}
}

// List returns one page of the owner's tasks ordered by ascending ID, plus
// the total number of the owner's tasks matching the filter. An empty status
// matches all tasks. A page past the end yields an empty (non-nil) slice.
func (taskStore *TaskStore) List(ownerID, taskStatus string, pageNumber, pageLimit int) ([]Task, int) {
	taskStore.mutex.RLock()

	matchingTasks := []Task{}

	for _, task := range taskStore.tasks {
		if task.OwnerID == ownerID && (taskStatus == "" || task.Status == taskStatus) {
			matchingTasks = append(matchingTasks, task)
		}
	}

	taskStore.mutex.RUnlock()

	sort.Slice(matchingTasks, func(firstTaskIndex, secondTaskIndex int) bool {
		return matchingTasks[firstTaskIndex].ID < matchingTasks[secondTaskIndex].ID
	})

	total := len(matchingTasks)

	// Compare page numbers before multiplying: a huge page would overflow.
	// (total-1)/pageLimit is the zero-based index of the last page.
	if total == 0 || pageNumber-1 > (total-1)/pageLimit {
		return []Task{}, total
	}

	startIndex := (pageNumber - 1) * pageLimit
	endIndex := min(startIndex+pageLimit, total)

	pageTasks := make([]Task, endIndex-startIndex)
	copy(pageTasks, matchingTasks[startIndex:endIndex])

	return pageTasks, total
}

// ownedTask returns the task if it exists and belongs to the owner.
// The caller must hold the mutex.
func (taskStore *TaskStore) ownedTask(ownerID string, taskID int) (Task, bool) {
	task, taskExists := taskStore.tasks[taskID]

	if !taskExists || task.OwnerID != ownerID {
		return Task{}, false
	}

	return task, true
}

// Get returns the owner's task with the given ID, if it exists.
func (taskStore *TaskStore) Get(ownerID string, taskID int) (Task, bool) {
	taskStore.mutex.RLock()
	defer taskStore.mutex.RUnlock()

	return taskStore.ownedTask(ownerID, taskID)
}

// Create adds a new task for the owner and returns it with its assigned ID.
// IDs come from an incrementing counter and are never reused.
func (taskStore *TaskStore) Create(ownerID, title, taskStatus string) Task {
	taskStore.mutex.Lock()
	defer taskStore.mutex.Unlock()

	task := Task{
		ID:      taskStore.nextID,
		OwnerID: ownerID,
		Title:   title,
		Status:  taskStatus,
	}

	taskStore.tasks[task.ID] = task
	taskStore.nextID++

	return task
}

// Update replaces the title and status of the owner's task.
// It reports false if the owner has no task with the given ID.
func (taskStore *TaskStore) Update(ownerID string, taskID int, title, taskStatus string) (Task, bool) {
	taskStore.mutex.Lock()
	defer taskStore.mutex.Unlock()

	task, taskFound := taskStore.ownedTask(ownerID, taskID)

	if !taskFound {
		return Task{}, false
	}

	task.Title = title
	task.Status = taskStatus
	taskStore.tasks[taskID] = task

	return task, true
}

// Delete removes the owner's task with the given ID.
// It reports false if the owner has no task with the given ID.
func (taskStore *TaskStore) Delete(ownerID string, taskID int) bool {
	taskStore.mutex.Lock()
	defer taskStore.mutex.Unlock()

	if _, taskFound := taskStore.ownedTask(ownerID, taskID); !taskFound {
		return false
	}

	delete(taskStore.tasks, taskID)

	return true
}
