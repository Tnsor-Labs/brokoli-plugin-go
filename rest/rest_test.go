package rest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAddress(t *testing.T) {
	for host, want := range map[string]string{
		"spark.example.com":             "https://spark.example.com:8998",
		"http://spark.example.com":      "http://spark.example.com:8998",
		"http://spark.example.com:80":   "http://spark.example.com:80",
		"https://gate.example.com/livy": "https://gate.example.com/livy",
	} {
		if got := Address(host, 8998); got != want {
			t.Errorf("%s: %s, want %s", host, got, want)
		}
	}
}

func TestDo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		login, password, _ := r.BasicAuth()
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/api/echo":
			_ = json.NewEncoder(w).Encode(map[string]any{"said": login + password + r.Header.Get("X-A") + string(body), "big": json.Number("9007199254740993")})
		case "/api/away":
			w.WriteHeader(http.StatusBadGateway)
		case "/api/text":
			_, _ = io.WriteString(w, "<html>")
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "no such thing\n")
		}
	}))
	c, err := New(server.URL+"/api", "u", "p", Headers(map[string]any{"headers": map[string]any{"X-A": 1}}))
	if err != nil {
		t.Fatal(err)
	}
	do := func(path string, out any) error {
		return c.Do(t.Context(), http.MethodPost, []string{path}, nil, map[string]int{"n": 1}, out)
	}
	var got struct {
		Said string `json:"said"`
		Big  any    `json:"big"`
	}
	if err := do("echo", &got); err != nil || got.Said != `up1{"n":1}` || got.Big != json.Number("9007199254740993") {
		t.Errorf("%+v, %v", got, err)
	}
	if err := do("none", nil); !IsStatus(err, http.StatusNotFound) || Unreachable(err) || err.Error() != "HTTP 404: no such thing" {
		t.Errorf("a no is %v", err)
	}
	if err := do("away", nil); !Unreachable(err) || NotSent(err) {
		t.Errorf("a proxy without its server is %v", err)
	}
	if err := do("text", &got); err == nil || !strings.Contains(err.Error(), "does not answer with JSON") {
		t.Errorf("a page is %v", err)
	}
	server.Close()
	if err := do("echo", nil); !Unreachable(err) || !NotSent(err) {
		t.Errorf("a server that is gone is %v", err)
	}
}

func TestNew(t *testing.T) {
	for _, address := range []string{"", "spark:8998", "ftp://spark"} {
		if _, err := New(address, "", "", nil); err == nil {
			t.Errorf("%q is taken as an address", address)
		}
	}
}

// The server moves on with each call, and the connection breaks before the
// second answer arrives.
func TestTakeAsksOnce(t *testing.T) {
	var asked atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body, _ := io.ReadAll(r.Body); len(body) > 0 || len(r.TransferEncoding) > 0 {
			t.Errorf("a body is sent: %q %q", body, r.TransferEncoding)
		}
		page := asked.Add(1)
		if page == 2 {
			panic(http.ErrAbortHandler)
		}
		_ = json.NewEncoder(w).Encode(page)
	}))
	defer server.Close()
	c, err := New(server.URL, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	var page int
	if err := c.Take(t.Context(), nil, nil, &page); err != nil || page != 1 {
		t.Fatal(page, err)
	}
	if err := c.Take(t.Context(), nil, nil, &page); !Unreachable(err) || asked.Load() != 2 {
		t.Errorf("page %d after %d calls, %v; want an error after 2", page, asked.Load(), err)
	}
}

func TestARedirectIsNotFollowed(t *testing.T) {
	var reached atomic.Int64
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	defer other.Close()
	server := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer server.Close()
	c, err := New(server.URL, "u", "p", map[string]string{"X-Token": "secret"})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Do(t.Context(), http.MethodPost, []string{"jobs"}, nil, map[string]any{}, nil); !IsStatus(err, http.StatusFound) || reached.Load() != 0 {
		t.Errorf("%v, and the other server got %d requests", err, reached.Load())
	}
}
