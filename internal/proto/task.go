package proto

type TaskRow struct {
	RowHeader
	Group    string        `json:"g"`
	Num      int           `json:"num"`
	Title    string        `json:"title"`
	Origin   string        `json:"origin"`
	Brief    string        `json:"brief,omitempty"`
	Plan     string        `json:"plan,omitempty"`
	State    string        `json:"state"`
	Report   string        `json:"report,omitempty"`
	Assignee string        `json:"assignee"`
	Asked    []string      `json:"asked,omitempty"`
	Depends  []string      `json:"depends"`
	Wait     *TaskWait     `json:"wait"`
	Failures int           `json:"failures"`
	Thread   ThreadSummary `json:"thread"`
	Stats    TaskStats     `json:"stats"`
	Created  int64         `json:"created"`
	Req      string        `json:"req,omitempty"`
	Branch   string        `json:"branch,omitempty"`
	Commit   string        `json:"commit,omitempty"`
	// Model and Effort are what the task's session of its assignee starts
	// with in place of the member's own (contracts/rows.md section 4).
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

// TaskWait is the latest reason a task is not moving. A wait of kind secretary
// names the decision card the secretary is asked about and no people. By is on
// a wait of kind manual: the member who paused the task.
type TaskWait struct {
	Kind  string   `json:"kind"`
	Msg   string   `json:"msg,omitempty"`
	Who   []string `json:"who,omitempty"`
	Since int64    `json:"since"`
	By    string   `json:"by,omitempty"`
}

type ThreadSummary struct {
	Count  int            `json:"count"`
	Rounds int            `json:"rounds"`
	Last   *ThreadMessage `json:"last,omitempty"`
}

type ThreadMessage struct {
	By        string `json:"by"`
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	Timestamp int64  `json:"ts"`
}

type TaskStats struct {
	Started int64  `json:"started"`
	Ended   *int64 `json:"ended"`
}
