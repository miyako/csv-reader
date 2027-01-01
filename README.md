# csv-reader

A 4D component that reads CSV files properly (RFC 4180): delimiters, quotes and
line breaks inside cells, plus a preset for eBay transaction reports.
Built from [miyako/4d-component-template](https://github.com/miyako/4d-component-template):
4D classes over a small bundled Go executable (standard library only).

```4d
// Any CSV
var $result : Object
$result:=cs.CSVReader.Reader.new().readFile(File("/DATA/customers.csv"))
If ($result.ok)
  $rows:=cs.CSVReader.Reader.new().toObjects($result.value)
Else
  ALERT($result.error.code+" line "+String($result.error.line)+": "+$result.error.message)
End if

// eBay transaction report: notes above the header skipped, "--" is Null,
// dates and amounts typed
$result:=cs.CSVReader.EBayReport.new().read(File("/DATA/ebay.csv"))
If ($result.ok)
  $sales:=$result.value.transactions.query("Type = :1"; "Order")
End if
```

Options and parsing rules: [Reader](component/csv-reader/Documentation/Classes/Reader.md),
[EBayReport](component/csv-reader/Documentation/Classes/EBayReport.md).

## Why not `Split string`

A quoted cell may contain the delimiter, `""`, or a line break, so neither the
line nor the delimiter split is safe. The parser walks the file once, character
by character, and only ends a record on a line break outside quotes.

## Status

| Checked | Not yet checked |
| --- | --- |
| Go unit and fuzz tests | Compiling or running any 4D code |
| CLI contract vectors (Linux build) | macOS and Windows builds of the executable |
| eBay-layout public samples (US, UK) against Python's `csv` | A real eBay export |

## Build

To try it in 4D right away, put a native executable where the classes look for it
(macOS shown; on Windows use `Resources/bin/Windows/csv-reader.exe`):

```sh
(cd cli && go build -o ../component/csv-reader/Resources/bin/macOS/csv-reader .)
```

The release pipeline:

```sh
python3 scripts/build_cli.py --target macos-arm64   # or macos-x64, windows-x64
(cd cli && go test ./...)
python3 scripts/accept_local.py --root . --repository OWNER/csv-reader --tool4d /path/to/tool4d
```

The template's own test suite expects an uninitialized checkout, so some of its
release tests error here (`cli-starters` is removed by initialization).

## CLI contract

| Invocation | stdout |
| --- | --- |
| `csv-reader --version` | `{"protocol":1,"version":"21.0.0"}` |
| `csv-reader read --input FILE [options]` | one line of JSON |

Exit status: 2 arguments, 3 I/O, 4 malformed input, 5 header not found,
6 too large; errors are `{"protocol":1,"error":{…}}` on stderr.

MIT licensed, as the template.

## Install with 4D Dependency Manager

Component versions and release tags are prefix-free SemVer: `0.1.0`, not
`v0.1.0`. The ZIP released from this repository is `csv-reader.zip`; its
`csv-reader.4dbase` loads in compiled mode and bundles the signed CLI under
`Resources/bin/`.

```json
{
  "dependencies": {
    "csv-reader": {"github": "miyako/csv-reader", "tag": "0.1.0"}
  }
}
```

This is the ordinary component versioning convention. It does not imply
Follow 4D compatibility: [Follow 4D version](https://blog.4d.com/follow-4d-version-a-smarter-way-to-manage-your-dependencies/)
tags are host-version-aligned, such as LTS `20.2.3` or R release `20R3.2`, and
are a separate deliberate choice that this pipeline does not implement.

## Release credentials and workflows

The three release workflows follow `workflow-contract.json` and are validated
by `scripts/workflow_contract.py` (install its pinned parser with
`pip install -r tooling/requirements-workflow.txt`): **CI** is nonpublishing,
combined **Build** on main bumps, synchronizes, validates and publishes, and the
**Windows signing canary** remains a nonpublishing enrollment probe.

Apple notarization secrets follow the
[user-owned credential setup guide](AGENTS.md#user-owned-credential-setup-and-reuse);
the helper is `scripts/set-release-secrets.sh`. Windows x64 signing uses the
central `miyako/4d-windows-signing` service through
`.github/workflows/build.yml` and the `windows-signing.yml` canary; both are
enabled for version `0.1.0` in `release-policy.json`.


## Component package layout and releases

The authoritative component version is stored in the root `Info.plist` and is
synchronized with `package.json`, `template.json`, CLI metadata, documentation
and host contracts. Release archives contain `<repository>.4dbase/Contents/`
with `Contents/Info.plist` and the component resources under `Contents/`.

For tool4d 20.8 host acceptance only, `scripts/test_4d.py` stages a temporary
exact-byte runtime view with the archived `.4DZ`, `Resources`, and `Libraries`
adjacent to one another. This view is test-only and is never substituted for the
strict `Contents/`-based release ZIP.

Run **Build** on `main` with the optional semantic `mode` input (patch is the
default). One dispatch bumps and synchronizes the plist and other version
surfaces, commits the prepared source, validates that exact commit, and uses
the bumped version as the prefix-free tag. The former standalone version-bump
workflow is no longer used. Existing tags, releases and signing policy entries
are not rewritten.
