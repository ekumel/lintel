package clipboard

import (
	"encoding/json"
	"testing"
)

func TestIPCRequestRoundTrip(t *testing.T) {
	raw, err := json.Marshal(Request{ID: 7, Method: "clipboard.list", Params: json.RawMessage(`{"limit":5}`)})
	if err != nil {
		t.Fatal(err)
	}
	var got Request
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != 7 || got.Method != "clipboard.list" || string(got.Params) != `{"limit":5}` {
		t.Fatalf("round trip = %+v", got)
	}
}

func TestIPCListResultKeepsSchemaVersion(t *testing.T) {
	raw, err := json.Marshal(listResult{SchemaVersion: APIVersion, Entries: []Meta{{ID: 1, Kind: KindText, Preview: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["schemaVersion"] != float64(APIVersion) {
		t.Fatalf("schemaVersion = %v", got["schemaVersion"])
	}
}
