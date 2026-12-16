package initkind

// schema_compose_test.go — the control the imported schema needs: with the contract's #Init
// imported there is no copy to compare field by field, so what must be proven is that the served
// schema composes with the contract and that the authored `init:` bodies it gates behave as the
// contract says.

import (
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schemacompose"
)

func composedServedSchema(t *testing.T) (cue.Value, *cue.Context) {
	t.Helper()
	ctx := cuecontext.New()
	v, err := schemacompose.ServedSchema(ctx, schemaFS, "schema")
	if err != nil {
		t.Fatalf("compose the served schema against the contract: %v", err)
	}
	return v, ctx
}

func TestServedSchemaImportsTheContract(t *testing.T) {
	schema, ctx := composedServedSchema(t)

	gate := schema.LookupPath(cue.ParsePath("#InitInput"))
	if !gate.Exists() {
		t.Fatal("the composed schema defines no #InitInput")
	}

	accept := `{model: "file_copy", candy_field: ["service"], header_file: "init"}`
	if err := gate.Unify(ctx.CompileString(accept)).Err(); err != nil {
		t.Errorf("the contract's #Init refuses a valid init body: %v", err)
	}
	refuse := `{model: "bogus_model"}`
	if err := gate.Unify(ctx.CompileString(refuse)).Err(); err == nil {
		t.Error("the contract's #Init accepts a model outside its closed vocabulary")
	}
}
