// Command openapi writes internal/openapi/openapi.json, which the server gives out at
// /v1/openapi.json. Run it from the root of the repository:
//
//	go run ./scripts/openapi          writes the file
//	go run ./scripts/openapi --check  fails if the file is not up to date, for CI
//
// A new public route needs a swag comment on its handler:
//
//   - @Tags: Documents, Templates, Webhooks, Batches, Exports or Files. Other tags are left out.
//   - @Router: the path as registered, with {name} for :name, and one @Param for every such name.
//   - @Success: the type of "data" only. The envelope around it is added here. For a map use
//     object{name=type}. Do not write Type{name=type}: swag 2.0.0-rc6 then mixes up the schemas.
//   - @Failure: {object} map[string]any, which becomes the Error schema.
//
// A route that is only for the own web app gets no such tag, and a row in undocumented in
// internal/server/openapi_test.go.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	// swag is run with its own module, so that it stays out of go.mod.
	swag   = "github.com/swaggo/swag/v2/cmd/swag@v2.0.0-rc6"
	public = "Documents,Templates,Webhooks,Batches,Exports,Files"
	target = "internal/openapi/openapi.json"
)

// object is a JSON object of the description.
type object = map[string]any

func main() {
	check := flag.Bool("check", false, "fail if "+target+" is not up to date")
	flag.Parse()
	if err := run(*check); err != nil {
		fmt.Fprintln(os.Stderr, "openapi:", err)
		os.Exit(1)
	}
}

func run(check bool) error {
	raw, err := generate()
	if err != nil {
		return err
	}
	spec, err := finish(raw)
	if err != nil {
		return err
	}
	if !check {
		return os.WriteFile(target, spec, 0o644)
	}
	stored, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	if !bytes.Equal(stored, spec) {
		return errors.New(target + " is not up to date: run go run ./scripts/openapi and commit the file")
	}
	return nil
}

// generate returns what swag reads from the annotations.
func generate() ([]byte, error) {
	dir, err := os.MkdirTemp("", "openapi")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	cmd := exec.Command("go", "run", swag, "init", "--v3.1", "--quiet", "--parseDependency", "--parseInternal",
		"--generalInfo", "docs.go", "--dir", "cmd/server,internal/handlers/api,internal/handlers/public",
		"--tags", public, "--outputTypes", "json", "--output", dir)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("swag: %w", err)
	}
	return os.ReadFile(filepath.Join(dir, "swagger.json"))
}

// finish adds what swag cannot say, and writes the description with sorted keys.
func finish(raw []byte) ([]byte, error) {
	var doc object
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&doc); err != nil {
		return nil, err
	}
	delete(doc, "externalDocs") // swag writes an empty one, which is not valid
	doc["servers"] = []any{object{"url": "/"}}

	components, _ := doc["components"].(object)
	schemas, _ := components["schemas"].(object)
	paths, _ := doc["paths"].(object)
	if schemas == nil || len(paths) == 0 {
		return nil, errors.New("swag has found no routes")
	}
	schemas["Error"] = envelope(object{"code": object{"type": "string"}, "data": object{}})
	for _, path := range paths {
		operations, _ := path.(object)
		for _, operation := range operations {
			fields, _ := operation.(object)
			responses, _ := fields["responses"].(object)
			for status, response := range responses {
				answer(status, response)
			}
		}
	}

	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	err := encoder.Encode(doc)
	return out.Bytes(), err
}

// answer puts the body of a response as the server sends it: see webutil.Response.
func answer(status string, response any) {
	fields, _ := response.(object)
	if fields == nil {
		return
	}
	if strings.HasPrefix(status, "4") || strings.HasPrefix(status, "5") {
		fields["content"] = object{"application/json": object{"schema": object{"$ref": "#/components/schemas/Error"}}}
		return
	}
	content, _ := fields["content"].(object)
	for mime, value := range content {
		media, _ := value.(object)
		switch schema, _ := media["schema"].(object); {
		case schema["type"] == "file": // not a type of OpenAPI 3.1
			media["schema"] = object{"type": "string", "format": "binary"}
		case mime == "application/json":
			media["schema"] = envelope(object{"data": schema})
		}
	}
}

// envelope is webutil.HTTPResponse with the given properties.
func envelope(properties object) object {
	properties["success"] = object{"type": "boolean"}
	properties["message"] = object{"type": "string"}
	return object{"type": "object", "required": []string{"success", "message"}, "properties": properties}
}
