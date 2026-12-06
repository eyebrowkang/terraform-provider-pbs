package pbs

import (
	"context"
	"errors"
	"net/http"
	"net/url"
)

// Datastore is a datastore's configuration, /config/datastore/{name}. Creating and deleting
// one run as tasks: use CreateDatastore and DeleteDatastore.
type Datastore struct {
	Name       string  `json:"name"`
	Path       string  `json:"path" pbs:"create"`
	Comment    *string `json:"comment,omitempty"`
	GCSchedule *string `json:"gc-schedule,omitempty"`
	VerifyNew  *bool   `json:"verify-new,omitempty"`
}

// Datastores are the datastores' configurations. The client writes one datastore at a time.
func (c *Client) Datastores() Section[Datastore] {
	s := newSection[Datastore](c, "/config/datastore", "name")
	s.writes = &c.datastoreWrites
	return s
}

// CreateDatastore creates the datastore and waits for the task. PBS creates it in an empty
// directory, or with reuse in one that holds a datastore already, whose data it takes over.
func (c *Client) CreateDatastore(ctx context.Context, d Datastore, reuse bool) error {
	body := struct {
		Datastore
		Reuse bool `json:"reuse-datastore,omitempty"`
	}{d, reuse}
	c.datastoreWrites.Lock()
	defer c.datastoreWrites.Unlock()
	var upid string
	if err := c.do(ctx, http.MethodPost, "/config/datastore", nil, body, &upid); err != nil {
		return err
	}
	return c.waitTask(ctx, upid)
}

// DeleteDatastore removes the datastore's configuration and waits for the task. It never
// deletes the data, and keeps the jobs and ACL entries that refer to the datastore. A
// datastore that doesn't exist is no error.
func (c *Client) DeleteDatastore(ctx context.Context, name string) error {
	c.datastoreWrites.Lock()
	defer c.datastoreWrites.Unlock()
	var upid string
	err := c.do(ctx, http.MethodDelete, "/config/datastore"+path(name), url.Values{"keep-job-configs": {"true"}}, nil, &upid)
	if err != nil {
		if err := c.Datastores().notFound(ctx, name, err); errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	return c.waitTask(ctx, upid)
}
