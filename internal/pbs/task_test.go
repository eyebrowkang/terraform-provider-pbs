package pbs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const testUPID = "UPID:pbs:00000001:00000002:00000003:00000004:create-datastore:test:root@pam!t:"

// fakeTask serves a task at /nodes/localhost/tasks/{testUPID} that is running for the
// given number of status requests, then stops with exitStatus. Its log has 15 lines.
func fakeTask(t *testing.T, w http.ResponseWriter, r *http.Request, running *int, exitStatus string) bool {
	t.Helper()
	prefix := "/api2/json/nodes/localhost/tasks/" + testUPID
	switch r.URL.Path {
	case prefix + "/status":
		status := map[string]any{"upid": testUPID, "status": "running"}
		if *running == 0 {
			status = map[string]any{"upid": testUPID, "status": "stopped", "exitstatus": exitStatus}
		} else {
			*running--
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": status})
		return true
	case prefix + "/log":
		if r.URL.Query().Get("limit") != "0" {
			t.Errorf("log requested with limit %q, want 0 for the whole log", r.URL.Query().Get("limit"))
		}
		var lines []map[string]any
		for n := 1; n <= 15; n++ {
			lines = append(lines, map[string]any{"n": n, "t": fmt.Sprintf("line %d", n)})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": lines, "total": 15})
		return true
	}
	return false
}

func TestWaitTask(t *testing.T) {
	for _, tc := range []struct {
		exitStatus string
		wantErr    bool
	}{
		{"OK", false},
		{"WARNINGS: 2", false},
		{"unable to create chunk store - directory is not empty", true},
	} {
		t.Run(tc.exitStatus, func(t *testing.T) {
			running := 2
			c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				if !fakeTask(t, w, r, &running, tc.exitStatus) {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
				}
			})
			err := c.waitTask(context.Background(), testUPID)
			if running != 0 {
				t.Errorf("returned while the task was running")
			}
			if !tc.wantErr {
				if err != nil {
					t.Errorf("err = %v", err)
				}
				return
			}
			var taskErr *TaskError
			if !errors.As(err, &taskErr) {
				t.Fatalf("err = %v, want *TaskError", err)
			}
			want := &TaskError{UPID: testUPID, ExitStatus: tc.exitStatus, Log: []string{
				"line 6", "line 7", "line 8", "line 9", "line 10", "line 11", "line 12", "line 13", "line 14", "line 15",
			}}
			if !reflect.DeepEqual(taskErr, want) {
				t.Errorf("err = %#v, want %#v", taskErr, want)
			}
			if !strings.Contains(err.Error(), tc.exitStatus) || !strings.Contains(err.Error(), "line 15") {
				t.Errorf("message %q lacks the exit status or the log", err)
			}
		})
	}
}

func TestWaitTaskCanceled(t *testing.T) {
	running := 1000
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		fakeTask(t, w, r, &running, "OK")
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.waitTask(ctx, testUPID); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestCreateDatastore(t *testing.T) {
	running := 1
	var body map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if fakeTask(t, w, r, &running, "OK") {
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/api2/json/config/datastore" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = io.WriteString(w, `{"data":"`+testUPID+`"}`)
	})
	d := Datastore{Name: "main", Path: "/datastore/main", Comment: ptr("c")}
	if err := c.CreateDatastore(context.Background(), d, true); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"name": "main", "path": "/datastore/main", "comment": "c", "reuse-datastore": true}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("body = %v, want %v", body, want)
	}
	if running != 0 {
		t.Errorf("didn't wait for the task")
	}
}

func TestDeleteDatastore(t *testing.T) {
	running := 1
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if fakeTask(t, w, r, &running, "OK") {
			return
		}
		if r.Method != http.MethodDelete || r.URL.Path != "/api2/json/config/datastore/main" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		// The data and the jobs stay.
		if got := r.URL.RawQuery; got != "keep-job-configs=true" {
			t.Errorf("query = %q", got)
		}
		_, _ = io.WriteString(w, `{"data":"`+testUPID+`"}`)
	})
	if err := c.DeleteDatastore(context.Background(), "main"); err != nil {
		t.Fatal(err)
	}
	if running != 0 {
		t.Errorf("didn't wait for the task")
	}
}

func TestDeleteMissingDatastoreSucceeds(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api2/json/config/datastore" {
			_, _ = io.WriteString(w, `{"data":[]}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "datastore 'main' does not exist.")
	})
	if err := c.DeleteDatastore(context.Background(), "main"); err != nil {
		t.Errorf("err = %v", err)
	}
}

// PBS holds the datastores' lock while a task creates a datastore: no other datastore write
// may reach it meanwhile.
func TestDatastoreWritesOneAtATime(t *testing.T) {
	var mu sync.Mutex
	polls, creating, overlap := 0, false, false
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/api2/json/config/datastore" && r.Method == http.MethodPost:
			overlap = overlap || creating
			creating = true
			_, _ = io.WriteString(w, `{"data":"`+testUPID+`"}`)
		case r.URL.Path == "/api2/json/config/datastore/other" && r.Method == http.MethodPut:
			overlap = overlap || creating
			_, _ = io.WriteString(w, `{"data":null}`)
		case strings.HasSuffix(r.URL.Path, "/status"):
			// The task runs for one poll.
			status := "running"
			if polls++; polls > 1 {
				status, creating = "stopped", false
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"status": status, "exitstatus": "OK"}})
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
	})

	var wg sync.WaitGroup
	wg.Go(func() {
		if err := c.CreateDatastore(context.Background(), Datastore{Name: "new", Path: "/new"}, false); err != nil {
			t.Error(err)
		}
	})
	time.Sleep(10 * time.Millisecond)
	wg.Go(func() {
		if err := c.Datastores().Update(context.Background(), "other", Datastore{Name: "other"}); err != nil {
			t.Error(err)
		}
	})
	wg.Wait()
	if overlap {
		t.Error("a datastore write reached PBS while a task was creating a datastore")
	}
}
