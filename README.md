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
| `csv-reader --version` | `{"protocol":1,"version":"0.1.0"}` |
| `csv-reader read --input FILE [options]` | one line of JSON |

Exit status: 2 arguments, 3 I/O, 4 malformed input, 5 header not found,
6 too large; errors are `{"protocol":1,"error":{…}}` on stderr.

MIT licensed, as the template.
