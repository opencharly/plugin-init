package initkind

import (
	"testing"

	"github.com/opencharly/sdk/plugintest"
)

func TestTheSchemaTakesAnInitAndNothingElse(t *testing.T) {
	plugintest.Schema(t, map[string]map[string]bool{
		"#Init": {
			`{"description":"d","format":"systemd"}`: true,
			`{"description":"d","format":"supervisord","unit_dir":"/etc/supervisord.d","entrypoint":["/usr/bin/supervisord","-n"]}`: true,
			`{"description":"d"}`:                                              false,
			`{"format":"systemd"}`:                                             false,
			`{"description":"d","format":"openrc"}`:                            false,
			`{"description":"d","format":"systemd","unit_dir":"etc/systemd"}`:  false,
			`{"description":"d","format":"systemd","entrypoint":"/sbin/init"}`: false,
			`{"description":"d","format":"systemd","service_schema":{}}`:       false,
		},
	})
}
