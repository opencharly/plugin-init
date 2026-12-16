package initkind

// plugin_test.go — the resolve row's framing: what the host sends on the one method-table row
// this plugin serves, and the #ResolveOutput it reads back.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

func resolveRow(t *testing.T, key string, body any) (spec.ResolveOutput, error) {
	t.Helper()
	node, err := json.Marshal(map[string]any{"identity": key, "body": body})
	if err != nil {
		t.Fatal(err)
	}
	hdr, err := json.Marshal(map[string]string{"key": key})
	if err != nil {
		t.Fatal(err)
	}
	out, rerr := server{NewMeta()}.Resolve(context.Background(), &pb.ResolveInput{Resolve: node, HeaderJson: hdr})
	if rerr != nil {
		return spec.ResolveOutput{}, rerr
	}
	var ro spec.ResolveOutput
	if err := json.Unmarshal(out.GetResolve(), &ro); err != nil {
		t.Fatalf("decode resolve output: %v", err)
	}
	return ro, nil
}

// TestResolveRowCanonicalisesTheEntity covers an authored `init:` node: the resolved value is the
// canonical spec.Init, carrying the digest of exactly the bytes it travels as.
func TestResolveRowCanonicalisesTheEntity(t *testing.T) {
	ro, err := resolveRow(t, "kind:init", map[string]any{"model": "file_copy", "candy_field": []string{"service"}})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if ro.Digest == "" {
		t.Error("the resolve reply carries no digest")
	}
	raw, err := json.Marshal(ro.Value)
	if err != nil {
		t.Fatal(err)
	}
	var got spec.Init
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode resolved value as spec.Init: %v", err)
	}
	if got.Model != "file_copy" || len(got.CandyFields) != 1 || got.CandyFields[0] != "service" {
		t.Errorf("resolved value lost the authored fields: %+v", got)
	}
}

// TestResolveRowRendersTheService covers the de-type request the build path sends on the same
// row: a service-unit render answered through #ResolveOutput.
func TestResolveRowRendersTheService(t *testing.T) {
	def := testSystemdInitDef()
	entry := &spec.Service{Exec: "/usr/bin/ollama serve", Restart: "always", Scope: "system"}
	ctx := spec.BuildServiceRenderContext("ollama", entry, spec.ServiceRenderContext{Candy: "ollama", SystemUnitDir: "/etc/systemd/system"})
	ro, err := resolveRow(t, "kind:init", spec.InitResolveRequest{Render: &spec.ServiceRenderInput{Init: def.Raw, Ctx: ctx}})
	if err != nil {
		t.Fatalf("resolve render: %v", err)
	}
	raw, err := json.Marshal(ro.Value)
	if err != nil {
		t.Fatal(err)
	}
	var reply spec.ServiceRenderReply
	if err := json.Unmarshal(raw, &reply); err != nil {
		t.Fatalf("decode render reply: %v", err)
	}
	if reply.Rendered == nil || !strings.Contains(reply.Rendered.UnitText, "ExecStart=/usr/bin/ollama serve") {
		t.Errorf("render reply lost the unit text: %+v", reply.Rendered)
	}
}

// TestResolveRowRefusesAnotherKey covers the header's registry key: a call for another word is
// never answered by this plugin.
func TestResolveRowRefusesAnotherKey(t *testing.T) {
	if _, err := resolveRow(t, "kind:distro", map[string]any{}); err == nil {
		t.Fatal("a call for another kind word was answered")
	}
	if _, err := resolveRow(t, "verb:init", map[string]any{}); err == nil {
		t.Fatal("a call for another role was answered")
	}
}
