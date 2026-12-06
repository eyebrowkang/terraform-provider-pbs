package pbs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// ErrNotFound means that the object doesn't exist on the server.
var ErrNotFound = errors.New("not found")

// Section is one type of object in a PBS configuration file, such as the prune jobs under
// /config/prune. Each object has an ID, which is also the last part of its path.
//
// T is a struct whose fields carry the API's property names as JSON tags. A pointer or slice
// field is an optional property: nil, or an empty slice, means that it isn't set. A field
// tagged `pbs:"keep"` is only sent when it's set and is never cleared: a password that PBS
// doesn't return, or a property that the API can't clear. A field tagged `pbs:"clear=v"` is
// a property that the API can't clear, but that PBS stores as unset when it's written with
// its default v: an update writes v when the field isn't set. A field tagged `pbs:"create"`
// is a property that can only be set on create, such as a datastore's path: an update leaves
// it out.
type Section[T any] struct {
	c     *Client
	path  string
	idKey string
	// writes, if set, is held during each write: see Client.datastoreWrites.
	writes *sync.Mutex
}

func newSection[T any](c *Client, path, idKey string) Section[T] {
	return Section[T]{c: c, path: path, idKey: idKey}
}

// Get returns the object with the given ID, or ErrNotFound.
func (s Section[T]) Get(ctx context.Context, id string) (T, error) {
	var v T
	err := s.c.do(ctx, http.MethodGet, s.path+path(id), nil, nil, &v)
	if err != nil {
		return v, s.notFound(ctx, id, err)
	}
	return v, nil
}

// Create creates the object.
func (s Section[T]) Create(ctx context.Context, v T) error {
	defer s.lock()()
	return s.c.do(ctx, http.MethodPost, s.path, nil, v, nil)
}

// Update replaces the object's properties with v's: it sends the properties that are set,
// and clears the ones that aren't with the API's "delete" parameter.
func (s Section[T]) Update(ctx context.Context, id string, v T) error {
	body, err := updateBody(v, s.idKey)
	if err != nil {
		return err
	}
	defer s.lock()()
	return s.c.do(ctx, http.MethodPut, s.path+path(id), nil, body, nil)
}

// Delete deletes the object. An object that doesn't exist is no error.
func (s Section[T]) Delete(ctx context.Context, id string) error {
	unlock := s.lock()
	err := s.c.do(ctx, http.MethodDelete, s.path+path(id), nil, nil, nil)
	unlock()
	if err != nil {
		if err := s.notFound(ctx, id, err); errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	return nil
}

// lock holds the section's write lock, if it has one, and returns the function that releases it.
func (s Section[T]) lock() (unlock func()) {
	if s.writes == nil {
		return func() {}
	}
	s.writes.Lock()
	return s.writes.Unlock
}

// notFound turns err into ErrNotFound if the object doesn't exist. PBS mostly answers with
// HTTP 400 for a missing object, as for other errors, and some deletes with 404, so the list
// of objects decides, not the status or the message.
func (s Section[T]) notFound(ctx context.Context, id string, err error) error {
	var pbsErr *Error
	if !errors.As(err, &pbsErr) || (pbsErr.StatusCode != http.StatusBadRequest && pbsErr.StatusCode != http.StatusNotFound) {
		return err
	}
	var objects []map[string]any
	if listErr := s.c.do(ctx, http.MethodGet, s.path, nil, nil, &objects); listErr != nil {
		return err
	}
	if slices.ContainsFunc(objects, func(o map[string]any) bool { return o[s.idKey] == id }) {
		return err
	}
	return fmt.Errorf("%s%s: %w", s.path, path(id), ErrNotFound)
}

// updateBody returns the body of an update: v's properties without the ID, and "delete"
// with the optional properties that aren't set, or their defaults for `pbs:"clear=v"`.
// Properties tagged `pbs:"create"` are left out. The properties stay raw JSON, so values such
// as large integers are sent exactly as v has them.
func updateBody(v any, idKey string) (map[string]json.RawMessage, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(b, &body); err != nil {
		return nil, err
	}
	delete(body, idKey)

	var clear []string
	rv := reflect.ValueOf(v)
	for i := range rv.NumField() {
		field := rv.Type().Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		f := rv.Field(i)
		unset := (f.Kind() == reflect.Pointer && f.IsNil()) || (f.Kind() == reflect.Slice && f.Len() == 0)
		switch tag := field.Tag.Get("pbs"); {
		case tag == "create":
			delete(body, name)
		case !unset, tag == "keep":
		case strings.HasPrefix(tag, "clear="):
			body[name] = json.RawMessage(strings.TrimPrefix(tag, "clear="))
		default:
			clear = append(clear, name)
		}
	}
	if len(clear) > 0 {
		body["delete"], err = json.Marshal(clear)
		if err != nil {
			return nil, err
		}
	}
	return body, nil
}
