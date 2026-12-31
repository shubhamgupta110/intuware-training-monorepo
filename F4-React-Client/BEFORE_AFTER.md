# BEFORE_AFTER.md

## F2 Pain Points vs F3 React Solutions

This document explains how React solves the problems identified while building the F2 Task Board using plain JavaScript.

### 1. Manual DOM Manipulation

**Before – F2 (Plain JavaScript)**

Task elements had to be created, updated and removed manually using DOM methods such as `createElement()`, `appendChild()` and `innerHTML`.

**After – F3 (React)**

React uses JSX to describe the UI. When state changes, React updates the required UI automatically.

Example:
```jsx
{tasks.map(task => (
    <div key={task.id}>{task.title}</div>
))}
```

### 2. Keeping Multiple Counters in Sync

**Before – F2 (Plain JavaScript)**

Header and sidebar counters needed separate DOM updates. Missing an update could cause incorrect counts.

**After – F3 (React)**

The `App` component maintains one tasks state using `useState`. Total, active and completed counts are calculated from the same tasks array and passed through props.

Example:
```jsx
const totalTasks = tasks.length;
const activeTasks = tasks.filter(task => !task.completed).length;
const completedTasks = tasks.filter(task => task.completed).length;
```

### 3. Keeping Multiple Views in Sync

**Before – F2 (Plain JavaScript)**

List View and Kanban View required separate rendering logic. Both views had to be updated after task changes.

**After – F3 (React)**

Both `TaskBoard` and `KanbanBoard` receive the same task data from `App`. React updates both views when the shared state changes.

### 4. Managing Inline Editing

**Before – F2 (Plain JavaScript)**

Inline editing required manually replacing task elements, managing input fields and handling Save and Cancel events.

**After – F3 (React)**

The `TaskList` component uses `useState` to track the editing task ID and edited title. Save and Cancel are handled through React event handlers.

Example:
```jsx
const [editingTaskId, setEditingTaskId] = useState(null);
const [editedTitle, setEditedTitle] = useState("");
```

### 5. Managing Application State and Undo

**Before – F2 (Plain JavaScript)**

Task changes and Undo required manually tracking previous values and updating the DOM.

**After – F3 (React)**

React state manages task data and the last action. The `undoLastAction()` function restores the previous task title or deleted task.

Example:
```jsx
const [lastAction, setLastAction] = useState(null);
```

### 6. XSS and Unsafe HTML Rendering

**Before – F2 (Plain JavaScript)**

Using `innerHTML` with untrusted task titles can create an XSS vulnerability.

**After – F3 (React)**

React renders task titles as text by default when they are inserted through JSX expressions. It does not interpret them as HTML.

Example:
```jsx
<span>{task.title}</span>
```

This avoids interpreting a task title as executable HTML. Avoid using `dangerouslySetInnerHTML` with untrusted content.

---

## Conclusion

The F3 React Task Board uses component-based development, shared state, props, `useState`, `useEffect`, and JSX.

Compared with F2, React reduces manual DOM manipulation and makes it easier to keep task data, counters and multiple views synchronized.