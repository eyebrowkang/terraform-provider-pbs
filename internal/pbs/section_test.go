package pbs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"testing"
)

type testObject struct {
	ID       string   `json:"id"`
	Required string   `json:"required"`
	Optional *string  `json:"optional,omitempty"`
	Number   *int64   `json:"number,omitempty"`
	Secret   *string  `json:"secret,omitempty" pbs:"keep"`
	List     []string `json:"list,omitempty"`
	Enable   *bool    `json:"enable,omitempty" pbs:"clear=true"`
	Path     string   `json:"path,omitempty" pbs:"create"`
}

func ptr[T any](v T) *T { return &v }

func TestUpdateBody(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   testObject
		want map[string]any
	}{
		{
			name: "unset optional properties are cleared",
			in:   testObject{ID: "x", Required: "r"},
			want: map[string]any{"required": "r", "delete": []any{"optional", "number", "list"}, "enable": true},
		},
		{
			name: "integers beyond float64's precision are kept",
			in:   testObject{ID: "x", Required: "r", Optional: ptr("o"), Number: ptr(int64(9007199254740993)), List: []string{"a"}},
			want: map[string]any{"required": "r", "optional": "o", "number": json.Number("9007199254740993"), "list": []any{"a"}, "enable": true},
		},
		{
			name: "set properties are sent",
			in:   testObject{ID: "x", Required: "r", Optional: ptr(""), Number: ptr(int64(0)), Secret: ptr("s"), List: []string{"a", "b"}, Enable: ptr(false)},
			want: map[string]any{"required": "r", "optional": "", "number": json.Number("0"), "secret": "s", "list": []any{"a", "b"}, "enable": false},
		},
		{
			name: "a property that the API can't clear is written with its default",
			in:   testObject{ID: "x", Required: "r", Optional: ptr("o"), Number: ptr(int64(1)), List: []string{"a"}},
			want: map[string]any{"required": "r", "optional": "o", "number": json.Number("1"), "list": []any{"a"}, "enable": true},
		},
		{
			name: "a property that's only set on create is left out",
			in:   testObject{ID: "x", Required: "r", Optional: ptr("o"), Number: ptr(int64(1)), List: []string{"a"}, Path: "/p"},
			want: map[string]any{"required": "r", "optional": "o", "number": json.Number("1"), "list": []any{"a"}, "enable": true},
		},
		{
			name: "an empty list is cleared",
			in:   testObject{ID: "x", Required: "r", Optional: ptr("o"), Number: ptr(int64(1)), List: []string{}},
			want: map[string]any{"required": "r", "optional": "o", "number": json.Number("1"), "delete": []any{"list"}, "enable": true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := updateBody(tc.in, "id")
			if err != nil {
				t.Fatal(err)
			}
			// Compare the JSON that's sent, with numbers as written.
			b, _ := json.Marshal(body)
			var got map[string]any
			d := json.NewDecoder(bytes.NewReader(b))
			d.UseNumber()
			_ = d.Decode(&got)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("body = %v, want %v", got, tc.want)
			}
		})
	}
}

// fakeSection serves a section with the given objects at /api2/json/test. A missing object
// is HTTP 400, as on PBS.
func fakeSection(t *testing.T, objects map[string]testObject, handle func(w http.ResponseWriter, r *http.Request) bool) Section[testObject] {
	t.Helper()
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if handle != nil && handle(w, r) {
			return
		}
		if r.URL.Path == "/api2/json/test" && r.Method == http.MethodGet {
			list := []testObject{}
			for _, o := range objects {
				list = append(list, o)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
			return
		}
		id := r.URL.Path[len("/api2/json/test/"):]
		o, ok := objects[id]
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, "no such object '"+id+"'")
			return
		}
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{"data": o})
		case http.MethodDelete:
			_, _ = io.WriteString(w, `{"data":null}`)
		}
	})
	return newSection[testObject](c, "/test", "id")
}

func TestGet(t *testing.T) {
	s := fakeSection(t, map[string]testObject{"a": {ID: "a", Required: "r", Number: ptr(int64(3))}}, nil)
	got, err := s.Get(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	if got.Required != "r" || got.Number == nil || *got.Number != 3 || got.Optional != nil {
		t.Errorf("got %+v", got)
	}
}

func TestGetMissingIsErrNotFound(t *testing.T) {
	s := fakeSection(t, map[string]testObject{"a": {ID: "a"}}, nil)
	_, err := s.Get(context.Background(), "b")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestGetOtherErrorIsKept(t *testing.T) {
	// The object exists but reading it fails: the error isn't ErrNotFound.
	s := fakeSection(t, map[string]testObject{"a": {ID: "a"}}, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/api2/json/test/a" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, "something else")
			return true
		}
		return false
	})
	_, err := s.Get(context.Background(), "a")
	var pbsErr *Error
	if errors.Is(err, ErrNotFound) || !errors.As(err, &pbsErr) || pbsErr.Message != "something else" {
		t.Fatalf("err = %v, want the server's error", err)
	}
}

func TestGetServerErrorIsKept(t *testing.T) {
	s := fakeSection(t, nil, func(w http.ResponseWriter, _ *http.Request) bool {
		w.WriteHeader(http.StatusInternalServerError)
		return true
	})
	_, err := s.Get(context.Background(), "a")
	var pbsErr *Error
	if errors.Is(err, ErrNotFound) || !errors.As(err, &pbsErr) || pbsErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("err = %v, want HTTP 500", err)
	}
}

func TestDeleteMissingSucceeds(t *testing.T) {
	s := fakeSection(t, nil, nil)
	if err := s.Delete(context.Background(), "a"); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteMissingWith404Succeeds(t *testing.T) {
	// Some deletes, such as a remote's, answer 404 for a missing object.
	s := fakeSection(t, nil, func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "remote 'a' does not exist.")
			return true
		}
		return false
	})
	if err := s.Delete(context.Background(), "a"); err != nil {
		t.Fatal(err)
	}
}

func TestDelete404OfExistingObjectIsKept(t *testing.T) {
	// The list decides, not the status.
	s := fakeSection(t, map[string]testObject{"a": {ID: "a"}}, func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNotFound)
			return true
		}
		return false
	})
	if err := s.Delete(context.Background(), "a"); err == nil {
		t.Fatal("no error")
	}
}

func TestUpdateSendsBodyToObjectPath(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	s := fakeSection(t, nil, func(w http.ResponseWriter, r *http.Request) bool {
		gotPath = r.URL.EscapedPath()
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = io.WriteString(w, `{"data":null}`)
		return true
	})
	if err := s.Update(context.Background(), "a/b", testObject{ID: "a/b", Required: "r", Number: ptr(int64(1))}); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api2/json/test/a%2Fb" {
		t.Errorf("path = %s", gotPath)
	}
	want := map[string]any{"required": "r", "number": float64(1), "delete": []any{"optional", "list"}, "enable": true}
	if !reflect.DeepEqual(gotBody, want) {
		t.Errorf("body = %v, want %v", gotBody, want)
	}
}
