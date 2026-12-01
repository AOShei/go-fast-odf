# go-fast-odf

Extracts OpenDocument files into the shared [go-fast-core](https://github.com/AOShei/go-fast-core) document model. Standard library only.

```go
import "github.com/AOShei/go-fast-odf" // package gofastodf

doc, err := gofastodf.ExtractFile(ctx, "report.odt", nil)
if err != nil { ... }
fmt.Println(doc.Markdown())
```

**Status: main is on go-fast-core v0.2.0 (schema 0.3), for v0.5.0; the last release is v0.4.6 (2026-11-30, on go-fast-core v0.1.31).** Text documents (`.odt`, with the template `.ott`, master documents `.odm` and `.otm`, and web pages `.oth`), spreadsheets (`.ods`, `.ots`), presentations (`.odp`, `.otp`), drawings (`.odg`, `.otg`), and the flat XML variants (`.fodt`, `.fods`, `.fodp`, `.fodg`) are read. Password-protected packages are decrypted (AES-CBC with PBKDF2; ODF 1.4's AES-GCM with Argon2id; Blowfish CFB of ODF 1.0 and 1.1). Charts, formulas, images and databases as documents in their own right, and the OpenOffice.org 1 formats, give `ErrUnsupported`.

**Speed and memory.** Against the Python and Rust tools in use, on files from Common Crawl, see [`bench/`](bench/README.md). Go's garbage collector can be given more memory for less work with `GOGC` in the environment (or `debug.SetGCPercent` in a program); the library and its command keep Go's default, 100. Each file read from disk as a pipeline does (wall time, peak memory):

| Files | `GOGC` | One worker | 24 workers |
|---|---|---|---|
| 2,457 ODT (197 MB) | 100 (default) | 1.70 s, 39 MB | 0.26 s, 177 MB |
| | 200 | 1.63 s, 40 MB | 0.23 s, 273 MB |
| | 400 | 1.56 s, 91 MB | 0.20 s, 473 MB |
| 1,265 ODS (87 MB) | 100 (default) | 4.94 s, 242 MB | 0.87 s, 438 MB |
| | 200 | 4.79 s, 239 MB | 0.80 s, 569 MB |
| | 400 | 4.68 s, 466 MB | 0.77 s, 871 MB |
| 61 ODP (61 MB) | 100 (default) | 0.22 s, 25 MB | 0.04 s, 95 MB |
| | 200 | 0.19 s, 34 MB | 0.04 s, 157 MB |
| | 400 | 0.20 s, 50 MB | 0.04 s, 135 MB |

## API

- `Extract(ctx, r io.ReaderAt, size, opts)`, `ExtractFile(ctx, path, opts)`, `ExtractBytes(ctx, data, opts)`.
- `Extractor{MaxArchiveMembers, MaxCells}` implements `gofastcore.Extractor`; its zero value is ready and safe for concurrent use. `Formats()` is `odt ods odp odg fodt fods fodp fodg`.

The format is decided from the file (a package's `mimetype` member or manifest root entry, a flat file's `office:mimetype`, or the body element of the content), never from the file name. A flat file is reported as `fodt`, `fods`, `fodp` or `fodg` with the flat-XML media type, whatever kind its `office:mimetype` names.

## Command

`go install github.com/AOShei/go-fast-odf/cmd/gofastodf@latest`

```
gofastodf [flags] file-or-directory...
  -format json|markdown|text   -parts 2-5   -images meta|data|none   -password P
  -spans  -cells  -furniture  -stored[=kinds]  -part-markers  -children  -exclude-display[=reasons]
  -max-cells N  -max-decoded-bytes N  -max-text-bytes N  -o file  -quiet  -version
```

A directory stands for the files in it and below it whose names end in `.odt`, `.ott`, `.odm`, `.ods`, `.ots`, `.odp`, `.otp`, `.odg`, `.otg`, `.fodt`, `.fods`, `.fodp` or `.fodg` (in any case), LibreOffice's `.~lock.` files left out; other files in it are not read, `.otm` and `.oth` among them. A file named on the command line is read whatever its name. With one input the JSON is indented; with several, each document is one line.

Documents go to standard output; warnings of severity error go to standard error; the exit status is 1 if any input could not be read, 2 for a usage error. `-password` is also tried on embedded documents. `-version` prints the module version the command was built from.

The command reads embedded documents: an object whose media type is one of the OpenDocument formats this library reads (`application/vnd.oasis.opendocument.text`, `-spreadsheet`, `-presentation`, `-graphics`, their templates, master and web variants and flat forms) is extracted with this library, as deep as core's `Limits.MaxDepth` (default 4) allows. Anything else (an OLE object, for one) is listed in `Children` with `child.unsupported` and not read.

The render flags are the series' shared ones (go-fast-core's README, "Commands") and affect Markdown and text only; JSON always has everything:

| Flag | Meaning |
|---|---|
| `-furniture` | include running headers and footers |
| `-stored[=kinds]` | in Markdown and text, include stored data (data the file keeps but shows nowhere): all of it, or with =kinds only those kinds (such as field_code, document_variable, defined_name). Alone, `=true` or `=all` mean every kind; `=false` or `=` none; kinds are separated by `,` or `+`; an unknown kind is an error listing the kinds (exit status 2) |
| `-part-markers` | put a line before each part saying which part it is |
| `-children` (default true) | include embedded documents, each after a line naming it (`[child 1: Object 1]`); `-children=false` leaves them out |
| `-exclude-display[=reasons]` | leave out what the file declares not displayed: all of it (`-exclude-display`, `=true`, `=all`), or only those reasons (`=hidden`, `=no_ink`, `=hidden,no_ink`; comma or `+`); `=false` or `=` is off; any other value, `unknown` included, is an error |

## How a text document maps

One part of kind `body`, numbered 1, and, when the document stores values it never shows, a last part of kind `stored`.

| Source | Block |
|---|---|
| `text:h` | `heading`; level from `text:outline-level`, else the paragraph style's `style:default-outline-level`, else 1. Levels above 6 are 6 with `Attrs["level"]` and `structure.heading_level_clamped`. `Marker` is the heading's `text:number` if the file gives one, else the number the outline style computes |
| `text:p` | `paragraph`; white space collapsed as ODF asks (§6.1.2): runs of spaces, tabs and line ends are one space; `text:s`, `text:tab`, `text:line-break` give spaces, a tab and `\n`. A paragraph whose style, or the nearest style it inherits from (`style:parent-style-name`) whose name declares a kind, is named as go-fast-core's `KindOfStyle` reads for every library is that kind, as go-fast-ooxml and go-fast-msbin give it: `Title` a `heading` of level 1 with `Attrs["style"]` `title`, `Subtitle` a `heading` of level 2 with `subtitle`, `Quotations`, `Quote`, `Intense Quote`, `Block Text` a `quote`, `Preformatted Text`, `Source Code`, `Plain Text` and the others a `code` block. A heading style on a `text:p` declares nothing (ODF writes a heading as `text:h`; LibreOffice writes a paragraph of a heading style as `text:p` only once its outline level is taken away), and a list item, a heading, a header or footer and a slide's title keep their own kind |
| `text:list` / `text:list-item` | `list_item`, `Level` the nesting depth, `Marker` computed from the list style (`1`, `a`, `A`, `i`, `I`, prefix, suffix, display levels, start values, `continue-numbering`, `continue-list`); a bullet's character; `Ordered` for numbers. Further paragraphs of an item are `list_item` without a marker; `text:list-header` has none |
| `text:numbered-paragraph` | `list_item` at `text:level` |
| `table:table` | `table`; `Attrs["name"]` the table name (for a table directly in a frame with no name of its own, the frame's `draw:name`); header rows from `table:table-header-rows` (and, for a table directly in a frame that declares none, its first row when `table:use-first-row-styles="true"`: see "How a presentation maps"); spanned cells top-left with `Merges`; repeated rows and columns written out, trailing empty ones dropped; cell paragraphs joined with `\n`, nested tables as tab-separated lines; with `Options.Spans`, a cell that holds a link says where it links to (its first link) in `Table.Cells`, as a sheet's cell does |
| `text:section` | its content |
| `draw:frame` | text boxes, and a table directly in the frame (`table:table`, as Impress and Draw write tables), as blocks after the paragraph that anchors them; a picture as an `image` block (alt text from `svg:desc`, else `svg:title`; ID the member name; MIME from the manifest; pixel size for PNG, JPEG and GIF), and the text written on it (`text:p`, `text:list` in `draw:image`) as blocks after it, with the frame's display reasons, also when `Options.Images` asks for no pictures; shapes' text as blocks. A picture inside a drawing's link (`draw:a` around the frame, or a group of frames; on a slide as in a text) or inside a text link (`text:a` around the frame in a paragraph) has `Image.Href`, the link's address as a link span over text has it, whether or not `Options.Spans` asks for spans (it is the image's own field, not a span); it counts against the text budget. go-fast-html gives a picture inside an `a` the same way. The areas of an image map are not this (see `draw:image-map`) |
| `loext:qrcode`, `loext:signatureline` in a frame | `note` of type `attribute` after the frame's picture, `Attrs["attribute"]` the attribute it comes from: for a QR code the text it encodes (`office:string-value`); for a signature line the suggested signer's name, title and e-mail address and the instructions to the signer (`loext:suggested-signer-name`, `loext:suggested-signer-title`, `loext:suggested-signer-email`, `loext:signing-instructions`), one note each. As every attribute note, no display reason; given whatever `Options.Images` says |
| `draw:image-map` in a frame | for each area (`draw:area-rectangle`, `-circle`, `-polygon`), its title and description (`svg:title`, LibreOffice's alternative text of the area, which HTML calls `alt`; `svg:desc`) as `note` blocks of type `attribute` after the frame's picture, `Attrs["attribute"]` `svg:title` or `svg:desc`, as go-fast-html gives an area's `alt` (a description that repeats the title is given once). No display reason; given whatever `Options.Images` says. An area's address is an ordinary hyperlink, not an external reference: with `Options.Spans` each of the area's notes carries it as a link span over its whole text, as go-fast-html gives the notes of an `area`; an area with no title or description (or with `draw:nohref`) has no note or no link, and its address is not given. An address that runs a macro, and the area's event handlers, are active content |
| `text:note` | `footnote` with the citation as `Marker`, footnotes and endnotes alike after the block they stand in (a paragraph, a heading, a list item), in the order they stand there, and after the table for one in a table cell (core's rules 8 and 9) |
| `office:annotation` | `note`, type `comment`, with `author` and `date` |
| `text:tracked-changes` | the body is the text with every change accepted; each deletion is a `note` of type `deletion` where `text:change` marks it (or at the end if nothing marks it) |
| `text:drop-down` | its value in the text; the values offered as a `note` of type `choices`, `field` its name |
| `text:conditional-text` | its current value in the text; condition and both values as a `note` of type `field` with `stored=field_code` (stored data, no display reason; rendered only with `-stored` or `-stored=field_code`) |
| fields (`text:date`, `text:page-number`, `text:author-name`, variables, ...) | their displayed value, in the text |
| an empty paragraph (not a heading) in LibreOffice's "Horizontal Line" style (`Horizontal_20_Line`) or a style inheriting from it, wherever paragraphs are read | `thematic_break`, `Origin` `native` (ODF has no rule element; this style is how LibreOffice writes an HTML `<hr>`). In list items, frames, text boxes, shapes and slides it stands in place; in a header or footer it goes with that header's or footer's blocks; in a footnote or endnote, whose paragraphs become one block's text, it follows that block. In a table cell it gives nothing: the cell's paragraphs become the cell's text, which cannot hold a break, so the empty paragraph is left out. Nor in a comment, a speaker note or a tracked deletion: those are not the document's text, and a break there would split the text where the author did not. Breaks are emitted only where the file declares one: an empty paragraph with only a bottom border is a border and gives no block; paragraphs with text and literal `* * *` stay paragraphs |
| `text:ruby` | base text, then the annotation in brackets |
| `text:script` | not text: its code is a `code` block of the stored part, `stored=macro`, `language` its `script:language`, as go-fast-html stores a script, and counts in `input.active_content` (`1 script (read as text into the stored part)`); a script in another file (`xlink:href`) counts there as a linked script, and, outside the package, in `input.external_reference` (`a script`) |
| indexes (tables of contents, ...) | their body as paragraphs; their templates are not text |
| index marks in point form (`text:alphabetical-index-mark`, `text:toc-mark`, `text:user-index-mark`) | the entry they add (`text:string-value`, after an alphabetical entry's keys, each with a colon: `Fruit: Apple`) as a `note` of type `field` after the paragraph, `field` the element's name, `stored=field_code`, as go-fast-ooxml and go-fast-rtf give Word's `XE` and `TC` fields. A mark in range form marks text the paragraph shows and gives nothing more |
| master page headers and footers (`styles.xml`) | `header` / `footer` blocks, first and last; each distinct one once. A table in a header or footer is one `header` or `footer` block, its rows as lines of tab-separated cells (core's rule for authors 6, as go-fast-ooxml and go-fast-msbin give one) |
| `text:user-field-decls` | the `stored` part: `name: value` paragraphs, `Attrs["stored"]="document_variable"`, `field` the name |

`meta.xml`: `dc:title`, `dc:subject`, `meta:keyword` (one entry each), `dc:language`, `meta:creation-date`, `dc:date`, `meta:generator`. `Authors` is `meta:initial-creator`, or `dc:creator` when there is no initial creator; a different `dc:creator` is `Extra["last_modified_by"]`. Also in `Extra`: `description`, `revision` (editing cycles), `editing_duration`, `print_date`, `printed_by`, `template`. Dates without a zone are read as UTC. Each user-defined property (`meta:user-defined`) is a paragraph of the stored part with its value as text, its name in `Attrs["name"]` and `stored` `custom_property`, as every go-fast library gives a property the author or a program defined (go-fast-core v0.2.0); before v0.5.0 it was `Extra["custom:<name>"]`. The program that wrote the file is `Application` only.

`Loc.Anchor` is the paragraph's `xml:id` (for headings also `text:id`), else the name of the bookmark that starts it (`text:bookmark` or `text:bookmark-start` before any of its text, such as the `__RefHeading__` bookmarks a table of contents makes), as go-fast-rtf and go-fast-msbin anchor a paragraph. With `Options.Spans`, spans carry bold, italic, underline, strike, superscript and subscript set by a span's own text style, and link targets of `text:a`.

## How a spreadsheet maps

One part of kind `sheet` per `table:table`, `Name` the sheet name, `Display` `hidden` when its table style says `table:display="false"`.

- **Cells** are read with the text reader (spans, display reasons, links, comments). Repeated rows and columns are counted, not stored, while empty; repeated cells with content are written out, bounded by `MaxCells` and the text budget. Coordinates are capped at 65,536 columns and 16 million rows. While a sheet is read its cells are held at about 48 bytes each before its tables are made, and that is counted against what is left of `MaxTextBytes`, so a sheet holds at most about 5 million cells at the default limit (a few bytes of repeated cells cannot fill memory).
- **Used regions** are tables, `Origin` `inferred`, `Loc.Range` in A1 notation (`A1:C3`): rows with cells that follow one another (or that a merged cell spans) form a band, and within a band touching columns with cells form a region. A region whose rectangle is more than four times its cells (plus 1,024) is written as one table per run of cells in a row, with `table.region_split`.
- **Header rows** come only from what the file declares, never from formatting. Rows in `table:table-header-rows` (print titles, repeated on each printed page) are a region's `HeaderRows` when they are its first rows (title rows above the region are empty). A region that is exactly a `table:database-range` containing a header (`table:contains-header` is true unless set to `false`) has `HeaderRows: 1` at least and `Origin` `native`.
- **Text** is what the cell displays (its paragraphs joined with `\n`); a cell with a value and no paragraph shows the value. **Dates and times stored as values are written in ISO 8601** (`2026-03-04`, `14:30:00` from `PT14H30M00S`), whatever the display, as core asks.
- **Merged cells** (`number-columns-spanned`, `number-rows-spanned`) are `Merges`; overlapping merges after the first are dropped.
- With `Options.Cells`, `Table.Cells` has each cell's formula (`table:formula` as written, never evaluated), and its type and stored value where the text does not show the value (`number`, `date`, `bool`). With `Options.Spans`, a cell's link is its `href`.
- **Display**: collapsed or filtered rows and columns are `DisplayCells` regions with `hidden`; a cell's style is read for `text:display="none"` and for `loext:opacity` of 0.
- **Comments** (`office:annotation` in a cell) are `note` blocks of type `comment` with `Loc.Range` the cell; so are the notes a cell's text holds (a footnote, a field's code), each of its kind.
- **Validation lists** (`cell-content-is-in-list`) are `note` blocks of type `choices`, `Loc.Range` the bounding range of the cells that use the validation, `field` its name. A list of values gives one per line; a list taken from cells gives `=` and the reference as the file writes it.
- **Drawings anchored to a cell** (a `draw:frame` or shape that is a child of `table:table-cell`, as ODF anchors one to a cell: a text box, a picture, a chart) are blocks of their own at that cell, `Loc.Range` the cell, and not part of its text, as go-fast-ooxml gives a drawing anchored to a cell. A chart's table is not cells of the sheet.
- **Order**, as go-fast-ooxml orders a sheet's blocks: they follow the cells they stand at, row by row and, in a row, from left to right: a table at its first cell, a comment at its cell, a list at the first cell it is for, a drawing at the cell it is anchored to. At one cell a table comes first, then notes, then drawings. A note or list on a cell of a table follows that table directly instead (core's rules 8 and 9), the table's notes in the order of their cells and, at one cell, comments before lists; `Loc.Range` stays the note's own cell.
- **Named ranges, named expressions and database ranges** (workbook-wide and sheet-local, the latter as `Sheet!name`) go to the `stored` part as `name: address` paragraphs with `stored=defined_name`; database ranges also have `Attrs["kind"]="database_range"`.
- Shapes on a sheet that are anchored to the page, not a cell (`table:shapes`), give their text and pictures after everything else.

## How a presentation maps

One part of kind `slide` per `draw:page`. `Name` is the text of the title frame (`presentation:class="title"`), else the page's `draw:name`. `Display` `hidden` when the page's drawing-page style says `presentation:visibility="hidden"`.

- Frames, shapes and groups are put in reading order: the title first, then from top to bottom (`svg:y`) and, at one height, left to right (`svg:x`); a line, connector or measure, which has no `svg:x` and `svg:y`, stands at its start point (`svg:x1`, `svg:y1`); an item with no position keeps the place of the one before it.
- **Tables** on a slide or a drawing's page are a `table:table` directly in a `draw:frame`, as Impress and Draw write them: a `table` block at the frame's place in the reading order, read as a text document's table, `Attrs["name"]` the table's own name or else the frame's `draw:name`, header rows from `table:table-header-rows`, or, where the table declares none and says its first row takes the header styles of its template (`table:use-first-row-styles="true"`, as Impress writes a table whose first row is a header), one header row, as go-fast-ooxml makes PowerPoint's `a:tblPr firstRow` one header row (a table of one row has that row as its header row: header rows may be every row, where the file declares them so, as core allows); a table in a text document's body or in a text box has only the header rows it declares; hidden when the frame is not displayed (`draw:display="none"` or a hidden layer), as go-fast-ooxml gives a table on a PowerPoint slide. The picture LibreOffice keeps beside it (`Pictures/TablePreviewN.svm`) is a drawing of the table for programs that cannot read it, and is not given, even for a table with no text (which gives no block). The same holds for a table in a frame of a text document or spreadsheet.
- The title's paragraphs are `heading` level 1. Footer, date-time and page-number placeholders are `footer` blocks, header placeholders `header` blocks. Other text is paragraphs and list items as in a text document.
- **Master-page text.** The shapes of a slide's master page (`draw:master-page-name` → `style:master-page` in styles.xml) that are not placeholders (no `presentation:class`, not `presentation:placeholder="true"`) are given on every slide that uses the master and shows its objects, before its notes, in reading order, as go-fast-ooxml gives a layout's and master's own text. A slide whose drawing-page style (or a parent of it) declares `presentation:background-objects-visible="false"` does not show them and gets none. A hidden slide's copy is hidden with the slide. The text of a master is on every slide that uses it, so a long master and many slides can ask for much more than the file holds: each copy is charged to the text budget, at most 2^20 blocks are repeated in this way over a presentation, and each slide past that says so with `limit.exceeded`, the first with the number of slides left without their copy. What a bound leaves out of a master's own content is said on each slide that shows it, in the one warning that slide gives for that bound; an embedded document or picture it leaves out is said once, on the document. Their text is `header` if the shape starts in the upper half of the master's page layout (`fo:page-height`; 15.75 cm when none is given), `footer` if in the lower; pictures and tables keep their kinds. The master's placeholders (title, outline, header, footer, date-time, page-number) and its notes master are not content. Masters no slide uses are not read.
- **Speaker notes** (`presentation:notes`) are one `note` block of type `speaker` at the end of the slide.
- **Comments on a slide or a drawing's page** (`officeooo:annotation`, as LibreOffice writes them, or `office:annotation`) are `note` blocks of type `comment` with their author and date, after the speaker notes. Such a comment is placed at a point of the page, on no shape, so it follows the page's content (core's rule 9).

## How a drawing maps

A drawing (`office:drawing`, written by LibreOffice Draw) holds the same `draw:page` elements as a presentation and is read the same way, with these differences:

- One part of kind `page` per `draw:page`; `Name` is the page's `draw:name` (LibreOffice names them `page1`, `page2`, ... unless renamed).
- Shapes have no placeholder classes, so there is no title heading and no header or footer placeholder: every shape's text is paragraphs and list items, in the reading order above (top to bottom, then left to right; a connector at its start point; the shapes of a group in the group's place).
- The master page's own shapes are given on each page that uses it, as for slides, `header` or `footer` by the half of the master's page layout they start in (29.7 cm, LibreOffice's A4 page, when the layout gives no height).
- A shape on a layer with `draw:display="none"` is `hidden`, as on slides. A layer shown only on screen or only in print (`screen`, `printer`) says nothing about whether its shapes can be seen, and its shapes are given with no display reason.
- 3D scenes (`dr3d:scene`) have no text and give nothing.

## Flat files

A flat file is one XML document (`office:document`) holding metadata, styles, master pages and body. It is read like a package whose streams are that document. Pictures held in it (`office:binary-data`) are decoded (up to 64 MiB of base64 each, charged to `MaxDecodedBytes`; a larger one is `limit.exceeded`); their `Image.ID` is `inline-` and the first 16 hex digits of the SHA-256 of their bytes, so equal pictures have equal IDs; their MIME type and size come from decoding PNG, JPEG and GIF headers.

## What the file declares

Everything is extracted. `Display` (go-fast-core schema 0.2) on a block, span, table region or part records only what the file itself states about display; a block with no `Display` says nothing about whether a reader can see it. Following the file's own style inheritance to find a property counts as reading it.

`hidden` is set for:

- `text:display="none"` on a text, paragraph or table-cell style, directly or inherited through `style:parent-style-name`
- `text:display="none"` on a field
- a section with `text:display="none"`
- `text:hidden-paragraph`, `text:hidden-text` and sections with `text:display="condition"` that the file records as hidden (`text:is-hidden="true"`)
- table rows and columns with `table:visibility` `collapse` or `filter`
- a sheet whose table style has `table:display="false"`, LibreOffice's cached copies of linked sheets included
- a slide whose drawing-page style has `presentation:visibility="hidden"`
- a frame or shape with `draw:display="none"`, or on a layer with `draw:display="none"`; this includes a form control placed by a `draw:control` with `draw:display="none"` or on such a layer, whose paragraph (and choices note) is `hidden`
- a header or footer switched off with `style:display="false"`

`no_ink` is set for:

- `loext:opacity` of 0 on a definite `fo:color` (LibreOffice writes `loext:opacity="0%"` beside the automatic font colour in its default styles; there it describes no colour and is not read as no ink)

Not reported: a condition that would have to be evaluated (`text:display="condition"` without `text:is-hidden`; conditions are never evaluated), and `draw:display="printer"`.

**Where a passage is hidden,** its span covers the white space the document loses with it, so that taking the span out of the text gives the text shown: in "Visible <hidden>secret</hidden> end." the span is "secret ", as the two spaces around it are one once it is not shown (go-fast-core v0.1.26). In a note, comment or cell, whose paragraphs are joined one a line (by go-fast-core's `blocktext.Lines`), a paragraph hidden whole goes with the line break that sets it apart; a table there is lines of tab-separated cells (go-fast-core's `Lines.AddTable`; a line feed or tab inside a cell is a space), and a collapsed row goes with its line break, a collapsed column with its tab.

Colour, size, position and overlap are not judged: text colour is not compared with any background, font sizes and text scale are not read for display, and shapes over text are not looked at. Characters are kept as written, zero-width and bidirectional controls and tag characters included. Data OpenDocument files keep and never show (metadata, user field declarations, named ranges and expressions, database ranges, conditional-text conditions and their other value, formula strings, comments, tracked deletions, form values) is extracted as data with no reason; the `stored` part, and blocks marked `stored` elsewhere (conditional-text field codes), are left out by renderers unless `RenderOptions.Stored`, or `RenderOptions.StoredKinds` names their kind.

## Warnings

Shared codes raised: `part.failed` (once per part, naming each stream that failed), `part.no_text` (info: the part has neither text nor pictures, and nothing is missing), `text.tracked_changes`, `structure.heading_level_clamped`, `child.failed` (an embedded file could not be taken out of the package; it is listed in `Children` unread), `input.repaired`, `input.ambiguous`, `input.active_content` (severity info; one warning for the document, worded by core's `ActiveContentMessage`, each kind with its number: macro modules (each module of a Basic library in the package, each file of scripts in another language under `Scripts/`, each `ooo:module` of a flat file's `office:scripts`; an `office:scripts` whose libraries hold no module, as LibreOffice writes in every flat file, is none), event handlers (each `script:event-listener` or `presentation:event-listener`, of the document, a paragraph, a shape, a frame, an image map area), links that run a macro or script (`vnd.sun.star.script:`, `macro:`, `javascript:`), fields that run a macro (`text:execute-macro`), applets, scripts (`text:script`, whose code is read into the stored part) and linked scripts, DDE connections (each `text:dde-connection-decl`, a section's `text:dde-source`, a sheet's `table:dde-link` or `office:dde-source`: a link that asks another program for data, as a `DDE` field is in the Word libraries, and not an outside reference; the data last received stays the text): `2 event handlers, 1 macro module; none of it is run`), `input.external_reference` (nothing is fetched; severity warning, as every go-fast library raises it; one warning for the document, worded by core's `ExternalReferenceMessage`: the number of references, and the kinds found, named as go-fast-html names the same things: linked pictures (`draw:image`), linked objects (`draw:object`, `draw:object-ole`), plug-ins (`draw:plugin`), frames (`draw:floating-frame`), linked sections (`text:section-source`), linked tables (`table:table-source`), scripts in another file (`text:script`'s `xlink:href`), form targets (where a form sends its data, `form:form`'s `xlink:href`, as go-fast-html counts a form's `action`), data sources (the database a form reads, `form:connection-resource`), and an address to reload from (`meta:auto-reload` with an address, which go-fast-html words the same as `<meta http-equiv=refresh>` with an address). Each kind is named once, singular when there is one: `3 references to files or addresses outside the document (linked pictures, an address to reload from); nothing was fetched`), `limit.exceeded` (the text and decode budgets worded by core's `TextLimitMessage` and `DecodeLimitMessage`; what the XML scanner's bounds cut over every stream read, worded by core's `CutMessage`, in one warning on the document).

A shared code is raised once for the document, or once for a part, with a count, as go-fast-core says; `limit.exceeded` is raised once for each bound reached.

Codes for the events below are shared by every go-fast library (go-fast-core v0.1.2); before v0.2.0 this library raised them as `odf.unread_content`, `odf.region_split`, `odf.formula_no_value`, `odf.part_damaged` and `odf.control_characters_removed`. This library has no codes of its own. The Go names it kept for the old codes (`WarnUnreadContent`, `WarnRegionSplit`, `WarnFormulaNoValue`, `WarnPartDamaged`, `WarnControlCharsRemoved`, deprecated with the shared values since v0.2.0, and `WarnPropertyTruncated`, no longer raised since v0.1.2) are removed in v0.5.0: use go-fast-core's constants (`gofastcore.WarnInputUnreadContent` and the others).

| Code | What happened |
|---|---|
| `input.unread_content` (shared) | The document holds content this version does not read: an embedded formula or chart it could not read, an embedded object whose directory has no `content.xml`, a document held whole in a flat file, an equation in an OLE object (`Equation Native`), plug-ins and floating frames. One warning for the document, every kind in it, worded by core's `UnreadContentMessage` as every go-fast library words it: each kind with its number, the most numerous first (`2 embedded objects, 1 floating frame, 1 plug-in`) |
| `table.region_split` (shared) | An area of a sheet with thinly spread cells was written as one table per run of cells in a row (info) |
| `table.formula_no_value` (shared) | Cells of a sheet hold formulas with no stored result (no value attribute, no text), so they show nothing; one warning per sheet with the count (info). The formulas stay in `Table.Cells` |
| `input.stream_damaged` (shared) | Supporting streams (manifest, styles, metadata) could not be read to their end; what was read is used. One warning naming each. More styles or manifest entries than are read is `limit.exceeded` |
| `text.control_characters_removed` (shared) | Control characters with no meaning as text were removed, from the text or from the document properties; one warning for the document with the count, and each count where both lose some (info) |
| `input.decrypted` (shared) | The package was decrypted, with `Metadata.Encrypted` set; the message names the cipher and key derivation, and that the password given opened it (info) |

## Errors

`ErrMalformed` (not a zip archive, no `content.xml`, archive too damaged), `ErrUnsupported` (not OpenDocument, including a package whose media type is not OpenDocument's and whose `content.xml` has no OpenDocument body; a kind not read, as listed under "Not read"; an encryption this version does not decrypt), `ErrPasswordRequired` (encrypted, no password), `ErrWrongPassword` (the checksum or authentication tag does not match the password given), `ErrLimitExceeded` (also: the manifest asks for more key-derivation work than the caps below), `ErrNoPartsSelected`.

## Encryption

With `Options.Password`, an encrypted package is decrypted:

- AES-CBC (256, 192 or 128-bit) with a PBKDF2 key, from a SHA-1 or SHA-256 start key, checked by `SHA1/1K` or `sha256-1k` checksum: what ODF 1.2 and 1.3 packages hold, and what LibreOffice writes by default.
- The `encrypted-package` member of ODF 1.4, which holds the whole package: AES-GCM with an Argon2id key (LibreOffice's experimental `loext:` parameter names and ODF 1.4's `manifest:` ones). Argon2id and BLAKE2b are in `internal/argon2`, written from RFC 9106 and RFC 7693.
- Blowfish CFB (ODF 1.0 and 1.1, OpenOffice.org 1 and 2) with a PBKDF2 key from a SHA-1 start key, in `internal/blowfish`. Its tables, the hexadecimal digits of pi, are computed with `math/big` on first use, not typed in; the tests check them and Schneier's test vectors.

A decrypted document has `Metadata.Encrypted` set and the info warning `input.decrypted`, which names the cipher and key derivation. An algorithm, key derivation or checksum other than these gives `ErrUnsupported`. Without a password an encrypted file is `ErrPasswordRequired`; a password is never guessed. The password is passed to embedded documents as core says; objects inside an encrypted package are decrypted with it. `Metadata.Encrypted` is set on a decrypted document.

The manifest sets the cost of a key, so it is capped: PBKDF2 at 10 million iterations for a member and 30 million for a package; Argon2id at 256 MiB of memory, 64 passes, 64 lanes, and memory times passes at 1 GiB for a key (2 GiB for a package). Inflated bytes of decrypted members count against `MaxDecodedBytes` like any others. An encrypted member that the archive also compresses (writers store them) may inflate to no more than the size of the package before it is decrypted; past that the package is damaged (`ErrMalformed`). ODF 1.4's inner package, decrypted and inflated, may be no larger than `MaxInputBytes` (counted as it is inflated; `ErrLimitExceeded` past it), and its members share the outer package's key-derivation caps.

## Limits

Every limit of `gofastcore.Options.Limits` applies. `MaxDecodedBytes` (default 2 GiB) is charged per byte read from the archive and shared with embedded documents. `MaxTextBytes` (default 256 MiB) is charged for every block (`BlockCost` plus its text and marker), every table cell (`CellCost` plus its text) and link targets; a paragraph stops growing when it would exceed what is left, so `text:s` with a huge count cannot expand past the budget. `Extractor.MaxCells` (default 20 million) bounds table cells; repetition attributes are capped at 2^20 rows or cells each (a sheet's rows at 2^24, so that every row keeps its address), tables of a text document at 16,384 columns, and sheets at 65,536 columns and 2^24 rows. The XML scanner refuses a document type declaration with an internal subset (where entities would be declared) and skips one that declares nothing, as files of around 2005 open their manifest and formulas with; it never fetches an external DTD, and it bounds nesting depth and token size. A cut archive is read through the members' own headers (`input.repaired`).

Fixed bounds that can leave content out say so with `limit.exceeded` (severity error), once per bound on the part concerned (on the document for content validations, styles and the manifest; a part not selected by `Options.Parts` is not read and says nothing), with what and how much was left out: table cells past those columns and rows; repetitions of a text table's row past 2^20; a cell's stored value and formula past 64 KiB; a formula's text and StarMath source past 64 KiB; a chart's table past 16,384 rows, 1,024 columns or 64 KiB in a cell; embedded documents past 4,096; form controls past 16,384, a list's options and a drop-down field's values past 4,096; content validations past 16,384; names and labels that reach the output past 4 KiB, cut where a character starts (note citations, list and heading numbers, axis titles, chart classes, anchors, authors and dates of comments and deletions, names of sheets, slides, tables, charts, fields, controls, named ranges and validations, embedded documents' member names, manifest media types, the language, generator and author names and property names of the metadata), counted only where what holds them is given; addresses past 8 KiB (links, linked pictures, the metadata's template); metadata values past 64 KiB, keywords and user-defined properties past 256 (on the document); pictures held in a flat file in more than 64 MiB of base64; spaces past 65,536 asked for by one `text:s`; a list that continues one whose identifier or style name was not remembered (past 16,384 of each; its numbering restarts); styles past 65,536; manifest entries past 131,072. A picture whose bytes `MaxDecodedBytes` cannot hold is said the same way. No other code is used for these cuts: `odf.property_truncated` is no longer raised, and `odf.unread_content` no longer covers large pictures.

## Corpus test

`TestCorpus` runs every odt, ods, odp, odg and flat file of the public corpus (`GOFAST_CORPUS`, else `../.testdata/corpus`; skipped when absent) under `dev/` and `heldout/`, each with a 10 s limit, 32 MiB of text and 512 MiB of decompression, and logs a tally per set (files, results and errors by kind, blocks and files by display reason, warnings by code). It fails on a panic, a Validate failure or a timeout. With `-v` it also lists each display reason in `dev/` files with an excerpt. Held-out files are counted, never shown.

## Fuzzing

```
go test -run '^$' -fuzz '^FuzzContent$' -fuzztime=20s .
```

Targets: `FuzzExtract` (whole files), `FuzzContent`, `FuzzSheet`, `FuzzSlides`, `FuzzDrawing`, `FuzzStyles`, `FuzzMeta`, `FuzzManifest`, `FuzzFlat`, and in `internal/odpkg` `FuzzEncryptionData` (a manifest's `manifest:encryption-data` and the encrypted member's bytes, with the key-derivation caps lowered so each input is cheap). The input of a stream target (all but `FuzzExtract` and `FuzzEncryptionData`) is the inside of a stream's root element (the target writes the root and its namespace declarations), and the packages it builds store their members uncompressed. Both matter: the fuzzing engine minimises each input that finds new coverage at a cost that grows with the square of its length, and with whole streams of 1–2 KB in compressed packages a worker spent nearly all its time minimising. `TestMutations` runs a seeded set of mutations of every target of the root package under plain `go test`.

## Embedded objects and form controls

In every kind of document, `draw:object` and `draw:object-ole` in a frame are read like this:

- **Formulas** (a sub-document `Object N/` whose `content.xml` is MathML, or `math:math` held in the element in a flat file) become a `formula` block, `Attrs["notation"]="plain"`. The text is **converted from the MathML**: tokens as written, `a^b`, `a_b`, `(a)/(b)`, `sqrt(x)`, `root(x, n)`, fences as `( , )`, matrix rows separated by `;`. LibreOffice's StarMath source, from `<annotation encoding="StarMath 5.0">`, is kept in `Attrs["starmath"]`, and is the text when the MathML gives none.
- **Charts** (a sub-document with `chart:chart`) give a `caption` block with the chart's title, then a `table` block of the data the chart keeps in its own table (header rows as `HeaderRows`), with `Attrs`: `role=chart`, `chart` the chart class (`bar`, `line`, ...), `x_axis` and `y_axis` the axis titles, `name` the frame's name.
- When a formula or chart became blocks, the frame's replacement picture (`ObjectReplacements/Object N`) is not given: it is a drawing of the same thing. So for a table in the frame (see "How a presentation maps").
- **Other sub-documents** (a text document, spreadsheet, presentation or drawing embedded in another) are packed as a package of their own (members stored, `mimetype` first, the media type from the manifest or else from its body element) and handed to `Options.ExtractChild`; **OLE objects** (`draw:object-ole`, a member such as `Object 4` that is a compound file; in a flat file, the compound file in the object's `office:binary-data`, named by its frame) are unwrapped with go-fast-core's `oleobject`, as every go-fast library unwraps them: the file the object packager wrapped (`\x01Ole10Native`), with the name it was given; an Office Open XML file (`Package`) or what the embedding program wrote (`CONTENTS`), named as the member and with no media type (their bytes say what they are); a Word, Excel or PowerPoint document stored as the object's streams, as the member is, named with the format's extension (`Object 1.xls`) and its media type; another program's compound document as it is (`application/x-ole-storage`). An equation (`Equation Native`, Equation Editor or MathType) is counted in `input.unread_content` (`1 equation`), and an object linked to a file outside in `input.external_reference`; neither is handed on. A member that is not a compound file, or whose file is an empty stream (an Excel object can have an empty `contents` beside its `Workbook`), is handed on whole with the manifest's media type, as before. The frame's replacement picture is given. Each appears in `Document.Children`, extracted or listed. The decompression budget is settled with the shared budget before and after each. Linked objects (an address outside the package) are counted in `input.external_reference` and not fetched.
- **Form controls** (`office:forms`, placed by `draw:control`) give a paragraph where they stand: label and value as `label: value` (a check box's value is `checked`), `Attrs["field"]` the control's name and `Attrs["control"]` its kind; a list box or combo box also gives a `choices` note of its options. Controls that no `draw:control` places go to the `stored` part with `stored=form_field`. Form values are data: the values of hidden controls, password fields and unplaced controls are extracted with no display reason. A placed control is `hidden` when its `draw:control` declares `draw:display="none"` or stands on a layer with `draw:display="none"`; that is the only switch ODF 1.3 gives a placed control (`form:printable` concerns printing only and is not read; the graphic style of a control has no display property).

## Not read

Charts (`.odc`), formulas (`.odf`), images (`.odi`) and databases (`.odb`) as documents in their own right (`ErrUnsupported`); documents held whole inside a flat file's `draw:object` (`input.unread_content`); change-tracked insertions are not marked in the text. The OpenOffice.org 1 formats (`.sxw`, `.sxc`, `.sxi`, `.sxd`, `.sxm`, `.sxg` and the templates `.stw`, `.stc`, `.sti`, `.std`) are refused (`ErrUnsupported`).

## Provenance

XML is read with go-fast-core's `xmlscan`, strings are cleaned with its `clean`, and display reasons are placed with its `hidden`; this library's copies of them, from go-fast-ooxml (same author and licence), were merged into go-fast-core (see `NOTICE`). Paragraph text is built by go-fast-core's `blocktext`. Zip recovery is go-fast-core's `ziprecover`.
