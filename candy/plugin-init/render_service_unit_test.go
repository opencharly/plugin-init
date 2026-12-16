package initkind

// render_service_unit_test.go — the (systemd vs supervisord) service render matrix. These tests
// exercise THIS package's own renderServiceUnit + serviceRenderFuncs against test-local templates
// written to the current #ServiceRenderContext shape; the shipped template's own assertions live
// in the plugin's integration points, not here.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/opencharly/spec/spec"
)

const testSystemdServiceTemplate = `[Unit]
Description=charly: {{.Candy}} {{.Name}}
{{with .After}}After={{join . " "}}{{end}}

[Service]
ExecStart={{.Exec}}
{{range .EnvList}}Environment="{{.Key}}={{.Value}}"
{{end}}Restart={{systemdRestart .Restart}}

[Install]
WantedBy={{if eq .Scope "system"}}multi-user.target{{else}}default.target{{end}}
`

const testSystemdUnitPathTemplate = `{{- if eq .Scope "system" -}}
{{.SystemUnitDir}}/charly-{{.Candy}}-{{.Name}}.service
{{- else -}}
{{.UserUnitDir}}/charly-{{.Candy}}-{{.Name}}.service
{{- end -}}`

const testSupervisordServiceTemplate = `[program:{{.Name}}]
command={{.Exec}}
autorestart={{supervisordRestart .Restart}}
`

// withRaw sets .Raw to the fixture's own marshalled JSON — since ResolvedInit's tags match
// spec.Init, renderServiceUnit decodes .Raw back into a spec.Init with the ServiceSchema, exactly
// as production does (resolve.go's resolveInitConfig produces this same Raw shape from an
// authored spec.Init).
func withRaw(ri *spec.ResolvedInit) *spec.ResolvedInit {
	ri.Raw, _ = json.Marshal(ri)
	return ri
}

func testSystemdInitDef() *spec.ResolvedInit {
	return withRaw(&spec.ResolvedInit{
		ManagementTool: "systemctl",
		ServiceSchema: &spec.InitServiceSchema{
			ServiceTemplate:  testSystemdServiceTemplate,
			UnitPathTemplate: testSystemdUnitPathTemplate,
		},
	})
}

func testSupervisordInitDef() *spec.ResolvedInit {
	return withRaw(&spec.ResolvedInit{
		ManagementTool: "supervisorctl",
		ServiceSchema: &spec.InitServiceSchema{
			ServiceTemplate:  testSupervisordServiceTemplate,
			UnitPathTemplate: `/etc/supervisord.d/{{.Candy}}-{{.Name}}.conf`,
		},
	})
}

// renderService is the test-local front door: the SAME BuildServiceRenderContext fold +
// renderServiceUnit dispatch the resolve row performs.
func renderService(name string, entry *spec.Service, def *spec.ResolvedInit, ctx spec.ServiceRenderContext) (*spec.RenderedService, error) {
	ctx = spec.BuildServiceRenderContext(name, entry, ctx)
	reply, err := renderServiceUnit(spec.ServiceRenderInput{Init: def.Raw, Ctx: ctx})
	if err != nil {
		return nil, err
	}
	if reply.Rendered == nil {
		return &spec.RenderedService{}, nil
	}
	return reply.Rendered, nil
}

func TestRenderServiceCustomSystemd(t *testing.T) {
	entry := &spec.Service{
		Exec:    "/usr/bin/ollama serve",
		Env:     map[string]string{"OLLAMA_HOST": "0.0.0.0:11434"},
		Restart: "always",
		After:   spec.NameSet{"network.target"},
		Scope:   "system",
	}
	rendered, err := renderService("ollama", entry, testSystemdInitDef(), spec.ServiceRenderContext{
		Candy:         "ollama",
		SystemUnitDir: "/etc/systemd/system",
	})
	if err != nil {
		t.Fatalf("renderService: %v", err)
	}
	if !strings.Contains(rendered.UnitText, "ExecStart=/usr/bin/ollama serve") {
		t.Errorf("missing ExecStart; got:\n%s", rendered.UnitText)
	}
	if !strings.Contains(rendered.UnitText, `Environment="OLLAMA_HOST=0.0.0.0:11434"`) {
		t.Errorf("missing Environment entry; got:\n%s", rendered.UnitText)
	}
	if !strings.Contains(rendered.UnitText, "Restart=always") {
		t.Errorf("missing Restart=always; got:\n%s", rendered.UnitText)
	}
	if !strings.Contains(rendered.UnitText, "After=network.target") {
		t.Errorf("missing After=network.target; got:\n%s", rendered.UnitText)
	}
	if rendered.UnitPath != "/etc/systemd/system/charly-ollama-ollama.service" {
		t.Errorf("UnitPath = %q, want /etc/systemd/system/charly-ollama-ollama.service", rendered.UnitPath)
	}
}

// Init-polymorphism restart parity: an unset restart: must render the SAME
// restart behavior on systemd as supervisord's autorestart=true default —
// a service that self-heals in a pod must not stay dead in a VM.
func TestRenderServiceSystemdRestartParity(t *testing.T) {
	cases := []struct {
		name    string
		restart string
		want    string
	}{
		{"unset defaults to always", "", "Restart=always"},
		{"always", "always", "Restart=always"},
		{"on_failure", "on_failure", "Restart=on-failure"},
		{"never", "never", "Restart=no"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := &spec.Service{
				Exec:    "/usr/bin/svc",
				Restart: tc.restart,
				Scope:   "system",
			}
			rendered, err := renderService("svc", entry, testSystemdInitDef(), spec.ServiceRenderContext{
				Candy:         "c",
				SystemUnitDir: "/etc/systemd/system",
			})
			if err != nil {
				t.Fatalf("renderService: %v", err)
			}
			if !strings.Contains(rendered.UnitText, tc.want) {
				t.Errorf("restart %q: missing %s; got:\n%s", tc.restart, tc.want, rendered.UnitText)
			}
		})
	}
}

// The home-relative exec and env values resolve to the passed Home token (what the compiler
// passes for host/vm targets), so InstallPlan.ResolveHome can substitute the real destination
// home at emit — not the build host's home.
func TestRenderServiceHomePortabilityToken(t *testing.T) {
	entry := &spec.Service{
		Exec:  "python3 $HOME/.local/bin/selkies-capture-server",
		Env:   map[string]string{"SELKIES_DATA": "$HOME/.config/selkies"},
		Scope: "user",
	}
	rendered, err := renderService("selkies", entry, testSystemdInitDef(), spec.ServiceRenderContext{
		Candy:       "selkies",
		Home:        spec.HomeToken,
		UserUnitDir: spec.HomeToken + "/.config/systemd/user",
	})
	if err != nil {
		t.Fatalf("renderService: %v", err)
	}
	if !strings.Contains(rendered.UnitText, "ExecStart=python3 {{.Home}}/.local/bin/selkies-capture-server") {
		t.Errorf("$HOME not translated to the home token; got:\n%s", rendered.UnitText)
	}
	if !strings.Contains(rendered.UnitText, `Environment="SELKIES_DATA={{.Home}}/.config/selkies"`) {
		t.Errorf("$HOME in env not resolved to the home token; got:\n%s", rendered.UnitText)
	}
	// The user-scope unit path is also home-relative → carries the token.
	if !strings.Contains(rendered.UnitPath, "{{.Home}}/.config/systemd/user/") {
		t.Errorf("user-scope UnitPath should carry the home token; got %q", rendered.UnitPath)
	}

	// Emit-time resolution: a ServiceCustomStep carrying that text resolves to
	// the real guest home, not the operator's.
	plan := &spec.InstallPlan{Steps: []spec.InstallStep{
		&spec.ServiceCustomStep{Name: "charly-selkies-selkies", UnitText: rendered.UnitText, UnitPath: rendered.UnitPath, TargetScope: spec.ScopeUser},
	}}
	spec.ResolveHome(plan, "/home/cachy")
	cs := plan.Steps[0].(*spec.ServiceCustomStep)
	if !strings.Contains(cs.UnitText, "ExecStart=python3 /home/cachy/.local/bin/selkies-capture-server") {
		t.Errorf("ResolveHome did not substitute the unit ExecStart; got:\n%s", cs.UnitText)
	}
	if !strings.Contains(cs.UnitPath, "/home/cachy/.config/systemd/user/") {
		t.Errorf("ResolveHome did not substitute the unit path; got %q", cs.UnitPath)
	}
	if strings.Contains(cs.UnitText, "{{.Home}}") {
		t.Errorf("home token survived ResolveHome:\n%s", cs.UnitText)
	}
}

func TestRenderServiceCustomSupervisord(t *testing.T) {
	entry := &spec.Service{
		Exec:    "/usr/bin/ollama serve",
		Restart: "always",
	}
	rendered, err := renderService("ollama", entry, testSupervisordInitDef(), spec.ServiceRenderContext{Candy: "ollama"})
	if err != nil {
		t.Fatalf("renderService: %v", err)
	}
	if !strings.Contains(rendered.UnitText, "[program:ollama]") {
		t.Errorf("missing [program:ollama]; got:\n%s", rendered.UnitText)
	}
	if !strings.Contains(rendered.UnitText, "command=/usr/bin/ollama serve") {
		t.Errorf("missing command=; got:\n%s", rendered.UnitText)
	}
	if !strings.Contains(rendered.UnitText, "autorestart=true") {
		t.Errorf("autorestart mapping wrong; got:\n%s", rendered.UnitText)
	}
}

func TestRenderServiceUserScope(t *testing.T) {
	entry := &spec.Service{
		Exec:  "/bin/true",
		Scope: "user",
	}
	rendered, err := renderService("x", entry, testSystemdInitDef(), spec.ServiceRenderContext{
		Candy:       "x",
		UserUnitDir: "/home/user/.config/systemd/user",
	})
	if err != nil {
		t.Fatalf("renderService: %v", err)
	}
	if !strings.Contains(rendered.UnitText, "WantedBy=default.target") {
		t.Errorf("user-scope unit should WantedBy=default.target; got:\n%s", rendered.UnitText)
	}
	want := "/home/user/.config/systemd/user/charly-x-x.service"
	if rendered.UnitPath != want {
		t.Errorf("UnitPath = %q, want %q", rendered.UnitPath, want)
	}
}
