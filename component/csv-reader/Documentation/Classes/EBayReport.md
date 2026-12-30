# EBayReport

`cs.CSVReader.EBayReport.new().read(file; {options})` reads an eBay Seller Hub
transaction report. Options are those of [Reader](Reader.md) and override the
preset (`require`: `Transaction creation date`, `Type`, `Order number`;
`null`: `--`).

It adds `value.transactions`, objects keyed by column name, with date columns as
Date and amount columns as Number, and `value.warnings`
(`{line, column, text}`) for cells it could not convert.

Limits: column names and dates in English; point decimal; identifiers stay Text.
One row is one financial event, not one order. Amounts may be in two
currencies (`Payout currency`, `Transaction currency`); do not add them blindly.
For another site language pass `require` with that site's column names; the
typed conversion will then mostly leave cells as Text.
