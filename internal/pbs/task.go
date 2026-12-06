package pbs

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// taskTimeout bounds how long waitTask waits for a task.
const taskTimeout = 30 * time.Minute

// taskLogLines is how many of a failed task's last log lines TaskError keeps.
const taskLogLines = 10

// TaskError is a task that failed: the request that started it succeeded, but the task
// didn't.
type TaskError struct {
	UPID string
	// ExitStatus is PBS's result of the task, such as the error message.
	ExitStatus string
	// Log is the end of the task's log.
	Log []string
}

func (e *TaskError) Error() string {
	msg := fmt.Sprintf("task %s failed: %s", e.UPID, e.ExitStatus)
	if len(e.Log) > 0 {
		msg += "\nEnd of its log:\n" + strings.Join(e.Log, "\n")
	}
	return msg
}

// waitTask waits until the task with the given UPID stops. It returns a *TaskError if the
// task failed: its exit status is neither "OK" nor "WARNINGS: n".
func (c *Client) waitTask(ctx context.Context, upid string) error {
	ctx, cancel := context.WithTimeout(ctx, taskTimeout)
	defer cancel()
	taskPath := "/nodes/localhost/tasks" + path(upid)

	delay := 100 * time.Millisecond
	for {
		var status struct {
			Status     string `json:"status"`
			ExitStatus string `json:"exitstatus"`
		}
		if err := c.do(ctx, http.MethodGet, taskPath+"/status", nil, nil, &status); err != nil {
			return fmt.Errorf("waiting for task %s, which may still be running: %w", upid, err)
		}
		if status.Status == "stopped" {
			if status.ExitStatus == "OK" || strings.HasPrefix(status.ExitStatus, "WARNINGS: ") {
				return nil
			}
			return &TaskError{UPID: upid, ExitStatus: status.ExitStatus, Log: c.taskLog(ctx, taskPath)}
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for task %s, which may still be running: %w", upid, ctx.Err())
		case <-time.After(delay):
		}
		delay = min(2*delay, 2*time.Second)
	}
}

// taskLog returns the last lines of a task's log, or none if it can't be read: the task's
// exit status is the error, its log only helps.
func (c *Client) taskLog(ctx context.Context, taskPath string) []string {
	var lines []struct {
		T string `json:"t"`
	}
	// A limit of 0 reads the whole log.
	if err := c.do(ctx, http.MethodGet, taskPath+"/log", url.Values{"limit": {"0"}}, nil, &lines); err != nil {
		return nil
	}
	lines = lines[max(0, len(lines)-taskLogLines):]
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.T
	}
	return out
}
