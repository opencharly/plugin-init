// Command serve is the OUT-OF-PROCESS entrypoint for the init kind plugin: a thin shim serving
// the importable CharlyServer over go-plugin gRPC (the SAME server compiles INTO charly
// in-process via plugins_generated.go).
package main

import (
	initkind "github.com/opencharly/plugin-init/candy/plugin-init"
	"github.com/opencharly/spec/transport"
)

func main() { transport.Main(initkind.NewServer(), initkind.CLIMain) }
