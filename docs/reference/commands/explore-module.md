# muxt explore-module

Lists every package in the module with a generated routes file: its generation flags, the muxt commands to run against it, and the external URLs its templates reference.

```bash
muxt explore-module --format=json
```

The JSON is a [`Module`](../json-output.md#module): `schema`, `muxt_version`, `path`, `dir` and `packages`. Each package has:

| Key | Contents |
|---|---|
| `path` | Import path of the package |
| `dir` | Absolute directory of the package |
| `generated_by` | Version recorded in the generated file's header |
| `config` | `routes_function`, `receiver_interface`, `receiver`, `template_route_paths_type`, each an [identifier](../json-output.md#positions-and-identifiers), and the booleans `output_htmx`, `output_datastar`, `logger`, `path_prefix`, `middleware` |
| `commands` | Ready-to-run `list_routes`, `calls`, `callers`, `check`, `generate` command lines; `generate` is `muxt -C DIR generate` for a package a `muxt.json` entry configures, and otherwise carries the flags recorded in the generated file's header |
| `external_assets` | `url` and the `position` of the URL, from its first byte to the byte after it, for each URL in a `.gohtml` file |

`explore-module` loads no types. It finds each declaration by parsing the generated files and, for the receiver, the Go files of its package, so the identifier's `position` is where that parse found the name. A receiver whose `--use-receiver-type-package` is outside the module, a paths type a `muxt.json` hub declares, and a name no file declares have no `position`.

A package with several route sets has one row per set, each with the `path` and `dir` of the package and its own `config`, in the order of the generated files' names. The rows come from generated files, so a set not yet generated has none.

A `muxt.json` entry that breaks a rule fails the command, as it fails `generate`. Optional keys are absent when empty or false. Text output shows the same, minus the identifiers' positions, the `package` of all but the receiver, the `logger`, `path_prefix` and `middleware` booleans, the end of each external asset, and `dir` of the module.

This is the output of `muxt generate --use-receiver-type=Server --output-routes-func-with-logger-param` and then `muxt explore-module --format=json` in a module of one package, by a muxt built with `go build -buildvcs=false`, so both versions are `(devel)`, and with the directory shortened to `/home/me/m`:

```json
{
	"schema": 0,
	"muxt_version": "(devel)",
	"path": "example.com/m",
	"dir": "/home/me/m",
	"packages": [
		{
			"path": "example.com/m",
			"dir": "/home/me/m",
			"generated_by": "(devel)",
			"config": {
				"routes_function": {
					"name": "TemplateRoutes",
					"package": "example.com/m",
					"position": {
						"file": "/home/me/m/template_routes.go",
						"line": 23,
						"column": 6,
						"offset": 316
					}
				},
				"receiver_interface": {
					"name": "RoutesReceiver",
					"package": "example.com/m",
					"position": {
						"file": "/home/me/m/template_routes.go",
						"line": 19,
						"column": 6,
						"offset": 266
					}
				},
				"receiver": {
					"name": "Server",
					"package": "example.com/m",
					"position": {
						"file": "/home/me/m/server.go",
						"line": 13,
						"column": 6,
						"offset": 172
					}
				},
				"template_route_paths_type": {
					"name": "TemplateRoutePaths",
					"package": "example.com/m",
					"position": {
						"file": "/home/me/m/template_routes.go",
						"line": 153,
						"column": 6,
						"offset": 4531
					}
				},
				"logger": true
			},
			"commands": {
				"list_routes": "muxt -C /home/me/m",
				"calls": "muxt -C /home/me/m list-template-calls",
				"callers": "muxt -C /home/me/m list-template-callers",
				"check": "muxt -C /home/me/m check",
				"generate": "muxt -C /home/me/m generate --use-receiver-type=Server --output-routes-func-with-logger-param"
			},
			"external_assets": [
				{
					"url": "https://cdn.example.com/x.js",
					"position": {
						"file": "/home/me/m/templates.gohtml",
						"line": 1,
						"column": 42,
						"offset": 41,
						"end_line": 1,
						"end_column": 70,
						"end_offset": 69
					}
				}
			]
		}
	]
}
```

[reference_route_paths_explore_module.txt](../../../cmd/muxt/testdata/reference_route_paths_explore_module.txt) pins the `path`, the absolute `file` and the position of a receiver and a routes function; [reference_route_paths_explore_module_hub.txt](../../../cmd/muxt/testdata/reference_route_paths_explore_module_hub.txt) pins the hub paths type with no `position`.

```bash
muxt explore-module --format=json | jq -r '.packages[].commands.calls' | sh
```
