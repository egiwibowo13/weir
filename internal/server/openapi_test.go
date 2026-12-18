package server

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"

	"github.com/egiwibowo13/weir/internal/platform/clock"
)

const apiDir = "../../api"

// spec loads the YAML files of the contract and follows $ref between them.
type spec struct {
	t     *testing.T
	files map[string]any
}

func (s spec) file(name string) any {
	s.t.Helper()
	if doc, ok := s.files[name]; ok {
		return doc
	}
	data, err := os.ReadFile(filepath.Join(apiDir, name))
	if err != nil {
		s.t.Fatal(err)
	}
	var doc any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		s.t.Fatalf("%s: %v", name, err)
	}
	s.files[name] = doc
	return doc
}

// resolve returns the node a $ref written in file points to, and its file.
func (s spec) resolve(file, ref string) (string, any) {
	s.t.Helper()
	target, pointer, _ := strings.Cut(ref, "#")
	if target != "" {
		file = filepath.Join(filepath.Dir(file), target)
	}
	node := s.file(file)
	for _, part := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		part, err := url.PathUnescape(part)
		if err != nil {
			s.t.Fatalf("%s: bad ref %q", file, ref)
		}
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		object, ok := node.(map[string]any)
		if !ok || object[part] == nil {
			s.t.Fatalf("ref %q does not resolve in %s", ref, file)
		}
		node = object[part]
	}
	return file, node
}

func (s spec) checkRefs(file string, node any) {
	s.t.Helper()
	switch n := node.(type) {
	case map[string]any:
		if ref, ok := n["$ref"].(string); ok {
			s.resolve(file, ref)
		}
		for _, v := range n {
			s.checkRefs(file, v)
		}
	case []any:
		for _, v := range n {
			s.checkRefs(file, v)
		}
	}
}

// operations returns "METHOD /path" mapped to the x-weir-task marker, which is
// empty for implemented operations.
func (s spec) operations() map[string]string {
	s.t.Helper()
	root := s.file("openapi.yaml").(map[string]any)
	out, ids := map[string]string{}, map[string]bool{}
	for path, item := range root["paths"].(map[string]any) {
		_, resolved := s.resolve("openapi.yaml", item.(map[string]any)["$ref"].(string))
		for method, value := range resolved.(map[string]any) {
			if method == "parameters" || method == "servers" {
				continue
			}
			operation := value.(map[string]any)
			id, _ := operation["operationId"].(string)
			if id == "" || ids[id] {
				s.t.Errorf("%s %s: missing or repeated operationId", method, path)
			}
			ids[id] = true
			task, _ := operation["x-weir-task"].(string)
			out[strings.ToUpper(method)+" "+path] = task
		}
	}
	return out
}

// Every route must be in the spec. Every operation in the spec must have a
// route, unless it names the task that will add it.
func TestRoutesMatchOpenAPI(t *testing.T) {
	s := spec{t: t, files: map[string]any{}}
	operations := s.operations()
	files, err := filepath.Glob(filepath.Join(apiDir, "*", "*.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no spec files: %v", err)
	}
	for _, path := range append(files, filepath.Join(apiDir, "openapi.yaml")) {
		name, err := filepath.Rel(apiDir, path)
		if err != nil {
			t.Fatal(err)
		}
		s.checkRefs(name, s.file(name))
	}

	app := Wire(Deps{Clock: clock.System{}})
	routes, ok := app.Admin.(chi.Routes)
	if !ok {
		t.Fatal("admin handler is not a chi router")
	}
	privacyAPI := chi.NewRouter()
	privacyAPI.Route("/privacy/v1", app.Privacy)
	var registered []string
	for _, router := range []chi.Routes{routes, privacyAPI} {
		err = chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			registered = append(registered, method+" "+route)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, route := range registered {
		switch task, ok := operations[route]; {
		case !ok:
			t.Errorf("route %s is not in api/", route)
		case task != "":
			t.Errorf("route %s exists, so remove x-weir-task: %s", route, task)
		}
	}
	for operation, task := range operations {
		if task == "" && !slices.Contains(registered, operation) {
			t.Errorf("operation %s has no route", operation)
		}
	}
}
