package main

import (
	"encoding/json"
	"testing"
)

// finish turns the types of the annotations into the answers that the server sends.
func TestFinish(t *testing.T) {
	const raw = `{
		"externalDocs": {"url": ""},
		"components": {"schemas": {"a.Thing": {"type": "object"}}},
		"paths": {"/v1/things": {"get": {"responses": {
			"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/a.Thing"}}}},
			"201": {"content": {"application/pdf": {"schema": {"type": "file"}}}},
			"204": {"description": "No content"},
			"404": {"content": {"application/pdf": {"schema": {"type": "object"}}}}
		}}}}
	}`
	const want = `{"components":{"schemas":{"Error":{"properties":{"code":{"type":"string"},"data":{},"message":{"type":"string"},"success":{"type":"boolean"}},"required":["success","message"],"type":"object"},"a.Thing":{"type":"object"}}},` +
		`"paths":{"/v1/things":{"get":{"responses":{` +
		`"200":{"content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/a.Thing"},"message":{"type":"string"},"success":{"type":"boolean"}},"required":["success","message"],"type":"object"}}}},` +
		`"201":{"content":{"application/pdf":{"schema":{"format":"binary","type":"string"}}}},` +
		`"204":{"description":"No content"},` +
		`"404":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Error"}}}}}}}},` +
		`"servers":[{"url":"/"}]}`

	out, err := finish([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("finish wrote no JSON: %v", err)
	}
	if got, _ := json.Marshal(doc); string(got) != want {
		t.Errorf("finish = %s\nwant %s", got, want)
	}
}

func TestFinish_NoRoutes(t *testing.T) {
	if _, err := finish([]byte(`{"components":{"schemas":{}},"paths":{}}`)); err == nil {
		t.Error("finish took a description without routes")
	}
}
