# Reader

`cs.CSVReader.Reader.new({target})` reads delimited text with the bundled
`csv-reader` executable. `target` may be omitted.

| Function | Result `value` |
| --- | --- |
| `readFile(file; {options})` | `headers`, `keys`, `rows`, `lines`, `preamble`, `headerLine`, `delimiter`, `encoding`, `raggedLines` |
| `readText(text; {options})` | the same, through a temporary file |
| `toObjects(value)` | a Collection of objects, one per row |
| `version()` | `{"protocol":1,"version":"21.0.1"}` |

Every read returns `{ok, value}` or `{ok:false, error:{code, message, line}}`.

| Option | Meaning | Default |
| --- | --- | --- |
| `delimiter` | `auto`, `comma`, `semicolon`, `tab`, `pipe` or one ASCII character | `auto` |
| `encoding` | `utf-8` or `windows-1252`; a BOM (UTF-8, UTF-16) wins | `utf-8` |
| `require` | Collection of column names that identify the header row | first non-blank line |
| `skipLines` | physical lines to discard first | 0 |
| `null` | a cell equal to this text becomes Null | none |
| `noHeader` | every record is data | False |
| `keepRagged` | accept uneven rows: pad short ones, keep long ones, list them in `raggedLines` | False |
| `lenient` | treat misplaced quotes as ordinary characters | False |
| `maxBytes` | input size limit | 67108864 |

## Parsing rules

RFC 4180, with these choices:

* Line breaks inside quoted fields are kept byte for byte.
* CRLF, LF and lone CR all end a record. Spaces belong to the field.
* Blank lines are skipped, except in a one column table.
* Errors: `unterminated_quote`, `bare_quote`, `text_after_quote`,
  `field_count`, `header_not_found`, `invalid_encoding`, `resource_limit`, `io`.
* `lenient` never excuses an unterminated quote.
* With `require`, lines above the header are free form and end up in `preamble`.

Calls are synchronous with the 30 second process timeout.
`keys` are the headers made unique (`name`, `name_2`, `column_3`), which is
what `toObjects` uses as property names.
