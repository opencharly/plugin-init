// Package initkind is charly's `init` plugin KIND: the init-system vocabulary (supervisord and
// systemd service rendering, fragment assembly and config resolution), served over the method
// table. Usable COMPILED-IN (NewServer via plugins_generated.go) OR served OUT-OF-PROCESS by the
// cmd/serve shim.
//
// The `init` node's authored body is the contract's own definition (`schema.#Init`): this plugin
// imports it rather than copying it, and the `resolve` row answers both the node's resolved value
// and the de-type requests the build path sends through the same row — a service unit render and
// the init envelope.
package initkind

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/storekit"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

//go:embed schema/*.cue
var schemaFS embed.FS

// NewMeta returns the shared describe half of this plugin's CharlyServer: its kind capability
// (Class "kind", word "init", gate def `#InitInput`) and the CUE schema that defines it, imported
// from the contract.
func NewMeta() *sdk.Meta {
	return sdk.NewMeta(
		[]sdk.ProvidedCapability{{Class: "kind", Word: "init", InputDef: "#InitInput"}},
		schemaFS)
}

// server serves the rows of the `kind` role this plugin provides. sdk.Meta answers `describe`
// (the capabilities this candy declares, the CUE source that validates the word's input) and
// embeds pb.UnimplementedCharlyServer, so every row this plugin does not serve refuses loudly
// instead of panicking.
type server struct{ *sdk.Meta }

// NewServer is the plugin's CharlyServer: the one constructor a per-plugin cmd/serve passes to
// transport.Main, and the one a shared charly-lib registry names for this plugin.
func NewServer() pb.CharlyServer { return server{NewMeta()} }

// Resolve answers the `resolve` row for the `init` word. The host sends one node — its identity
// and its body — plus the call header, whose `key` is the registry key `<role>:<word>` that names
// the word this call is for. Three request bodies arrive on this row:
//
//   - an authored `init:` entity: canonicalised through spec.Init, so a key the schema does not
//     carry cannot survive;
//   - a service-unit render (`render`, spec.InitResolveRequest): the rendered unit text for one
//     service entry, which the build path asks for on the same row;
//   - the init envelope (`config`): the resolved build/label/entrypoint values.
//
// The reply is `#ResolveOutput` `{value, digest}`: the value as it travels and the sha256 content
// address of exactly those bytes.
func (server) Resolve(_ context.Context, in *pb.ResolveInput) (*pb.ResolveOutput, error) {
	word, err := servedWord(in.GetHeaderJson())
	if err != nil {
		return nil, err
	}
	var node spec.NodeInput
	if len(in.GetResolve()) > 0 {
		if err := json.Unmarshal(in.GetResolve(), &node); err != nil {
			return nil, fmt.Errorf("%s kind: decode node: %w", word, err)
		}
	}
	body, err := json.Marshal(node.Body)
	if err != nil {
		return nil, fmt.Errorf("%s kind: marshal body: %w", word, err)
	}

	var value any
	var reqIn spec.InitResolveRequest
	if err := json.Unmarshal(body, &reqIn); err == nil && (reqIn.Render != nil || reqIn.Config != nil) {
		switch {
		case reqIn.Render != nil:
			reply, rerr := renderServiceUnit(*reqIn.Render)
			if rerr != nil {
				return nil, rerr
			}
			value = reply
		case reqIn.Config != nil:
			reply, rerr := resolveInitConfig(*reqIn.Config)
			if rerr != nil {
				return nil, rerr
			}
			value = reply
		}
	} else {
		var entity spec.Init
		if len(body) > 0 && string(body) != "null" {
			if err := json.Unmarshal(body, &entity); err != nil {
				return nil, fmt.Errorf("%s kind: decode entity: %w", word, err)
			}
		}
		value = entity
	}

	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("%s kind: marshal resolved value: %w", word, err)
	}
	var carried spec.Opaque
	if err := json.Unmarshal(raw, &carried); err != nil {
		return nil, fmt.Errorf("%s kind: decode resolved value: %w", word, err)
	}
	valueBytes, err := json.Marshal(carried)
	if err != nil {
		return nil, fmt.Errorf("%s kind: marshal resolved value: %w", word, err)
	}
	digest, err := storekit.DigestOf(valueBytes)
	if err != nil {
		return nil, fmt.Errorf("%s kind: digest resolved value: %w", word, err)
	}
	out, err := json.Marshal(spec.ResolveOutput{Value: carried, Digest: spec.Digest(digest)})
	if err != nil {
		return nil, fmt.Errorf("%s kind: marshal reply: %w", word, err)
	}
	return &pb.ResolveOutput{Resolve: out}, nil
}

// servedWord reads the call's registry key from the call header (`<role>:<word>`, D-ROLE-6) and
// refuses anything that is not this plugin's kind word.
func servedWord(headerJSON []byte) (string, error) {
	var h struct {
		Key string `json:"key"`
	}
	if len(headerJSON) > 0 {
		if err := json.Unmarshal(headerJSON, &h); err != nil {
			return "", fmt.Errorf("init kind: decode call header: %w", err)
		}
	}
	role, word, ok := strings.Cut(h.Key, ":")
	if !ok || role != "kind" {
		return "", fmt.Errorf("init kind: the call's key %q is not a kind key (<role>:<word>)", h.Key)
	}
	if word != "init" {
		return "", fmt.Errorf("init kind: the call names no word this plugin serves (header key %q)", h.Key)
	}
	return word, nil
}

// CLIMain is this plugin's command mode: a KIND serves rows over the method-table service and has
// no command of its own, so it refuses loudly rather than reporting success for work it never did.
func CLIMain(args []string) int {
	fmt.Fprintf(os.Stderr, "plugin-init: no command mode (asked with %v); a kind serves the `resolve` row\n", args)
	return 2
}
