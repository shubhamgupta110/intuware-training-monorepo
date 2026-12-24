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
	ID     int    `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// TaskStore is an in-memory, concurrency-safe store of tasks.
// It stores Task values (not pointers), so everything it returns is a copy.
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

// List returns one page of tasks ordered by ascending ID, plus the total
// number of tasks matching the filter. An empty status matches all tasks.
// A page past the end yields an empty (non-nil) slice.
func (taskStore *TaskStore) List(taskStatus string, pageNumber, pageLimit int) ([]Task, int) {
	taskStore.mutex.RLock()

	matchingTasks := make([]Task, 0, len(taskStore.tasks))

	for _, task := range taskStore.tasks {
		if taskStatus == "" || task.Status == taskStatus {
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

// Get returns the task with the given ID, if it exists.
func (taskStore *TaskStore) Get(taskID int) (Task, bool) {
	taskStore.mutex.RLock()
	defer taskStore.mutex.RUnlock()

	task, taskExists := taskStore.tasks[taskID]

	return task, taskExists
}

// Create adds a new task and returns it with its assigned ID.
// IDs come from an incrementing counter and are never reused.
func (taskStore *TaskStore) Create(title, taskStatus string) Task {
	taskStore.mutex.Lock()
	defer taskStore.mutex.Unlock()

	task := Task{
		ID:     taskStore.nextID,
		Title:  title,
		Status: taskStatus,
	}

	taskStore.tasks[task.ID] = task
	taskStore.nextID++

	return task
}

// Update replaces the title and status of an existing task.
// It reports false if no task has the given ID.
func (taskStore *TaskStore) Update(taskID int, title, taskStatus string) (Task, bool) {
	taskStore.mutex.Lock()
	defer taskStore.mutex.Unlock()

	_, taskExists := taskStore.tasks[taskID]

	if !taskExists {
		return Task{}, false
	}

	task := Task{
		ID:     taskID,
		Title:  title,
		Status: taskStatus,
	}

	taskStore.tasks[taskID] = task

	return task, true
}

// Delete removes the task with the given ID.
// It reports false if no task has the given ID.
func (taskStore *TaskStore) Delete(taskID int) bool {
	taskStore.mutex.Lock()
	defer taskStore.mutex.Unlock()

	_, taskExists := taskStore.tasks[taskID]

	if !taskExists {
		return false
	}

	delete(taskStore.tasks, taskID)

	return true
}
