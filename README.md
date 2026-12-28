# Block-Print Inventory & Repeat Planner

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), a catalogue of free, open-source tools for micro and small businesses in India and the Philippines. Catalogue id MSME-419.

## What it does

- **Catalogue of blocks and screens.** Each one has a code, kind, measured size and a note. Codes are matched ignoring case, spaces and punctuation, so `R-12` and `r 12` cannot both be catalogued.
- **Movement log.** Append-only: placed, taken out by someone, seen during a count, missing, found, or void (cancels an earlier entry, with a reason). Where a block is now is **derived by replaying the log in the order things happened** (event time, then entry number), not the order they were typed in. Locations typed two ways ("rack 1" and "Rack 1") are filed under the spelling already in use, and the user is told.
- **Attention list.** Blocks that are missing, have no movement on record, or have been out longer than the owner's limit.
- **Repeat planner.** Cloth width in cm, inches or mm, plus margin each side, length in metres, a repeat and a layout (straight, half-drop or half-brick), started from the selvedge or centred. It gives strikes per block over the whole length (full and part separately), where each column starts, the half-drop or half-brick offsets, and every part-strike in mm and as a percentage of the block. A drawing of the first three repeats is included. The plan prints.
- **Colour sequence check.** A design lists its passes (block plus role) in printing order, and colourways give a colour per pass (empty means not printed). The check flags any block that is uncatalogued, missing, unrecorded, out with someone, or whose measured size differs from the repeat by more than the owner's tolerance. It states how far the error grows if strikes are butted against each other, and notes a block that would match if turned 90°. Design ids are matched the same way as block codes: a new design whose id matches an existing one is refused, and an existing design is changed only with Edit.
- **Metres printed.** An append-only production log per design and colourway, in whole centimetres. A correction is a new entry that supersedes an earlier one in full (zero metres withdraws it). Totals are replayed from the log, optionally for a date range.
- **CSV export** of the catalogue with current places, the movement log and the production log. Voided and corrected entries are included and marked, and cells are defused against spreadsheet formulas.

## Who it's for

Hand block printers (Bagru, Sanganer and elsewhere), screen-printing units and textile designers who keep hundreds of blocks or screens and plan repeats by hand.

## The named rules it implements

The catalogue entry names GI (Sanganeri/Bagru), GST and OEKO-TEX on inks. **This tool implements none of them.** It makes no GI, tax or chemical-compliance claim.

| Rule | What this tool does with it | Source (checked) |
|---|---|---|
| GI application No. 147, Sanganeri Hand Block Printing (registered, valid up to 01-12-2028); GI application No. 183, Bagru Hand Block Print (registered, valid up to 09-08-2029) (Geographical Indications of Goods (Registration and Protection) Act, 1999) | Mentioned on the docs page only. No check of who may use either name. See the sibling tool MSME-076 GI Textile Authenticity QR Passport. | IP India GI public search records https://search.ipindia.gov.in/GIRPublicSearch/Application/Details/147 and https://search.ipindia.gov.in/GIRPublicSearch/Application/Details/183 (both read 29 Dec 2026) |
| GST | Not implemented. No rate is printed. | none needed |
| OEKO-TEX / restricted substances in inks | Not implemented. Colours are names only. See MSME-612 Dye & Chemical RSL / ZDHC MRSL Compliance Register. | none needed |

The tool's own working figures are the days a block may be out before it is flagged (7 to start) and the size tolerance (0.5 mm to start). Both are settings, labelled as the owner's own and not as any standard.

## Install and run

Requires Go 1.25 or later. Standard library only.

```sh
go build
./block-print-inventory-repeat-planner -addr 127.0.0.1:8080 -data ./block-print-inventory-repeat-planner-data.json
```

Open the printed address. Tests: `gofmt -l . && go vet ./... && go test ./...`.

**Data:** one JSON file at `-data`, written atomically, with mode 0600, so only the user account running the tool (and an administrator of the machine) can read it. An empty or cut-off file is refused at start rather than opened as a new register. The tool makes no outbound network connection. Several windows of one browser on one machine share the data. Other devices do not, and nothing syncs.

## Scope and accuracy

- **Exact arithmetic.** All lengths are integers in hundredths of a millimetre. Repeats and block sizes are typed to one decimal of a mm, which keeps the half-drop offset exact. Inch widths must be in steps of 0.05 in, so the conversion is exact. Metres are whole centimetres. No binary floats are used for any quantity.
- **Typed numbers.** A comma is accepted only as a well-formed thousands separator (1,000,000 or 10,00,000). Inputs like `1,5` or `150,5` are refused with a message, never read as 15 or 1505.
- **Strike counts.** These are computed arithmetically and tested against a strike-by-strike enumeration over many widths, repeats, lengths, layouts and alignments, which must also cover the cloth exactly.
- **"Part-strike"** means a strike in which part of the block falls off the printable width or past the end of the length. The tool counts it as a strike, because the block is still lifted and pressed.
- **The block check knows only the log.** A block taken without an entry still reads as in place. It cannot see damage or worn carving.
- **The drift figure** assumes each strike is placed against the last. Registering to chalk lines or table stops behaves differently.
- **Not done:** costing, table scheduling, ink or dye stock, GI eligibility, tax.
- **No sample data ships.** The only worked example is on the docs page and is marked as made up.

MIT licensed.
