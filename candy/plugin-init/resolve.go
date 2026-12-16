package initkind

// resolve.go — candy/plugin-init's resolve-row render legs: how a service_template renders a
// service entry into an init system's unit, and the init envelope the build/label/entrypoint path
// consumes. The host builds the entry-derived ServiceRenderContext and hands it plus the opaque
// init body; this renders the unit. The host re-validates the returned body for egress.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"text/template"

	"github.com/opencharly/spec/spec"
)

// renderServiceUnit renders one service into a RenderedService using the chosen init system's
// templates (the service-render leg).
func renderServiceUnit(in spec.ServiceRenderInput) (spec.ServiceRenderReply, error) {
	var initDef spec.Init
	if err := json.Unmarshal(in.Init, &initDef); err != nil {
		return spec.ServiceRenderReply{}, fmt.Errorf("init render: decode init: %w", err)
	}
	if initDef.ServiceSchema == nil {
		return spec.ServiceRenderReply{}, fmt.Errorf("init render: init system has no service_schema")
	}
	schema := initDef.ServiceSchema
	ctx := in.Ctx

	if schema.ServiceTemplate == "" {
		return spec.ServiceRenderReply{}, fmt.Errorf("init system %q has no service_template for entries", initDef.ManagementTool)
	}
	text, err := renderInitTemplate("service-unit", schema.ServiceTemplate, ctx)
	if err != nil {
		return spec.ServiceRenderReply{}, fmt.Errorf("rendering unit for %s: %w", ctx.Name, err)
	}
	path, err := renderInitTemplate("service-path", schema.UnitPathTemplate, ctx)
	if err != nil {
		return spec.ServiceRenderReply{}, fmt.Errorf("rendering unit path for %s: %w", ctx.Name, err)
	}
	return spec.ServiceRenderReply{Rendered: &spec.RenderedService{
		UnitText: text,
		UnitPath: strings.TrimSpace(path),
	}}, nil
}

func resolveInitConfig(in spec.InitResolveInput) (spec.InitResolveReply, error) {
	var d spec.Init
	if err := json.Unmarshal(in.Init, &d); err != nil {
		return spec.InitResolveReply{}, fmt.Errorf("init resolve config: decode: %w", err)
	}
	return spec.InitResolveReply{Resolved: &spec.ResolvedInit{
		CandyFields:          d.CandyFields,
		CandyFiles:           d.CandyFiles,
		DependsCandy:         d.DependsCandy,
		RequiresCapability:   d.RequiresCapability,
		Extends:              d.Extends,
		Model:                d.Model,
		HeaderFile:           d.HeaderFile,
		FragmentDir:          d.FragmentDir,
		StageName:            d.StageName,
		StageHeaderCopy:      d.StageHeaderCopy,
		StageFragmentCopy:    d.StageFragmentCopy,
		AssemblyTemplate:     d.AssemblyTemplate,
		SystemEnableTemplate: d.SystemEnableTemplate,
		PostAssemblyTemplate: d.PostAssemblyTemplate,
		Entrypoint:           d.Entrypoint,
		FallbackEntrypoint:   d.FallbackEntrypoint,
		// The container-venue runtime contract must survive resolution: the label
		// leg (deploykit.render_prep → ai.opencharly.init_def) and the build render
		// read it off the RESOLVED form. Dropping these here silently reverts every
		// consumer to "not a container init" — a systemd image that then deploys
		// without systemd mode and crash-loops at 255.
		RequiresRoot:       d.RequiresRoot,
		SystemdMode:        d.SystemdMode,
		StopSignal:         d.StopSignal,
		ManagementTool:     d.ManagementTool,
		ManagementCommands: d.ManagementCommands,
		LabelKey:           d.LabelKey,
		ServiceSchema:      d.ServiceSchema,
		Raw:                in.Init,
	}}, nil
}

func renderInitTemplate(name, tmpl string, data any) (string, error) {
	if tmpl == "" {
		return "", nil
	}
	t, err := template.New(name).Funcs(serviceRenderFuncs()).Parse(tmpl)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// directive is one rendered init directive: a template ranges over these and emits
// "{{.Key}}={{.Value}}" (or the init's own spelling) per element.
type directive struct {
	Key   string
	Value string
}

// serviceRenderFuncs are the init-system template funcs (the restart/stdout policy
// mappings each init system's service_template uses).
func serviceRenderFuncs() template.FuncMap {
	return template.FuncMap{
		"join": strings.Join,
		"derefBool": func(b *bool) bool {
			if b == nil {
				return false
			}
			return *b
		},
		"systemdRestart": func(r string) string {
			switch r {
			case "on_failure":
				return "on-failure"
			case "never":
				return "no"
			}
			// always, and the unset default, are Restart=always — the contract's #Service.restart
			// vocabulary is always | on_failure | never, and init polymorphism keeps the default
			// the same across substrates.
			return "always"
		},
		"supervisordRestart": func(r string) string {
			switch r {
			case "always":
				return "true"
			case "on_failure":
				return "unexpected"
			}
			return "false"
		},
		// stdout: is the tri-state "journal" | "none" | "file:<path>". systemd has no
		// "none" - its sink for discard is "null" - so passing the vocabulary word
		// through unmapped emitted an invalid StandardOutput= that systemd rejects at
		// unit load. Masked until now because the systemd template never called this.
		// initDirectives flattens unit_options for ONE init into ordered Key/Value
		// pairs a template can range over.
		//
		// unit_options is keyed init-name -> directive -> value, and a value may be a
		// scalar OR a list: systemd repeats directives such as RuntimeDirectory= or
		// ReadWritePaths= once per element, so a list must expand to N lines rather
		// than render as one unusable Go slice literal. Templates cannot branch on a
		// dynamic type, which is why the flattening happens here.
		//
		// A template reads only its OWN init's key, so a directive meant for systemd
		// can never leak into an OpenRC script. Ordering is by directive name: unit
		// text must not reorder between builds.
		"initDirectives": func(opts map[string]map[string]any, init string) []directive {
			byName := opts[init]
			if len(byName) == 0 {
				return nil
			}
			names := make([]string, 0, len(byName))
			for k := range byName {
				names = append(names, k)
			}
			sort.Strings(names)
			out := []directive{}
			for _, n := range names {
				switch v := byName[n].(type) {
				case string:
					out = append(out, directive{Key: n, Value: v})
				case []string:
					for _, e := range v {
						out = append(out, directive{Key: n, Value: e})
					}
				case []any:
					// The YAML/JSON decode path yields []any, not []string.
					for _, e := range v {
						out = append(out, directive{Key: n, Value: fmt.Sprint(e)})
					}
				default:
					// bool/int and anything else: render its natural form rather than
					// dropping a directive the author explicitly asked for.
					out = append(out, directive{Key: n, Value: fmt.Sprint(v)})
				}
			}
			return out
		},
		"systemdStdout": func(s string) string {
			if after, ok := strings.CutPrefix(s, "file:"); ok {
				return "append:" + after
			}
			switch s {
			case "none":
				return "null"
			case "journal", "":
				return "journal"
			}
			return s
		},
		// openrcLog maps the same tri-state to OpenRC's output_log/error_log, which
		// take a PATH. "journal" has no OpenRC analogue - the default is to inherit
		// the supervisor's own descriptors - so it renders empty and the template
		// omits the directive entirely rather than inventing a sink.
		"openrcLog": func(s string) string {
			if after, ok := strings.CutPrefix(s, "file:"); ok {
				return after
			}
			if s == "none" {
				return "/dev/null"
			}
			return ""
		},
		"supervisordLog": func(s string) string {
			if after, ok := strings.CutPrefix(s, "file:"); ok {
				return after
			}
			switch s {
			case "none":
				return "/dev/null"
			case "journal", "":
				return "/dev/fd/1"
			}
			return s
		},
		"supervisordLogMaxbytes": func(s string) string {
			if strings.HasPrefix(s, "file:") {
				return "10MB"
			}
			return "0"
		},
	}
}
