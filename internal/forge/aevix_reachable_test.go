package forge

import (
	"encoding/json"
	"testing"
)

func TestCheckedReachabilityPreservesTransitiveAndDeferredCalls(t *testing.T) {
	b := []byte(evJSON)
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	var nodes []aevNode
	if err := json.Unmarshal(b, &nodes); err != nil {
		t.Fatal(err)
	}
	live, err := reachableAevixDeclarations(raw, nodes, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(live) != 3 || !live["function:start"] || !live["function:next"] || !live["function:cleanup"] || live["function:unused"] {
		t.Fatalf("unexpected reachability: %v", live)
	}
	nodes[3].Name = json.RawMessage("\"next\"")
	if _, err := reachableAevixDeclarations(raw, nodes, true); err == nil {
		t.Fatal("duplicate declaration must not get pruned")
	}
}

const evJSON = `[
    {"type":"FuncDecl","name":"start","body":[{"type":"Match","default_body":[{"type":"Call","callee":"next"}]}]},
    {"type":"FuncDecl","name":"next","body":[{"type":"Defer","call":{"type":"Call","callee":"cleanup"}}]},
    {"type":"FuncDecl","name":"cleanup","body":[{"type":"Call","callee":"start"}]},
    {"type":"FuncDecl","name":"unused","body":[{"type":"Call","callee":"unused"}]},
    {"type":"Print","args":[{"type":"Add","left":{"type":"Number","value":2},"right":{"type":"Call","callee":"start"}}]}
]`
