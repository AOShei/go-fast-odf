# Changelog

All notable changes to go-fast-odf are recorded here, in the style of
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Unreleased

- **Deriving a key stops once the context's deadline has passed, and Argon2id stops before it has allocated all its memory.** Argon2id allocated its memory, up to 256 MiB, in one piece before it first looked at the context, so a context done before or during that allocation was not seen until all of it was allocated (and cleared, when the runtime reused memory): it now allocates it a mebibyte (1,024 blocks) at a time, looking at the context before each. PBKDF2 and Argon2id also stop with `context.DeadlineExceeded` once the context's deadline has passed, not only once the context's `Err` says so, which waits for the deadline's timer to run, and a busy machine can put that off. Such an error while the key of an encrypted `meta.xml` or `styles.xml` is derived is the error `Extract` returns, as it is for `content.xml`: the document was given, with that stream said to be damaged (`input.stream_damaged`). `TestKeyDerivationHonoursContext` failed once on GitHub's macOS runner under `-race` (argon2id stopped 509.7 ms after a 50 ms deadline, against its 500 ms limit); which of the two waits it was could not be told from that run, and each is now bounded.
  - `TestStopsBeforeAllocating` (with a context done after 0, 1 and 3 looks, no more than one mebibyte allocated past them; on the main branch 64 MiB), `TestStopsAtDeadline`, `TestPBKDF2StopsAtDeadline` and `TestDeadlineDuringKeyDerivation` (a context past its deadline whose `Err` is still nil); each fails on the main branch.
  - Over the shared corpus's OpenDocument files (192 dev, 68 held-out) and the 6 encrypted fixtures (with their password), JSON, JSON with `-cells -spans -images data -furniture`, and text, against the main branch, 0 files missing: every file byte for byte the same, exit statuses and messages too (the held-out files by hash).
  - Cost: none measured. Argon2id of 64 MiB, 3 passes, 4 lanes, one thread, six interleaved runs of each: 146 to 156 ms against 149 to 154 ms on the main branch.

- **The bytes of a picture that cannot be read are said.** With `Options.Images` `data`, a picture whose member is damaged, is not in the package, is not opened by the password given or is encrypted in a way this version does not decrypt is now named in `input.stream_damaged`, with why, each member once, the first 16 named (`the bytes of 2 pictures could not be read, and are not given: Pictures/missing.png (not in the package), Pictures/corrupt.png (damaged)`); one whose encrypted member asks for more key-derivation work than the caps allow is `limit.exceeded` (`pictures were not read: decrypting their members asks for more key-derivation work than the caps on it allow (11 pictures)`). Each picture was given without its bytes with nothing said.
- **A date of the metadata that is not a date that can be read is kept as written**, in `Metadata.Extra` under the element's name (`Extra["creation-date"]` for `meta:creation-date`, `Extra["date"]` for `dc:date`), its field left empty, and said in `input.repaired` at severity info, as the series keeps such a date (Andrew's decision of 2026-12-11); it was dropped. `input.repaired` is at severity warning when it also says something else.
- **A user-defined property with no value, or with no name, is kept** in the stored part, `custom_property`: one with no value has its name as its text, as go-fast-ooxml gives such a property, and one with no name has an empty `Attrs["name"]`. Each was dropped. One with neither holds nothing to give, and is not given.
- **A `styles.xml` whose elements are nested too deep counts them once.** It is read twice, its styles with the scanner's `FlattenDeep` and its master pages with `DeepNames`, and each reading counted the same elements in the scanner's `limit.exceeded` ("193 elements nested too deep read as part of their ancestor, 193 elements nested too deep read without their end tags matched to their start tags"); they are counted once, as the reading of the master pages, which holds their text, reads them.
- **A slide is named by the whole text of its title**: the title frame's paragraphs joined with a space and its white space collapsed, as go-fast-ooxml names a slide; it was named by the title's first paragraph.
- **A file whose media type names one kind of document and whose body is another is read as its body says, with `input.ambiguous`** (`the file's media type says odg (application/vnd.oasis.opendocument.graphics), but its body is office:presentation; it is read as its body says (odp)`), `Source.Format` and `Source.MIME` those of the body. It was `ErrMalformed`. A body of a kind this version does not read is `ErrUnsupported`.
- The README's status line says that the main branch is on go-fast-core v0.7.2; it said v0.6.4, the pin of v0.12.0.
  - `TestUnreadPictureBytes`, `TestEncryptedPictureBytes`, `TestMetaKeptAsWritten`, `TestDeepStylesCountedOnce`, `TestSlideNameWholeTitle`, each failing on the main branch; `TestDrawingVariants` now wants a drawing that holds a presentation read as a presentation, with `input.ambiguous`, where it wanted an error. `internal/odpkg` has `SetPackageIterationsForTest`, for tests.
  - Over the shared corpus's OpenDocument files (192 dev, 68 held-out) and the 6 encrypted fixtures (with their password), JSON, JSON with `-cells -spans -images data -furniture`, and text, against the main branch, 0 files missing: 11 development files change in JSON, in JSON with `-cells` the same 11, and none in text. In each, the user-defined properties with no value, 4 a file (OpenOffice.org's default "Info 1" to "Info 4", in one file in Portuguese), are now given as `custom_property` paragraphs of the stored part; nothing else changes. Of the held-out files, compared by hash and not opened, 7 change in JSON, the same number with `-cells`, and 1 in text.

- **A list with no list style takes the one its paragraphs' style names** (`style:list-style-name`), as ODF 1.3 part 3, section 5.3.2 says and LibreOffice numbers it: a `text:list` with no `text:style-name`, in no list that has one, whose item's paragraph has the style "Numbering 1" (whose list style is "Numbering 123") is numbered `1.`, `2.`; it was given `•`. **An item of a list with no list style at all has no `Marker`**: it was given `•`, which the file does not give. It is still a `list_item`, `Ordered` false.
- **A table cell whose style declares `text:display="none"` is hidden in a text document's table and a slide's table**, as the README said and as a sheet's cell is (the cell a `DisplayCells` region `hidden`); it was not. The cell's style is its own `table:style-name`, else its row's, else its column's `table:default-cell-style-name`, as in a sheet; so is `no_ink` from it.
- **What the cells of a table's rows past a cut hold besides their text (comments, footnotes, drawings) is not given**: the document is cut off at the row that passes `MaxCells` or the text budget, as its `limit.exceeded` says. It was given after the rows kept, in a text document and on a slide.
  - `TestListStyleFromParagraph`, `TestTableCellStyleDisplay` (text and slide), `TestTableCutDropsRowNotes` (text and slide), each failing on the main branch. `TestThematicBreaksOutsideBody`, `TestTextOnPicture` and `TestPresentation`, whose lists have no list style, now want no marker where they wanted `•`.
  - Over the shared corpus's OpenDocument files (192 dev, 68 held-out) and the 6 encrypted fixtures (with their password), JSON, JSON with `-cells -spans -images data -furniture`, and text, against the main branch, 0 files missing: every development file byte for byte the same, exit statuses and messages too; 1 held-out file changes, in all three (compared by hash, not opened).

- **Files encrypted by StarOffice, OpenOffice.org and early LibreOffice open as LibreOffice opens them.** A member whose start key is SHA-1 and which the key and checksum its manifest names do not open is now tried as LibreOffice tries it (`ZipPackageStream::getDataStream`), in its order: the start key, and a `SHA1/1K` checksum, taken with the SHA-1 of StarOffice and OpenOffice.org (sal's `rtl_digest_SHA1`, which differs from SHA-1 for data whose length modulo 64 is 52 to 55: LibreOffice bug tdf#114939); a SHA-256 start key, as LibreOffice up to 3.6 wrote some files (fdo#47482); and that SHA-1 of the password in Windows-1252, as OpenOffice.org 1 made the key. LibreOffice's own test file for tdf#114939 (`testSHA1Wrong`, a password of 52 characters), which gave `ErrWrongPassword`, now opens: its first paragraph is "012". A member opened so is said in `input.repaired` (severity warning), with the number opened each way. Each way's key derivation counts against the caps on it, and a key one way gives that another already gave is not derived again: a wrong password costs up to three derivations more for the member it is tried on, one more for a password of fewer than 52 ASCII characters. The SHA-1 of StarOffice is written from FIPS 180-4 and LibreOffice's `sal/rtl/digest.cxx` (`internal/odpkg/legacy.go`).
- **An encrypted `meta.xml` or `styles.xml` that the password does not open is said to be one that could not be opened, with why** (`the password given does not match its checksum`, or an encryption this version does not decrypt), in `input.stream_damaged`; it was said to be a stream that "could not be read to its end; what was read before is used", when nothing of it was read. One whose key derivation passes the caps is `limit.exceeded`, with the cap's message; it too was `input.stream_damaged`.
  - `TestStarOfficeSHA1` (the digest against two values computed by a separate implementation of sal's `endSHA`, and SHA-1 for every other length), `TestWindows1252`, `TestLegacyKeys` (a member opened each way, and the way counted), `TestLegacyRetryWork` (a wrong password stays `ErrWrongPassword`; the derivations each password costs; a retry past the package's cap is `ErrWork`), `TestLegacySHA1File` (LibreOffice's file, from the shared corpus), `TestEncryptedStreamUnopened`; each fails on the main branch.
  - Over the shared corpus's OpenDocument files (192 dev, 68 held-out) and the 6 encrypted fixtures (with their password), JSON, JSON with `-cells -spans -images data -furniture`, and text, against the main branch, 0 files missing: every file byte for byte the same, exit statuses and messages too (the held-out files by hash). The corpus's `lo-sha1_wrong.odt`, given its password, is `ErrWrongPassword` on the main branch and reads ("012") on this one.

- **A covered cell of a sheet (one a merge spans) that holds text or a value keeps it, in its own cell of the grid** (README, "How a spreadsheet maps"), as a table in a text document keeps it, with its formula, type and value under `Options.Cells`, and no display reason (the file declares none). Its text and value were dropped, while the merge was given; its comments were kept. go-fast-core's `Table` doc, which said the other covered cells of a merge are left empty, is being amended to say so of cells the file leaves empty. A covered cell past the sheet's last column read is now counted in that bound's `limit.exceeded` as any cell that holds something.
- **A negative time keeps its sign**: a cell of `office:time-value="-PT1H30M"` is `-01:30:00` (a difference of two times, say); it was `01:30:00`.
  - `TestSheetCoveredCellKept`, `TestSheetNegativeTime` (each fails on the main branch); `TestCellValues` now wants `-01:00:00` for `-PT1H`, where it wanted the sign dropped, and has a negative time with days.
  - Over the shared corpus's OpenDocument files (192 dev, 68 held-out) and the 6 encrypted fixtures (with their password), JSON, JSON with `-cells -spans -images data -furniture`, and text, against the main branch, 0 files missing: every file byte for byte the same, exit statuses and messages too (the held-out files by hash): no file of the corpus has a covered cell that holds something, or a negative time.

- **A spreadsheet cell's text keeps the white space that `text:s`, `text:tab` and `text:line-break` state at its ends (D21, Andrew's decision of 2026-12-11)** (README, "How a spreadsheet maps"). A cell's paragraphs were built and trimmed as any paragraph's, so `<text:p><text:s text:c="2"/>au bord<text:s text:c="2"/></text:p>` gave `"au bord"`, and a cell of `<text:s/>` alone was no cell. That white space is the cell's, as the file states it (go-fast-msbin and go-fast-ooxml now keep the white space at the ends of a cell's text too): it is kept, with go-fast-core's new `blocktext.Builder.KeepStated` and `Lines.KeepEnds`, and the cell is `"  au bord  "`; one of stated white space alone is a cell. Ordinary spaces at a paragraph's ends still collapse away, as OpenDocument's white-space rule says: at the start, and after the last stated white space (`x<text:s/> ` gives `"x "`); one between text and a stated space is kept (`a <text:s/>` gives `"a  "`). Only a sheet's cells: a table in a text document or on a slide, a comment, a note and a shape's text are blocks, with no white space at their ends, as before. `TestSheetCellStatedSpace`.
  - Over the shared corpus's OpenDocument files (192 dev, 68 held-out), JSON, JSON with `-cells` and Markdown, against the main branch, 0 files missing: every file byte for byte the same, exit statuses and messages too (the held-out files by hash); no cell of the 38 development spreadsheets has stated white space at its ends. A spreadsheet made for the change, LibreOffice's way of writing `  au bord  ` in a cell, gives `"  au bord  "` where it gave `"au bord"`.
  - Cost: none measured. Over the 192 OpenDocument development files, one worker, the least of three readings in each of two rounds, user-space instructions: 0.6509 to 0.6510 billion against 0.6511 to 0.6513 billion on the main branch; over its 38 spreadsheets 0.1454 billion against 0.1457 to 0.1458 billion.
  - Needs go-fast-core v0.7.2 (`blocktext.Builder.KeepStated`).

- **The text of paragraphs nested deeper than 512 elements is read (D19); pins go-fast-core v0.7.1, which adds `xmlscan.Options.DeepNames`** `content.xml` and the master pages of `styles.xml` were scanned with `FlattenDeep`, which reads an element past the scanner's bound as part of the one around it, its tags passed over: a paragraph's `text:p` past the bound was not seen, and its text was lost (in the tests, the paragraphs of nested tables past the 169th, of nested lists past the 254th, of frames or notes nested in paragraphs past the 170th, of nested sections past the 508th, and those of a sheet's nested row groups and a slide's nested groups past the 505th). They are now scanned with `DeepNames`, which gives such elements as elements, their end tags counted and not matched, counted in the scanner's `limit.exceeded` ("N elements nested too deep read without their end tags matched to their start tags", where it said "read as part of their ancestor"). The reader reads tables, rows, lists, sections, frames, groups, notes, comments and spans inside one another by recursion, which that bound kept within 512 elements: it now follows them as such to 512 levels of its own (a table in a table cell is two, a span in a span one), so that a file nested no deeper than the scanner's bound reads as it did, and reads an element nested deeper without recursion, with all it holds, as the text of its paragraphs, each paragraph read as any is but with the text of its runs alone: without the tables, lists, frames, notes and comments in it, its pictures and embedded objects, or the formatting, links and hidden text of its runs, said in a new `limit.exceeded` with the number of such elements. A formula's MathML in a flat file's `content.xml` is read as its structure to 512 elements deep in it and as its text past that, said with its count too. Neither the stack nor the memory a reading takes grows with the depth: a document nested a million elements deep, in each of nine shapes, is read with at most 1 MB allocated. The other streams (styles, metadata, manifest, an embedded object's members) keep `FlattenDeep`.
  - `TestDeepContainers` (tables, row groups, sections, lists, frames, notes and a formula in a text document, row groups in a spreadsheet, groups on a slide; each fails on the main branch), `TestDeepHostile` (a million elements deep in nine shapes, a ceiling of 16 MB allocated; fails on the main branch, whose readings lose the text); `TestDeepNesting` now expects the scanner's new message and the reader's warning for the span past its 512 levels; `FuzzContent` has two seeds nested past both bounds.
  - Over the shared corpus's OpenDocument files and the encrypted fixtures (198 dev files, 68 held-out), JSON and Markdown against the main branch, 0 files missing: every file byte for byte the same, exit statuses too (the held-out files by hash).
- **A master page no slide or page uses is read only when asked, by go-fast-core v0.7.0's `Options.UnusedMasters` (flag `-unused-masters`), and is then in the stored part by the stored kind `master` (A15 and A16, Andrew's decisions of 2026-12-11).** Without the option, the default, nothing changes: such a master page is not read, and nothing of it is given or counted, its event handlers neither; the output is the main branch's, byte for byte. go-fast-ooxml and go-fast-msbin read a `.pptx`'s layouts and masters and a `.ppt`'s masters under the same option, so that the three give the same. With the option: its own text, pictures and tables and its notes master's own text, as a slide or notes page that used it would be given them, each block with `stored=master`, the master page's name in `name` (`style:display-name`, else `style:name`) and its place in styles.xml; what the event handlers of its shapes would run with them, as `macro`, counted in `input.active_content`. Its placeholders are filled only by a slide and are not given; a field in its own text shows what the file writes in it. Only with the whole document (`Options.Parts` unset): a slide left out may use it. A presentation with no slide has its master pages there too. A stored part of pictures alone says `part.image_only`, as a slide of pictures does (it said nothing; only such a master page's pictures make one). The macros the document holds (the modules of its Basic libraries and its scripts) are in the stored part with the option or without it, as before. New flag `-unused-masters` in `gofastodf`, from go-fast-core's `AddUnusedMastersFlag`. `TestUnusedMasterPageStored`, `TestUnusedMasterPagePictureOnly` (each fails on the main branch; the first also holds the default to no stored part and no `input.active_content`), `TestNoSlidesWithMasters` and `TestMasterPageText` (without the option as on the main branch; with it, the unused master pages in the stored part and the slides the same), `TestUnusedMastersFlag`.
  - Over the shared corpus's OpenDocument files (192 dev, 68 held-out), JSON, against the main branch, 0 files missing: without the option, every file byte for byte the same, exit statuses and messages too (the held-out files by hash). With `-unused-masters`: 2 dev files change and no held-out file. One gains a stored part with an unused master page's two pictures and its footer text; the other gains the actions of two buttons on an unused master page, and with them `input.active_content`. JSON +0.14% over all 260. Instructions over the 90 dev presentations and drawings, the whole command, the collector off, one thread, each file the least of five runs: without the option 0.07% more than the main branch on go-fast-core v0.6.6 (the v0.7.0 pin with it), with it 0.43% more.
- **A text document's body is read in pieces of 4,096 blocks or more and joined once, into an array of the part's length: a long body is no longer grown by append as one array and then copied into its part. With go-fast-core v0.7.0 (the entry below), `TestAmplification` failed under `-race` in 9 of 20 runs.** Grown as one array, the body was copied at each growth, the old array and the new held at once, then copied once more into the part, after the headers. Under a decompression limit of 16 MiB, the 229,786 short paragraphs of `TestAmplification`'s `content.xml` and `encrypted content.xml` cases (54 MiB of blocks) took 333 MiB of arrays to grow and 54 MiB more for the part; with v0.7.0's 248-byte `Block` the last growth falls at 228,285 blocks, near the end, to an array of 68 MiB, and the case's peak under `-race` went past its bound of 288 MiB (16 times the limit, and 32 MiB): 296 MiB. Now the blocks take 54 MiB in pieces and 54 MiB for the part. `Extract` alone on that input, without the race detector: a peak of 129 MiB where it was 219 to 239 MiB (190 with v0.6.6), 132 MiB allocated where it was 407. The two cases at the 16 MiB limit, the test's own measure (the peak includes go-fast-core's `Validate` of the document, run after `Extract`), 20 runs each under `-race`, the most of all runs, with v0.6.6: 234 MiB where it was 282; with v0.7.0: 230 MiB where it was 296 (9 runs over the bound); 10 runs each without it: 219 MiB where it was 267, and 214 where it was 282. A body not cut into pieces is the part's array, the headers moved in before its blocks, where all were copied into a new array. The body is cut only between elements of the body, of a section or of a list, never while a drawing, which holds the index of its first block, is read. `TestSpilledBodySame` reads a text document cut into pieces of each length from 1 to 40 blocks and uncut, and wants the same JSON byte for byte (it fails if a piece is taken while a drawing is read). Over the shared corpus's OpenDocument files (192 development, 68 held out; 0 missing), against the main branch with v0.7.0, JSON with default options, JSON with `-spans -cells -images data`, and Markdown with `-furniture -loc-markers`: byte for byte the same, exit statuses and messages too, the held-out files compared by hash; the same again with the body cut at every block. No development file's body reaches 4,096 blocks. Over the 192 development files, one worker, one thread, the collector off, the least of five runs: 27,376,048 bytes allocated where it was 27,559,600 (0.67% less), 159,867 allocations where it was 159,858, and 641.2 million instructions (the whole process) where it was 641.0 million (0.02% more).
- **Pins go-fast-core v0.7.0 (from v0.6.6): reading allocates a little less, and the output is unchanged.** v0.7.0 makes `Location.Chars` and `CharsLength` `uint32`, not `int64`, so that a `Block` is 248 bytes again, not 256: an object of more than 512 bytes that holds pointers carries an 8-byte header inside its size class, so from 256 bytes every array of a `[]Block` grown by append from 3 blocks up took the next size class (go-fast-core: 10 to 20 percent more bytes for such arrays). This library does not name the two fields; the JSON and schema 0.4 are unchanged. Measured with one worker, the collector held off, each file's least of 15 readings (5 rounds of 3; a round of 3 alone varied by up to a few percent from one run to the next), in MB of 10^6 bytes: over the shared corpus's 192 development OpenDocument files, 26.71 MB allocated where it was 27.26 (2.0% less; 97 files less, 1 more), and one allocation fewer. Over the shared corpus's OpenDocument files (192 development, 68 held out), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- **Pins go-fast-core v0.6.6 (from v0.6.4); the output is unchanged.** v0.6.6 declares the fields of `Block`, `Span` and `Part` in the order that leaves the least padding: a `Block` takes 256 bytes (248 with v0.6.4; v0.6.5's `Location.PageLabel`, a string this library does not fill, made it 264), a `Span` 56 where it took 64, and a `Part` 112 where it took 120. core's `AppendJSON` and `JSONWriter`, which the command writes with, write the keys in the order of the schema as before; `encoding/json` on a document now gives the same keys and values in another order. v0.6.5's `inflate.Decompressor`, through which go-fast-core's `ziprecover` reads a package's deflated members, no longer gives back to its pool a buffer too small for the member it read, where every larger member then had a buffer made for it. v0.6.6 also adds the stored kind `master`, which this library gives with `Options.UnusedMasters` (the first entry). Over the shared corpus's OpenDocument files (192 development, 68 held out), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- **What a presentation's master page puts on a slide follows go-fast-core's rule for a master's content, the same in `.odp`, `.pptx` and `.ppt` (A15, Andrew's decisions of 2026-12-11).**
  - A slide whose drawing-page style declares `presentation:background-objects-visible="false"` is given its master page's own text, pictures and tables all the same, with the reason `hidden`; it was given none.
  - The handout master (`style:handout-master`) is read: its header and footer placeholders, filled from the declarations it names and hidden where its drawing-page style switches them off, and its own text and tables, with what their actions would run, are given once, after the first slide's blocks, as go-fast-ooxml and go-fast-msbin give a handout master's. Its date and page-number placeholders, the frames of the slides it prints and its pictures and objects are not read, nor counted, as there. Its event handlers were counted and given in the stored part, as the document's; they are now given with its text.
  - What the event handlers of a frame on a notes page or on the notes master would run follows the frame's blocks, after the note or the notes master's text on each notes page, as the README says of speaker notes and as a slide's frame's does; it was in the stored part.
  - **A placeholder or a notes master's header or footer that a slide switches off no longer changes the next slide's copy.** Marking a copy hidden wrote over the spans the master page's copies share, so a later slide that shows it lost a span declared hidden and had another twice. Each hidden copy now has spans and table regions of its own.
  - `TestHandoutMaster`, `TestMasterSpansOnSlidesThatHideIt`, `TestNotesFrameActions` (each fails on the main branch); `TestMasterPageText` holds the hidden copies; `TestNoSlidesWithMasters` holds a presentation with no slide, whose styles.xml is not read for a handout master.
- Over the shared corpus's OpenDocument files (192 dev, 68 held-out), JSON with default options, against the main branch: no file changes, the JSON byte for byte the same; no dev file has a handout master with text or a declared header or footer, a slide that switches off its master's objects, or an event handler on a notes page or notes master. Instructions over the 90 dev presentations and drawings, one worker, the whole command, three runs each: from 0.08% fewer to 0.13% more.
- **What an event handler or a link that runs a macro runs is given as an action, in the shape go-fast-msbin, go-fast-ooxml and go-fast-pdf give one**: a `code` block with no language, `stored=macro`, of one line, `Action `, what it does, its target and its event as the file writes them, after what it belongs to or in the stored part, recording its element's location.
  - Each event handler (`script:event-listener`, `presentation:event-listener`) was a `note` of type `field`, `stored=field_code`, `field` `event-listener`, its text the event first (`dom:click: vnd.sun.star.script:Standard.Module1.Main?language=Basic&location=document`, `dom:click: show #two`). It is now `Action run macro: vnd.sun.star.script:Standard.Module1.Main?language=Basic&location=document (on dom:click)` (the `xlink:href`, or else the `script:macro-name`), and on a slide `Action `, the `presentation:action` as written, then its target (`Action show: #two (on dom:click)`, `Action execute: /usr/bin/tool (on dom:click)`, `Action verb: 1 (on dom:click)`, `Action sound: bell.wav (on dom:click)`, `Action next-page (on dom:click)`), where it was, with the same location. `-stored=macro` now gives them, not `-stored=field_code`.
  - A link whose address runs a macro or script (`vnd.sun.star.script:`, `macro:`, `javascript:`; a `text:a`, a `draw:a`, an image map area) was counted, and its address given only with `Options.Spans` (or as a picture's `Image.Href`). It is now also an action, `Action link: ` and its address, after the paragraph, the drawings in the link or the area's notes, at the link's element.
  - **Event handlers that were neither counted nor given now are both**: those of a form control (`office:event-listeners` in `office:forms`, as LibreOffice binds a button's macro), given after the control's blocks where a `draw:control` places it, and in the stored part with the control's for one placed nowhere; those of a form itself, in the stored part; those of a sheet (`office:event-listeners` in `table:table`), after the sheet's blocks; and the macro a content validation runs on a value it does not allow (`table:error-macro`), in the stored part. A form control or a form whose `xlink:href` runs a macro or script is counted as a link that does, and given as one (a form's is no longer counted among form targets, in `input.external_reference`). The handlers held for form controls are bounded by the same 16,384 as one list of handlers, past which they are counted in `input.active_content` and in `limit.exceeded` ("event handlers past the first 16384 were counted and not given"), and not given.
  - An action keeps its kind wherever what it belongs to is read: in a table cell, a comment, a footnote or speaker notes it stands after the table, the comment, the footnote or the note, and is not part of their text; in a header, a footer, a slide's placeholder or a master page's shape it is not made a header, footer or heading (a master page's is given on each slide that shows the master, as its text is). `TestActionsStandApart` (fails without it).
  - `input.active_content` says so: event handlers and links that run a macro or script are now "(read as text into the stored part)", in core's words (`1 event handler (read as text into the stored part), 1 macro module (read as text into the stored part); none of it is run`). A `text:execute-macro` field stays a field note naming its macro, as a Word `MACROBUTTON` field's code is in go-fast-ooxml and go-fast-msbin; an event handler written inside it is an action, given before the field's note.
  - `TestActionTargets` (a text document, a spreadsheet, a presentation and a drawing, each packaged and flat: a script link and a `javascript:` link, an event handler inside `text:execute-macro`, one outside any list with only a `script:macro-name`, a form control's handler placed in a cell and on a page, a button whose address runs a macro, a sheet's handler, a validation's error macro, a form's own handler and an address of a form that runs a macro, a control placed nowhere, and the slide actions `execute`, `verb`, `show`, `sound`, `next-page`, a script handler on a shape and a `draw:a` that runs a macro; each line, its part and the bytes of its element), failing on v0.12.0; `TestEventsBound`. `TestActiveAsText`, `TestImageMap`, `TestFrameEventListeners` and `TestActiveAndEmpty` hold the new shape and message. README: `input.active_content`, the image map row, the stored part's locations and the bound on event handlers say so.
  - Over the 260 OpenDocument files of the corpus (192 development, 68 held out; JSON at the default limits, with `-spans -cells -images data`, and Markdown with `-stored -furniture -loc-markers`): 6 development files change, in all three: in 4 the 4 event handlers that were field notes are actions at the same locations, in 2 the handler of a form control, counted and given nowhere before, is an action (a list box's in a spreadsheet cell, a button's on a drawing's page), and in all 6 the `input.active_content` message changes (the spreadsheet had none before); 3 held-out files change the same way, their 3 field notes become actions at the same locations and their message changes. No other block or warning changes.

## v0.12.0

- Pins go-fast-core v0.6.4 (from v0.6.3). What it changes here:
  - **A document type declaration out of place no longer stops a stream; what follows it is read, and the document says so.** Inside or after the root element, or after another declaration, core's scanner (which reads every stream here without `Markup`) stopped at one (`xmlscan.ErrDTD`): `content.xml` failed there (`part.failed`, and everything after it was lost), and `styles.xml`, `meta.xml` and the manifest were read only as far as it (`input.stream_damaged`). It now passes over it and reads on: nothing it declares is read, and a reference to an entity it declares is kept as written. Each such declaration is counted in the document's one `input.repaired` warning (severity warning) by core's `Malformed.Message` ("1 document type declaration out of place or not written "<!DOCTYPE"", and "1 reference to an entity that is not declared" for each such reference); one with an internal subset is also said first, in core's words (`xmlscan.InternalSubsetMessage`: "1 document type declaration with an internal subset passed over: nothing it declares is read, so a reference to an entity it declares is kept as written and counted as one to an entity not declared"), counted over every stream read, a stream read twice (`styles.xml`, the one document of a flat file) once. `odpkg.NoteCuts` and `Cuts` carry the scanner's new count of them (`Stats.InternalSubsets`). The first declaration of a stream, before its root element, with an internal subset, still stops it, as before. `TestDoctypeOutOfPlace` (inside the root element with and without a subset, a second one in the prolog, in `styles.xml` and `content.xml`, in a flat file) fails on v0.6.3 and, for the declarations with a subset, on v0.6.4 without the reporting; `TestNoteCutsCarriesInternalSubsets`. README: the `input.repaired` row says so.
  - Over the 260 OpenDocument files of the corpus (192 development, 68 held out), output is byte for byte the same as with v0.6.3: JSON at the default limits, with `-spans -cells -images data`, and at ten values of `MaxDecodedBytes` from 1,000 to 1,000,000 bytes, and Markdown with `-stored -furniture -loc-markers`.
- Pins go-fast-core v0.6.3 (from v0.6.2). What it changes here:
  - **A tag, processing instruction or character reference longer than the scanner's token limit (16 MiB) is cut there, and the stream is read on after it**, in a package and in a flat file alike (core's `xmlscan.Stats.TagsCut`, `PIsCut` and `RefsCut`), said in the scanner's one `limit.exceeded` ("1 tag longer than the token limit cut"). A start tag keeps its name and its attributes as far as the limit holds them, a value that does not fit cut, and the rest of the tag is not read; a character reference longer than the limit is kept as written, as text. With v0.6.2 the stream failed there (`part.failed`, "content.xml could not be read to its end: xmlscan: a tag is larger than the token limit"), and everything after it was lost: a paragraph whose link held a `data:` address of 20 MiB took every paragraph after it with it. The README says so beside the bound on nesting. `part.failed` still says a stream that another error ends (XML the scanner cannot read past, a member that cannot be decompressed or decrypted). `TestLongAttribute` (.odt, its content.xml deflated without being held, and .fodt, made as it is read).
  - **`odpkg.NoteCuts` and `Cuts` carry every count of the scanner's bounds** with core's `Stats.MostCuts` and `AddCuts`, where they copied six counts one by one: `DoctypesCut` (which core v0.6.3 counts for a declaration read without `Markup`, as here) and the new counts were left out, and a count a later core adds is now carried too. `TestNoteCutsCarriesEveryCount` sets each count of `xmlscan.Stats` in turn.
  - Over the 260 OpenDocument files of the corpus (192 development, 68 held out), output is byte for byte the same as with v0.6.2: JSON at the default limits, with `-spans -cells -images data`, and at ten values of `MaxDecodedBytes` from 1,000 to 1,000,000 bytes, and Markdown with `-stored -furniture -loc-markers`. No file has a construct longer than the token limit.
- Pins go-fast-core v0.6.2 (from v0.6.1, whose `xmlscan.Stats.Malformed` the entries below use). What it changes here:
  - **Well-formed XML that the decompression limit cuts no longer says `input.repaired`.** A member's reader ends it with the limit's error; where the cut fell just after a `&` or inside a character reference, v0.6.1 counted what the cut left unfinished (`1 "&" that starts no reference`, `1 character reference without its digits or ";"`), so XML with nothing wrong in it had `input.repaired` beside its `limit.exceeded`, depending on where the cut fell. Core now counts nothing the end of the input cuts short, and reads the bytes before a reader's error to it. In a text document cut at a budget every 61 bytes, 670 of 6,509 cuts said so with v0.6.1 and none now; the blocks are the same, their text and locations, but for the last one, the paragraph the cut falls in, whose `Loc.Length` is 1 or 3 bytes longer in 201 of the cuts: the bytes before the limit's error that v0.6.1 dropped unread. `TestDecodeLimitCutIsNotMalformed`.
  - **An end tag's name is counted as its start tag's is**: an element whose name breaks a rule of names (`<a$b>y</a$b>`, `<text:a:b>`) is now 2 places in `input.repaired`, one for each tag, where it was 1.
  - **A comment or CDATA section left open at the end of a stream is read to the end before the stream fails** (`part.failed`), so what it holds is counted (a control character in it, for one) however the stream comes in, and the failure gives the offset of the end of the stream, where it gave that of the comment's start. `TestMalformedXMLIsSaidEndTags` (both).
  - Over the 260 OpenDocument files of the corpus (192 development, 68 held out), output is byte for byte the same as with v0.6.1: JSON at the default limits, with `-spans -cells -images data`, and at ten values of `MaxDecodedBytes` from 1,000 to 1,000,000 bytes (which cut up to 134 development and 53 held-out files), and Markdown with `-stored -furniture -loc-markers`. No file has `input.repaired`, before or after.
- **XML that breaks a rule of XML is reported** (with go-fast-core v0.6.1's `xmlscan.Stats.Malformed`). Where a stream's XML breaks a rule of XML 1.0 that the scanner reads past (an attribute value holding `<`, a `&` that starts no reference, a comment holding `--`, text after the root element, and the others core's README lists), what is written is read as before, and the document now says so with `input.repaired` at severity `warning`, the places of all the streams read summed (a stream read twice counted once), in core's words: `2 places break the rules of XML, read as written: 1 attribute value holding "<", 1 comment holding "--"`. A document that has `input.repaired` already (a damaged archive) has it once, the two messages joined with "; ". Before, nothing said so. `TestMalformedXMLIsSaid`, `TestMalformedXMLIsSaidOnce`, `TestMalformedXMLIsSaidMoreRules` (an attribute given twice in one tag, `]]>` in text, a namespace declaration not allowed).
- **Every block of the stored part records its location.** The stored part has no `Path` of its own, and its blocks had no `Loc`: user-defined properties (`meta:user-defined`), macro modules, scripts (`text:script`), declared user fields, named ranges and expressions, database ranges, and form controls no `draw:control` places. Each now has the offset and length of its element and names its stream in `Loc.Path`: `meta.xml`, `content.xml`, `styles.xml`, or a Basic module's own member (`Basic/<library>/<module>.xml`, its `script:module` found past the declaration and document type before it); in a flat file the file itself, with no `Path`. Over the 260 OpenDocument files of the corpus, 64 blocks of the 192 development files and 29 of the 68 held out gain a location. `TestStoredLocations` (.odt, .ods, .fodt, .fods).
- **What active content runs or does is given as text, and what cannot be is counted in `input.unread_content`** (severity warning), beside `input.active_content` (info), which now says so of each kind (go-fast-core's rule: active content is info because what it runs is read as text):
  - Files of scripts in another language (`Scripts/<language>/...`) are read into the stored part as `code` blocks, `stored=macro`, `name` the file's, `language` the folder's (`python`), as Basic modules are; a `text:script` whose code is in a member of the package (`xlink:href`) is read from it, and counted once. A file that is not text is a "script file not read", counted in `input.unread_content`. They were counted and not read.
  - Each event handler (`script:event-listener`, `presentation:event-listener`) is a `note` of type `field`, `stored=field_code`, `field` `event-listener`, its text the event and what it runs or does (`dom:click: vnd.sun.star.script:Standard.Module1.Main?language=Basic&location=document`, `dom:click: show #two`), after the blocks of the paragraph, frame, shape or image map area it belongs to, or in the stored part for the document's own. They were counted only.
  - A `text:execute-macro` field gives the macro it runs (`text:name`) as a field note after its paragraph, `field` `execute-macro`.
  - Each DDE connection (`text:dde-connection-decl`, `text:dde-source`, `office:dde-source`) is a field note with the program, file and item it asks for, one a line, and the connection's name in `Attrs["name"]`: a section's before the section's text, a sheet's after its blocks, a declaration or a table's link in the stored part.
  - An applet (`draw:applet`), whose code is compiled, is counted in `input.unread_content` too.
  - A library of macros linked from another file (`ooo:library-linked`) is counted in `input.external_reference` ("a linked macro library").
  - A Basic module whose code cannot be read: its member encrypted with the password of its library (as LibreOffice keeps the source of a library with a password; the compiled code beside it, `<module>.bin`, is the same module, counted once), a `<module>.bin` alone, a member with no `script:module`. It was counted as a macro module "read as text into the stored part", which it was not, and each `.bin` as one more; it is now a "macro module not read", counted in `input.unread_content`.
  - Bounds that dropped content with no warning now raise `limit.exceeded` with a count: modules of macros past 4,096, and event handlers past 16,384 (counted, not given).
  `TestCodeNotRead`, `TestActiveAsText`; `TestDDE`, `TestImageMap`, `TestFrameEventListeners` and `TestActiveAndEmpty` now hold the notes and code blocks. Over the 260 files of the corpus: on the 192 development files, 5 gain blocks (3 event handlers on slides and 1 on a sheet, 1 Python file read) and 1 changes its `input.active_content` message; on the 68 held out, 3 gain blocks (3 event handlers), no warning changes.
- **A Basic module the decompression limit cuts off says so** with `limit.exceeded` ("the code of modules of macros was cut off there or not read", with the count): what was read before the limit was kept with no warning. A file of scripts it stops says so the same way ("files of scripts were not read"). The README now also lists the 16 MiB bound on a module's code among the bounds that cut content.
- **A header or footer laid out as a table records its location.** The table becomes one `header` or `footer` block, its rows as lines of tab-separated cells, and that block had no `Loc`; it now has the table's (`styles.xml`, or the file itself when flat, with the table element's offset and length), which `-loc-markers` gives before it in Markdown and text. `TestHeaderTableLoc`.
- **The note a tracked deletion becomes records its location**: the `text:deletion` element that holds the deleted text, in `content.xml`. It had no `Loc`, both where the body marks the deletion and at the end for one the body does not mark. `TestDeletionLoc`.
- The README's status line names v0.12.0 on go-fast-core v0.6.4; it named v0.10.2 on v0.4.5.
- **XML nested deeper than 512 elements no longer loses the rest of the stream.** The scanner ended the stream at such an element (`part.failed`, "elements nested too deeply"), so everything after it was lost: a paragraph nested in 600 `text:span`s took every paragraph after it with it, in a package and in a flat file alike. The elements past the bound are now read as part of the element around them, their tags passed over and their text kept (the paragraph's text is read), counted in the one `limit.exceeded` the scanner's bounds raise ("bounds of the XML scanner reached: 92 elements nested too deep read as part of their ancestor"), and the stream is read on (go-fast-core's `xmlscan.Options.FlattenDeep`). Files nested no deeper read as before: JSON and Markdown (with headers and footers) over the 260 OpenDocument files of the corpus (192 development, 68 held out) are byte for byte the same. `TestDeepNesting` (.odt and .fodt), `TestNestingAtTheBound`.

## v0.11.0

- **The module moved to `github.com/go-fast-docs/go-fast-odf`**, with the repository, which is now in the go-fast-docs organisation. Import it by its new path. Earlier versions stay available under the old path, `github.com/AOShei/go-fast-odf`, from the Go module proxy.
- Pins go-fast-core v0.5.0, the same move for core: its types now come from `github.com/go-fast-docs/go-fast-core`, which is why the minor version goes up. The documents the library returns are unchanged.
- The command's note for an embedded file it does not read, which points to the command gofast and appears in the document's warnings, names `github.com/go-fast-docs/go-fast`.

## v0.10.3

Memory held in proportion to the limits, as go-fast-core's `limittest` asks of every library: a small file that stands for far more must cost memory in proportion to `MaxDecodedBytes` and `MaxTextBytes`, not to what it stands for. `TestAmplification` (new) reads 20 such files under limits of 4 and 16 MiB; a case about the text limit sets the decompression limit to the same, the documented bound on what is held decompressed. Output unchanged over the 192 dev ODF files (JSON, by default and with `-images data -spans -parts 1-2`).

- **Every slide, page and sheet is charged to the decompression budget as it is made.** A part cost some 1 KiB of memory however little it held, and nothing charged it: an empty `<draw:page/>` (12 bytes) or `<table:table/>` held about a hundred times the decompressed bytes it took, and the parts were then copied once more into the document. Each is now charged `BlockCost` to `MaxDecodedBytes` before it is made, and one that does not fit stops the reading there with `limit.exceeded` (the decode limit's message, on the last part); the parts are kept in place, not copied. Empty slides (standing for 1600 MiB), peak at 4 and 16 MiB: 355 and 1383 MiB before, 58 and 132 MiB now; empty sheets: 142 and 426 MiB before, 31 and 75 MiB now (the same under the text limit). `TestAmplification/empty_slides`, `empty_sheets`, now also under the text limit.
- **An embedded file the decompression limit stops is listed with `limit.exceeded`**, not `child.failed` ("odpkg: decompressed size limit reached"): an OLE object's member, a sub-document's members. It is listed in `Children` as before, with the decode limit's message. `TestAmplification/OLE_object_member`; in `nested_documents` under the lower limit, the document past the deepest read.
- **A picture held in a flat file in base64 is charged to the decompression budget as it is read**, not once all of it (up to 64 MiB) was held. Peak at 4 and 16 MiB: 22 and 64 MiB before, 12 and 42 MiB now. A picture past 64 MiB of base64 is now charged for what was read of it. `TestAmplification/base64_picture`.
- **`text:s` costs no allocation of its own**: the spaces were copied out of a shared run of 64 KiB on every `text:s`. Counted spaces (4 GiB of spaces in 1.6 MiB of XML), peak at 4 and 16 MiB: 12.5 and 36.6 MiB before, 8.6 and 20.7 MiB now. `TestAmplification/counted_spaces`.
- A sub-document packed again to be handed on, and the package an encrypted package holds, were already bounded by and charged to `MaxDecodedBytes` (each byte inflated is charged as it is read); under the text limit alone they were bounded only by its 2 GiB default (3584 and 2629 MiB held). With both limits set: 8.0 and 32.5 MiB, and 28.9 and 53.9 MiB. `TestAmplification/nested_sub-documents`, `encrypted_package`.
- `BenchmarkExtract`: one allocation fewer a document (two for the presentation), time within the machine's noise.
- Pins go-fast-core v0.4.9, for `limittest` (tests only).

## v0.10.2

- Pins go-fast-core v0.4.5: non-ASCII text is cleaned in whole stretches (French text about a fifth faster to clean, CJK text twice as fast); output unchanged (Markdown and text the same as v0.10.1 over the 192 dev files).

## v0.10.1

- **Places in the Markdown and text output** (`-loc-markers`, go-fast-core v0.4.2; the source-traceability audit's fix 4): a line before each block that has a place, its part and its location as the JSON gives it (`<!-- loc body 1 offset=1234 length=310 -->` in Markdown, `[loc ...]` in text), so that a chunk of the rendered text keeps its citation. Off by default. Pins go-fast-core v0.4.2; output otherwise unchanged.

## v0.10.0

- **Every embedded document says where it stands** (`Source.Origin`, go-fast-core v0.4; the source-traceability audit's fix 9): the part its frame is in (the text body, a slide, a sheet; none on a master page, which every slide shares) and the frame's place (`draw:frame`'s bytes in its stream, or in a flat file). **The frame's replacement picture names its document** (`Attrs["child"]`). Pins go-fast-core v0.4.1.
- **The command writes embedded documents as documents of their own with `-children=separate`**, at any depth, each after its parent with its `source.origin`. `TestChildrenSeparate`; `TestEmbeddedDrawing` checks the origin is the frame's bytes.
- Over the shared corpus's ODF files (dev and held-out, held-out run and counted only): output the same but for the 3 files with embedded documents, which gain their origins.

## v0.9.0

Source traceability for ODF text (the audit's fix 2: ODT blocks had no place but an `xml:id` or bookmark, ~2%). Pins go-fast-core v0.4.0.

- **Every block records its location**, `Loc.Offset`/`Length`, the bytes of its element in its stream: the text body's `Part.Path` is `content.xml` (new), and a block from `styles.xml` (a header's or footer's paragraph) names it in `Loc.Path`, as does every block of a spreadsheet, presentation or drawing (whose parts name no stream; their cell ranges and boxes are kept). A paragraph or heading its `text:p`/`text:h`, a table its `table:table` and **each row its `table:table-row` in `Table.RowLocs`** (new; a repeated row's place shared by its repetitions), a footnote its `text:note`, a comment its `office:annotation`, a picture, formula or chart its `draw:frame`. A flat file's places are in the file itself and name no stream.
- Over the shared corpus's dev ODF files, every placed block's bytes begin and end at the element it came from; 94% of ODT blocks are placed (the rest: stored data, and 3 notes of tracked deletions), and every block of presentations and drawings but stored data. Output otherwise the same, dev and held-out (held-out run and counted only), with and without spans. `TestTextPlaces` (a package and its flat form); `FuzzFlat` checks every place is in the flat file (240 s).
- Cost on the dev ODF files: +0.4% instructions, +0.2% bytes.

## v0.8.0

- **A document held whole in a flat file is handed on, and listed in `Children`.** In a flat file (`.fodt`, `.fods`, `.fodp`, `.fodg`), LibreOffice writes an embedded text document, spreadsheet, presentation or drawing whole in its frame's `draw:object`, as an `office:document`. It was counted in `input.unread_content` ("embedded document held in a flat file") and not read. Its bytes are now handed to `Options.ExtractChild` as a flat file of their own (media type `…-flat-xml`, by its body element), named by the frame or else `object`, with the file's XML declaration and the namespace declarations of the file's root that it lacks, as the documents of a package are handed on packed. Formulas and charts held so are read in place as before. One whose bytes cannot be taken out as they stand (read from an entity's replacement, a file not in UTF-8) is still counted. **Changes output**: such files gain a child and lose the warning. Checked on LibreOffice's own flat form of the corpus's `lo-bnc822341.odp`: the child's text is that of the packaged file's child. No file of the shared corpus has such a document (odf-flat, odt, ods, odp, odg, dev and held-out, held-out run and counted only): none changes. `TestFlatHeldDocument`, `TestEmbeddedDrawing`; `FuzzFlat` now reads held documents (12.8 M inputs).

## v0.7.1

- **Pins go-fast-core v0.3.1; embedded files are handed over with `OwnedBytes`.** Every embedded file given to `Options.Child` (a sub-document packed as a package of its own, an OLE object's member or what core's `oleobject` takes out of it, an object of a flat file decoded from base64) is read into a buffer of its own, and is now handed over as `gofastcore.OwnedBytes(data)` instead of `bytes.NewReader(data)`, so that go-fast-pdf reads an embedded PDF in place, without a second copy. The output is unchanged.

## v0.7.0

- **A script's or macro's language is `Block.Language` (go-fast-core v0.3.0, schema 0.4)**, `"language"` on the block in JSON, where it was `Attrs["language"]`: `text:script` code and Basic modules in the stored part.

## v0.6.0

- **Requires Go 1.26** (was 1.25), the oldest Go release still supported, as every module of the series now does (go-fast-core's README, Series conventions: the minimum follows Go's supported releases). CI tests Go 1.26 and the latest stable release.
- **Performance: the attributes of a style element are found in one
  pass.** Reading a style, its text properties, its paragraph, table and
  drawing-page properties and a list level, the reader looked up each
  attribute it takes with its own pass over the element's attributes
  (about ten for text properties). It now notes in one pass which of the
  names it takes the element has, and looks up only those; an attribute
  whose prefix is the element's, or one already resolved on it, is read
  at its place. The answer is the same in every case: the first
  attribute in the namespace wins, an undeclared prefix ends the scan
  where it did, and a value is decoded only where it was. A style's name
  is turned into a string once, not twice, and its family, when one ODF
  defines, not at all. Measured with the processor's instruction counter
  in process, one worker, best of five rounds with base and head in
  turns, over the bench sets, library only:

  | Set | Instructions | Allocations |
  |---|---|---|
  | ODT (2,457) | -2.23% (27.73 to 27.11 billion) | -28.7% (6.46 to 4.60 million) |
  | ODS (1,265) | -0.19% (87.21 to 87.05 billion) | -4.3% (14.39 to 13.77 million) |
  | ODP (61) | -0.68% (3.298 to 3.275 billion) | -20.7% (372,640 to 295,490) |

  The rounds of one tree differ by up to 0.44% (ODS), so the ODS change
  is noise. Bytes allocated -2.5% (ODT), -0.3% (ODS), -1.0% (ODP).
  Output (JSON with spans, Markdown, JSON with cells) identical over
  every ODF file of the shared corpus (dev and held-out), the bench sets,
  the fixtures and the inputs the tests and fuzz seeds pass to `Extract`
  (8,555 files).

- **Performance: style elements the library does not use are skipped**
  (from the second benchmark). Reading styles.xml and the automatic
  styles, the fonts (office:font-face-decls), the data styles (number:*),
  what properties elements hold beyond their attributes (tab stops, the
  complex colours LibreOffice writes, background images), the label
  alignment of list levels, the placeholders of presentation page layouts
  and the header and footer styles of page layouts are passed over with
  the scanner's `Skip`, which does not read their attributes or decode
  their text. A list level's label text properties are still read where
  the list style sits within a style (as Impress writes them).
- **Performance: a sheet's cells keep the last eight cell styles resolved**,
  not only the last one: cells that alternate between a few styles (a
  column's default, a cell's own) no longer look each one up again.
- Measured with the processor's instruction counter in process, one
  worker, best of five rounds with base and head in turns, over the bench
  sets (2,457 ODT, 1,265 ODS, 61 ODP), library only:

  | Set | Skipping alone | Eight styles alone | Both |
  |---|---|---|---|
  | ODT | -1.57% | -0.14% | -1.42% |
  | ODS | -0.08% | -0.48% | -0.74% |
  | ODP | -0.71% | +0.04% | -0.75% |

  The rounds of one tree differ by up to 0.4% (1.0% once), so changes
  that small are noise. ODS allocations -10.1% (16.01 to 14.40 million);
  the others' allocations unchanged. Output (JSON with spans, Markdown,
  JSON with cells) identical over every ODF file of the shared corpus
  (dev and held-out), the bench sets and the inputs the tests and fuzz
  seeds build, except two fuzz-mutated inputs whose content.xml already
  could not be read to its end: the warning gives the same byte but now
  names the mismatched end tag, where before it named an undeclared
  prefix inside a skipped element.

- **Pins go-fast-core v0.2.3.** The command uses core's
  `Document.Remarks` (the line on standard error naming a document's
  warnings of severity error) and `PointToGofast` (the message of an
  embedded file it does not read names `gofast`) in place of its own
  copies; what it writes is the same.
- **The command's message for an embedded file it does not read names
  `gofast`**: such a file is listed with `child.unsupported`, and the
  message now ends "the command gofast of github.com/AOShei/go-fast reads
  embedded files of every go-fast format", as in every go-fast command.
- **The command says where embedded files of other formats are read.**
  They are still listed only; the command's documentation and the README
  now name the umbrella command `gofast` of go-fast, which reads documents
  with files of other formats in them. Library commands hand embedded
  files only to the extractors they already import, one way
  (go-fast-core's README, Dependencies). Documentation only.
- **Pins go-fast-core v0.2.4; the command writes JSON with
  `Document.AppendJSON`** (core's README, JSON) in place of a
  `json.Encoder`, with the same options (no HTML escaping; indented by
  two spaces for one input, one line per document for several) and the
  same newline after each document. The JSON is appended to one buffer,
  reused from one document to the next and let go after a document that
  leaves it larger than 64 MiB: between documents the command keeps at
  most that much, as much as the largest JSON written so far (39 MiB,
  indented, for the largest of the files below). The output is the same
  byte for byte: over the shared corpus's OpenDocument files, the bench
  sets' ODT, ODS and ODP files and the fixtures (4,049 files, held-out
  files run and counted only), as JSON with one input and with several,
  each with spans and without, and as Markdown with one input and with
  several, standard output, standard error and the exit status are
  those of the command before. Measured with the processor's
  instruction counter over the whole process (every thread), the command
  over the 4,049 files as JSON with `GOMAXPROCS=1`, the code before, the
  code before with only core v0.2.4, and this change in turns, best of
  5: 158.80 to 134.43 billion instructions (-15.3%): core v0.2.4 alone
  (its inflate and xmlscan) -3.3%, and `AppendJSON` a further -12.5%.
  Peak resident memory, least of 5 runs: 178.8 to 215.4 MiB (227.0 with
  core v0.2.4 alone), where the runs of one build differ by up to 59 MiB.

## v0.5.0

- **Performance: fewer allocations on slides and in paragraphs** (F6,
  from the second benchmark): putting a page's shapes in order reuses
  its buffers and writes the blocks straight into the slide's (it made
  `titles`, `rest` and `out` afresh for each page, and `addMasters` a
  sorted copy, a slice for each placeholder and copies of the master's
  blocks for each slide); a paragraph's style name is made a string once,
  not twice, when it is looked up; and the elements of a paragraph are
  switched on by the scanner's bytes of their names, not a string made
  of each. Over the bench sets, best of three rounds against main:
  ODP allocations -12.2% (429,791 to 377,466), bytes -10.4% (86.7 to
  77.7 MB), instructions -0.5%; ODT allocations -11.5% (7.39 to 6.54
  million), bytes -1.1%, instructions -0.5%; ODS allocations -1.0%.
  Output identical over the corpus and the bench sets.
- **Pins go-fast-core v0.2.2** (was v0.2.1), whose `oleobject.Inspect`
  gives a storage whose only stream that could hold the file is empty
  (a CorelDRAW or WordPerfect object with an empty `contents` beside its
  own streams) as the object itself, `Storage`, handed on whole as
  `application/x-ole-storage`. odf's fallback in `oleObject` for an empty
  stream, which did the same, goes. Its `xmlscan` now matches an end tag
  to its start tag byte for byte and takes a prefix that is not declared
  as an error. Over the OpenDocument sets of the shared corpus and the
  fixtures (266 files, the held-out ones run and counted only) and the
  bench set (3,783 files, which hold the 10 such objects), as JSON with
  spans and cells, the output is byte for byte the same.
- **Pins go-fast-core v0.2.1**, whose `oleobject.Inspect` takes the
  stream that holds an embedded object, and a Word, Excel or PowerPoint
  document its class names whose streams are there, over an empty
  `contents` beside it. odf's workaround, which handed every object whose
  stream was empty on whole as the manifest names it, goes. Of the 18
  bench objects it handed on so, 3 are now Excel workbooks (`Object
  1.xls`, `application/vnd.ms-excel`) and 5 Word documents (`.doc`,
  `application/msword`); the other 10 (9 CorelDRAW drawings, 1
  WordPerfect document) have only an empty `contents` among the streams
  core knows, which v0.2.1 still takes: odf hands them on whole as
  `application/x-ole-storage`, as core names another program's compound
  document (they were `application/vnd.sun.star.oleobject`). Nothing
  else changes over the corpus and the bench sets; the held-out files do
  not change. Of the rest of v0.2.1, the faster `cfb` name index serves
  the reading of OLE objects; `numbering` and `element_data` are not
  used here.
- **Speaker notes are text with its formatting, as in go-fast-ooxml**
  (Andrew, 2026-12-01):
  - a picture, a chart, another embedded object or a sound or video on a
    notes page or the notes master is no longer given as a block (or an
    embedded document) but counted in `input.unread_content` with
    go-fast-ooxml's kinds ("picture in speaker notes", "chart in speaker
    notes", "object in speaker notes", "audio or video clip in speaker
    notes"), an object and its replacement picture once;
  - a list item's label in the notes is not given, as go-fast-ooxml gives
    none (it was put in the note's text);
  - the notes master's header, footer and own text after a slide's notes
    come in the order the notes master stores them, as go-fast-ooxml
    gives them (its own text came first); as before, and as go-fast-ooxml
    gives them only for a slide with a notes slide, only a slide with a
    notes page (`presentation:notes`, which LibreOffice writes for every
    slide) has them.
  Corpus and bench sets: one bench ODP file changes (3 notes lose their
  label "1."); no notes there hold a picture or an object.
- **Performance: a sheet's regions are found in one pass** (O16): the
  cells of a band are put in their column groups by a search among the
  groups, not a pass over the band for each group, which cost the band's
  cells times its groups (rows x columns^2/4 for columns filled and empty
  in turn). A band of 50 rows and 2,000 such columns: 231 to 27 ms
  (`BenchmarkFindRegionsWide`). No sheet of the corpus or the bench sets
  is like that: their counts do not change (within 0.5%), and the output
  is the same; `TestFindRegionsSame` checks the regions against the way
  they were found before on 20,000 random sheets.
- **Performance: the last paragraph style resolved is kept** (with P-8):
  paragraphs one after another, and the cells of a sheet, mostly share
  one style, which was looked up again for each. Bench ODS: 93.0 to 90.6
  billion instructions (-2.6% more; -9.7% with P-8 and O16 against the
  round's features before them, -9.7% against v0.4.6's main too); ODT,
  ODP and the corpus unchanged (within 0.8%). Output identical.
- **Performance: a sheet's cells are read faster** (P-8): a cell's
  attributes are read in one pass over them (core v0.2.0's
  `xmlscan.AttrAt`) instead of an `Attr` call each, and the last cell
  style resolved is kept, as neighbouring cells mostly share one. The
  1,265 bench ODS files take 7.5% fewer instructions (100.5 to 93.0
  billion, best of three rounds, the branches in turns); the other sets
  are unchanged (within 0.8%). The output is the same, byte for byte, over every
  ODF file of the corpus and the bench sets.
- **A cell of a value type core does not name gives no value detail**:
  with `Options.Cells`, a sheet's cell whose `office:value-type` is not
  one of OpenDocument's (`float`, `percentage`, `currency`, `date`,
  `time`, `boolean`, `string`) gave its `office:value` with no type, which
  `Validate` rejects. Found by fuzzing (`FuzzSheet`); the input is kept
  as a seed. No file of the corpus or the bench sets has one.
- **Macros are read into the stored part**, as go-fast-ooxml reads a VBA
  project's: the code of each module of a Basic library
  (`Basic/<library>/<module>.xml`, and a flat file's `ooo:module`), a
  `code` block, `stored=macro`, with its `name`, `language` and
  `Attrs["library"]`; `input.active_content` says the macro modules were
  read as text into the stored part. Files under `Scripts/` (other
  languages) count as script files and a linked library as a linked
  macro library, neither read. The macros were counted only, so the
  warning, at info, spoke of content left out (core: never info). A flat
  file's `office:scripts`, read twice (for the styles and the content),
  is counted once. Dev: 5 modules in 5 files; held-out: 4 in 3; bench: 4
  in 2.
- **Slides and drawing pages read as go-fast-ooxml reads .pptx slides**
  (O3, O7, O8, O9; one change, the four share the reading of a page):
  - **Size and boxes** (O7): a slide or page has `Width` and `Height` in
    points from its master's page layout, and every block from a shape
    has `Loc.BBox`, the shape's box in points, from `svg:x/y/width/height`,
    `draw:transform` (its upright box once turned, scaled, skewed, moved)
    or a line's two ends; a group has its shapes' box. Notes pages give
    no boxes (their places are not the slide's).
  - **Reading order** (O8): the title first, then go-fast-core's `order`
    by the boxes, as go-fast-ooxml and go-fast-msbin order slides (shapes
    that start beside each other from the left; a group as one thing,
    its shapes ordered within; off the slide after on it; no place last).
    It was the exact `svg:y`, then `svg:x`, and a shape with no place took
    the place of the one before.
  - **Footer, date and page number** (O3): the footer, date-time and
    page-number placeholders of a slide's master are given on each slide
    as `footer` blocks (a header placeholder as `header`), filled with
    the footer and fixed date the slide names
    (`presentation:footer-decl`, `date-time-decl`), its number and the
    number of slides, read with the slide's own shapes, and `hidden`
    where the slide's drawing-page style switches them off
    (`presentation:display-footer="false"` and the others). They were
    lost: the footer on every slide of a deck, with no warning.
  - **Subtitle and notes** (O9): a subtitle is a heading of level 2; the
    speaker notes are a `note` of type `speaker` for each paragraph (they
    were one note for the whole page, tables flattened into it), a table
    stays a table; a page-number field shows the slide's number (it gave
    `<number>`); after the notes, the notes master's header and footer
    placeholders, filled as the notes page declares and hidden where its
    style switches them off, and its own text. The notes page's date and
    page number placeholders are not read, as in go-fast-ooxml.
  Bench set: all 61 ODP files change: 1,517 slides gain a size and
  14,843 blocks a box; 1,656 footers (1,318 of them hidden by the slides'
  switches, mostly page numbers LibreOffice switches off), 157 subtitles.
  Dev: 87 files (138 slide and page sizes, 561 boxes, 101 footers, 9
  slides that had no text now have their footer); held-out: 26 files.
- **A sheet's blocks follow their cells** (O1, core's rules 8 and 9, as
  go-fast-ooxml orders them): a table at its first cell, a comment at its
  cell, a drop-down list at the first cell it is for, a drawing at the
  cell it is anchored to; at one cell a table, then notes, then drawings;
  a comment or list on a cell of a table follows that table directly, in
  the order of the table's cells, comments before lists at one cell. All
  the tables came first, then every comment, then every list. **A
  drawing anchored to a cell** (a text box, picture or chart that is a
  child of `table:table-cell`) is blocks of its own at the cell: its text
  was read into the cell's text, and a chart's title and data became
  cells. Bench set: 198 ODS files change; 7,614 paragraphs, 12 list items
  and 69 chart captions come out of cells, which leaves 79 tables that
  held only them; dev: 3 files (the notes move up to their tables, and
  one text box leaves its cell); held-out: none.
- **Cell links in the tables of texts, slides and drawings** (B6): with
  `Options.Spans`, a cell that holds a link says where it links to (its
  first link) in `Table.Cells`, as a sheet's cell does and as go-fast-rtf
  gives a table's; the link was only a span lost in the cell's text.
  Bench set: 862 cells in 99 ODT files and 23 in 1 ODP file; the corpus:
  none.
- **DDE connections are active content** (O5), as a `DDE` field is in
  the Word libraries (core's `fieldcode`): each `text:dde-connection-decl`,
  a section's `text:dde-source` and a sheet's `table:dde-link` or
  `office:dde-source` ("1 DDE connection, which asks another program for
  data"). They were not reported, but a section's `text:dde-source`,
  which counted as a linked section in `input.external_reference` and no
  longer does. The data last received stays the text. No file of the
  corpus or the bench sets has one.
- **A script is not text** (O4): the code of a `text:script` was read
  into its paragraph ("Before alert('x'); after.") and not counted. It is
  now a `code` block of the stored part, `stored=macro`, `language` its
  `script:language`, as go-fast-html stores a script, and counts in
  `input.active_content` (read as text into the stored part); a script in
  another file counts there as a linked script and, outside the package,
  in `input.external_reference` ("a script"). No file of the corpus or
  the bench sets has one.
- **Index marks keep their entries** (O13): the entry an index mark in
  point form adds (`text:alphabetical-index-mark`, `text:toc-mark`,
  `text:user-index-mark`, its `text:string-value` after an alphabetical
  entry's keys) is a `note` of type `field` after its paragraph, stored as
  a field code, as go-fast-ooxml and go-fast-rtf give Word's `XE` and `TC`
  fields. It was left out. No file of the corpus or the bench sets has
  one.
- **Form targets are outside references** (O12): where a form sends its
  data (`form:form`'s `xlink:href`) and the database it reads
  (`form:connection-resource`) count in `input.external_reference`
  ("a form target", "a data source"), as go-fast-html counts a form's
  `action`. No file of the corpus or the bench sets has either.
- **A paragraph is anchored by the bookmark that starts it** (O10):
  without an `xml:id` (which LibreOffice rarely writes), `Loc.Anchor` is
  the name of a `text:bookmark` or `text:bookmark-start` before any of the
  paragraph's or heading's text, as go-fast-rtf and go-fast-msbin anchor
  one. Bench set: 1,608 anchors in 255 ODT files (none had one); dev: 13
  in 3 files; held-out: 4 in 3 files.
- **Cost of reading style kinds** (with O6): what a paragraph style's
  name declares is worked out once for each style and the styles that
  inherit from it, automatic styles ("P12") are passed over, and the
  resolved style keeps it as a number. O6 as first written made the
  bench ODT files take 2.5% more instructions; with this, the round's
  features cost 1.6% there (28.2 to 28.6 billion; against v0.4.6's
  main, with core v0.2.0's gains, -0.3%). Output identical.
- **Paragraph styles that declare a kind** (O6, go-fast-core's
  `KindOfStyle`, the one table go-fast-ooxml, go-fast-msbin and
  go-fast-rtf read): a `text:p` in `Title` is a heading of level 1 with
  `Attrs["style"]` `title`, in `Subtitle` one of level 2 with `subtitle`,
  in `Quotations` (and Quote, Intense Quote, Block Text) a `quote`, in
  `Preformatted Text` (and Source Code, Plain Text and the others) a
  `code` block, through `style:parent-style-name`, also when the file
  names a parent it does not define. "Horizontal Line" is read by the
  same table (case and escapes as core reads them). They were plain
  paragraphs. Bench set: 56 ODT files, 43 headings, 50 quotes and 206
  code blocks (19 files use Preformatted Text, mostly for prose converted
  from text or HTML: a named style is a declaration); dev: 1 heading;
  held-out: 1 file, 57 quotes.
- **A table in a header or footer is one `header` or `footer` block**
  (O2, core's rule for authors 6), its rows as lines of tab-separated
  cells, as go-fast-ooxml and go-fast-msbin give one; it was a `table`
  block, not furniture, which the renderers showed. One that a switched
  off header or footer holds is hidden with it, and one repeated in two
  master pages is given once, as paragraphs are. Bench set: 51 tables in
  37 ODT files become 45 blocks (6 were repeats); dev: none; held-out: 1
  file.
- **README** (O14): the status line says main is on go-fast-core v0.2.0
  for v0.5.0; sparse regions raise `table.region_split`, not
  `odf.region_split`; the warnings section describes this round's
  wording and rules. The speed table and `bench/README.md` are refreshed
  by the benchmark pass before the release.
- **OLE objects are unwrapped** (O11, with go-fast-core v0.2.0's
  `oleobject`, as every go-fast library unwraps them): the file an
  object packager wrapped is handed on with its own name, a `Package`
  stream (an OOXML file) or `CONTENTS` as the file it is, a Word, Excel
  or PowerPoint document stored as the object's streams with its
  extension and media type (`Object 1.xls`,
  `application/vnd.ms-excel`); an `Equation Native` object is counted as
  an equation in `input.unread_content`, and a linked object in
  `input.external_reference`. They were handed on as LibreOffice stores
  them, a compound file named `application/vnd.sun.star.oleobject`, which
  no extractor reads. A flat file's OLE object (`office:binary-data` in
  `draw:object-ole`) was not handed on at all, and now is. A member that
  is not a compound file, or whose file is an empty stream (17 Excel
  objects of the bench set have an empty `contents` stream beside their
  `Workbook`, which `oleobject` takes first), is handed on whole as
  before. Over the corpus and bench files, of 59 objects: 17 files in
  streams (the 3 of the dev set among them), 5 Excel workbooks, 18
  compound documents of other programs, 1 equation, 18 handed on whole
  (17 with an empty stream, 1 not a compound file).
- **Breaking: user-defined properties are stored data** (core v0.2.0's
  stored kind `custom_property`): each `meta:user-defined` is a paragraph
  of the stored part, first there, its value as text and its name in
  `Attrs["name"]`, as every go-fast library now gives a property the
  author or a program defined. It was `Metadata.Extra["custom:<name>"]`.
  Over the corpus and bench files: 3,170 properties in 730 files (54 in
  12 dev files, 22 in 2 held-out, 3,094 in 716 bench files). The program
  that wrote the file stays `Metadata.Application` only (core removed
  the stored kind `generator`, which this library never wrote).
- **Breaking: the deprecated warning constants are removed** (Andrew,
  2026-12-01, with the minor release): `WarnUnreadContent`,
  `WarnRegionSplit`, `WarnFormulaNoValue`, `WarnPartDamaged` and
  `WarnControlCharsRemoved`, which had core's shared values since v0.2.0,
  and `WarnPropertyTruncated` (`odf.property_truncated`), raised by no
  version since v0.1.2. Use go-fast-core's `WarnInputUnreadContent`,
  `WarnTableRegionSplit`, `WarnTableFormulaNoValue`,
  `WarnInputStreamDamaged` and `WarnTextControlCharactersRemoved`. The
  codes raised do not change.
- **What the XML scanner's bounds cut is said** (core v0.2.0,
  `Stats.Cuts`): attributes past the 1,024th of one tag, attribute values
  cut, element names kept in part, namespace declarations not read,
  entity references not expanded and elements nested too deep, over every
  stream read (the manifest, `meta.xml`, `styles.xml`, `content.xml`,
  embedded formulas and charts), are one `limit.exceeded` (error) on the
  document worded by core's `CutMessage`. They were dropped without a
  word. A stream read more than once (`styles.xml`; a flat file, read
  once for each of its streams) counts once. No file of the corpus or
  the bench sets reaches a bound.
- **Warnings follow go-fast-core v0.2.0's rules and wording.**
  - `input.active_content` is worded by core's `ActiveContentMessage`,
    each kind with its number: macro modules (each module of a Basic
    library, each file of another language's scripts, each `ooo:module`
    of a flat file), event handlers (each `script:event-listener` or
    `presentation:event-listener`), links that run a macro or script,
    fields that run a macro (`text:execute-macro`), applets. It said
    "the document holds macros, scripts or event handlers". An
    `office:scripts` whose libraries hold no module (LibreOffice writes
    one, empty, in every flat file) and a Basic directory with no module
    no longer count: 19 dev and 5 held-out files of the corpus, all flat
    files, lose a warning about macros they do not have. The 6 dev, 3
    held-out and 9 bench files with macros, handlers or macro links keep
    it, with their kinds.
  - The text and decode budgets' `limit.exceeded` are worded by core's
    `TextLimitMessage` and `DecodeLimitMessage` ("the limit on text
    (Limits.MaxTextBytes) was reached; the document is cut off there").
  - `part.no_text` is info, as core says (nothing is missing from the
    output); it was a warning. 1,110 parts of the corpus and bench files
    say so (1,056 empty sheets).
  - A shared code is raised once for the document: control characters
    removed from the text and from the properties are one
    `text.control_characters_removed` ("3 ... were removed from the text
    (1) and the document properties (2)"), and the manifest, `meta.xml`
    and `styles.xml` that could not be read to their end are one
    `input.stream_damaged` naming each; a second stream that fails on a
    part is said in the part's one `part.failed`. No file of the corpus
    changes by this.
- **Pins go-fast-core v0.2.0 (schema 0.3).** Every document now says
  `schema_version` 0.3. An embedded document past core's depth limit
  (`Limits.MaxDepth`) is a stub with `limit.exceeded` (error), no longer
  `child.not_extracted`: reaching the bound is a cut like any other. The
  pin alone changes nothing else over the corpus's OpenDocument files
  (192 dev, 68 held-out) and the 3,783 bench files.

- **`input.unread_content` is one warning, worded by core's
  `UnreadContentMessage`**, as in every library: `2 embedded objects, 1
  floating frame, 1 plug-in`, where there was one warning a kind, `2
  embedded objects not read`, and plug-ins and floating frames were one
  kind. The counts do not change. No file of the corpus raises it:
  nothing there changes.
- **Pins go-fast-core v0.1.34** (after v0.1.33): `UnreadContentMessage`
  (used below), the DOS code pages 437 and 850 and 20 GB18030 pairs
  corrected in core's `charset`, which this library does not use (an
  OpenDocument file is XML in UTF-8). The pin alone changes no document
  over the corpus's OpenDocument files (192 dev, 68 held-out).
- **`Image.Href` is given whatever `Options.Spans` says** (Andrew's
  decision D5, as go-fast-ooxml, go-fast-msbin and go-fast-rtf give it):
  it is the image's own field, not a span, for a picture in a `draw:a`
  and for one in a `text:a`. It still counts against the text budget.
  With spans on nothing changes; with spans off, over the corpus, the one
  dev file with a linked picture (`tika-testODTEmbeddedImageLink.odt`)
  gains its address, and nothing else changes.
- **Image map areas keep their address.** The notes of an image map's
  area (its `svg:title` and `svg:desc`) carry the area's address as a
  link span over their whole text, with `Options.Spans`; the address was
  not given. go-fast-html gives the notes of an `area` the same link. An
  area with an address and no title or description has no note, and its
  address is still not given; an area with `draw:nohref` has no link. No
  file of the corpus has an image map: nothing there changes.
- **`Image.Href`** (core v0.1.33): a picture inside a drawing's link
  (`draw:a` around a frame, or around a group of frames; in a text, on a
  slide or a page) or inside a text link (`text:a` around a frame in a
  paragraph) has the link's address, as a link span over text has it,
  with `Options.Spans` as links are. It counts against the text budget.
  `Markdown()` writes the link around the picture. go-fast-html gives a
  picture inside an `a` the same way. Over the corpus with spans on, the
  one dev file with a `draw:a` (`tika-testODTEmbeddedImageLink.odt`)
  gains its picture's address; no held-out file changes; with spans off
  nothing changes.
- **`input.external_reference` is worded by core's
  `ExternalReferenceMessage`**, as in every library, and names the kinds
  of reference found, in the words go-fast-html uses for the same things.
  It always said `(linked pictures, linked sections)`, whatever was
  found, and `1 references`; a linked table was called a linked picture
  or section. Now: `1 reference to a file or address outside the document
  (a linked table); nothing was fetched`. The metadata's instruction to
  reload from an address (`meta:auto-reload`) is `an address to reload
  from`, as go-fast-html words `<meta http-equiv=refresh>` with an
  address, and is one reference in the number, as core counts a reference
  of the file as a whole: it was added after the number (`; and an
  instruction to reload the document from an address`), or alone was a
  sentence of its own. The references in the content are counted as
  before. Over the corpus, the message of the 4 dev files that have one
  changes (a linked table in 2, a linked picture, a linked section); no
  held-out file has one, and no file an instruction to reload; nothing
  else changes.
- **Pins go-fast-core v0.1.33** (after v0.1.31). The pin alone changes
  no output: over the public corpus's OpenDocument files (192 dev, 68
  held-out) and the repository's test data, with spans on and off, every
  document is the same as on v0.1.31.
- **A table's header rows may be all its rows**, where the file declares
  them so: a one-row table on a slide whose first row takes the header
  styles, a table whose rows are all in `table:table-header-rows`, a
  chart's data table, a sheet region within the print titles. A table had
  to keep one row of body before, while go-fast-ooxml gives a one-row
  PowerPoint table with `firstRow` one header row; core allows it
  (`HeaderRows`). Over the corpus: one dev table (`lo-tdf159666.odg`) and
  one held-out file change.

- **The titles and descriptions of an image map's areas are read.**
  `draw:image-map` in a frame was skipped. Each area's `svg:title`
  (LibreOffice's alternative text of the area, HTML's `area alt`) and
  `svg:desc` are now `note` blocks of type `attribute`, as go-fast-html
  gives an area's `alt`, after the frame's picture, also with
  `ImagesNone`; a description that repeats the title is given once. An
  area's address is an ordinary hyperlink, so it raises no
  `input.external_reference`; an address that runs a macro, and an
  area's event handlers, raise `input.active_content`. No file of the
  corpus or of the repository's testdata has an image map: nothing
  changes there.

- **A frame's event handlers are active content.** `office:event-listeners`
  in a `draw:frame` was skipped, so a frame's handlers (what it runs when
  clicked) did not raise `input.active_content`; they now do, as
  handlers elsewhere in the document do. Over the corpus nothing
  changes: the one dev file with a frame's handlers
  (`tika-testODSMacro.ods`) has macros and had the warning already.

- **The text of a QR code and of a signature line is read.** LibreOffice
  keeps the text a QR code encodes in `loext:qrcode office:string-value`
  and a signature line's suggested signer (name, title, e-mail address)
  and instructions to the signer in attributes of `loext:signatureline`,
  both in the frame beside the picture; they were skipped. Each is now a
  `note` of type `attribute` (core's type for text an element keeps in
  an attribute), `Attrs["attribute"]` the attribute's name, after the
  frame's picture, with no display reason as every attribute note, and
  also with `ImagesNone`. Over the corpus with spans and cells on: 1 dev
  file changes, `lo-qrcode-properties.odt` gaining
  "www.libreoffice.org" (and, with `-images none`, losing its
  `part.no_text`); nothing else changes.

- **Text written on a picture is read.** `draw:image` can hold
  paragraphs and lists (LibreOffice writes the text typed on a picture
  there), which were skipped. They are now blocks after the picture's
  `image` block, in the frame's place in the reading order and with the
  frame's display reasons, also with `ImagesNone`, which gives no
  `image` block. Other forms of the same picture in the frame are still
  not read. Over the corpus with spans and cells on (and again with
  `-images none`): 1 dev file changes, `lo-MixedTest2.odg` gaining
  "ABC" and "SVG With Text" after its SVG picture; 1 held-out file
  gains 12 paragraphs; nothing else changes.

- **A table in a frame whose first row takes its template's header
  styles has one header row.** Impress writes
  `table:use-first-row-styles="true"` where PowerPoint writes
  `a:tblPr firstRow="1"`, which go-fast-ooxml makes one header row. A
  table directly in a frame (slides, drawings' pages, frames in text
  documents) that declares no `table:table-header-rows` now has its
  first row as `HeaderRows: 1` when it says so; a table of one row has
  none, as before (a table's header rows are fewer than its rows). A
  table in a text document's body or in a text box keeps the rule that
  only `table:table-header-rows` declares header rows. Over the corpus
  with spans and cells on: 2 dev files (of 192 OpenDocument files)
  change, 3 tables gaining a header row and nothing else; no held-out
  file (of 68) and no file of the repository's testdata changes.

- **A table directly in a frame is read.** Impress and Draw write a
  table as `table:table` in a `draw:frame`, which the frame reader
  skipped: the table was lost with nothing said, and a slide holding only
  a table had `part.no_text`. It is now a `table` block at the frame's
  place, read as any other table, named by its own `table:name` or else
  the frame's `draw:name`, hidden when the frame is not displayed (its
  own `draw:display` or its layer's), as go-fast-ooxml gives a table on a
  PowerPoint slide. The picture of the table LibreOffice keeps beside it
  (`TablePreviewN.svm`), given until now as an `image` block, is not
  given: it is a drawing of the table. The same path serves slides,
  drawings' pages and frames in text documents.
- Over the corpus with spans and cells on, against v0.4.6: 4 dev files
  (of 192 OpenDocument files) change, and only so: 5 tables recovered,
  7 table pictures no longer given (two of them of tables with no
  text); no held-out file (of 68) and no file of the repository's
  testdata changes.
- **`input.external_reference` is a warning,** as every other go-fast
  library raises it (go-fast-html raises it at warning for the same
  event, a `<meta http-equiv="refresh">` to another address). It was
  info here, both for links out of the document (linked pictures,
  linked sections, plug-ins and floating frames, linked objects) and for
  the metadata's instruction to reload the document from an address
  (`meta:auto-reload`). Only the severity changes: in 4 dev
  files of the corpus (of 192), and no held-out file (of 68).

## v0.4.6

On go-fast-core v0.1.31, as v0.4.5.

- **Comments on a slide or a drawing's page are read.** They were left
  out: LibreOffice writes them as `officeooo:annotation`, which the
  slide reader skipped. Each is a `note` of type `comment` with its
  author and date, after the page's content and its speaker notes: it is
  placed at a point of the page, on no shape (core's rule 9). No corpus
  file has one (10,313 dev and 3,414 held-out files give the same output).

## v0.4.5

Pins go-fast-core v0.1.31 (after v0.1.30).

- **Endnotes follow the block they stand in,** as footnotes do (core's
  rule 9): a paragraph, a heading or a list item, or the table for one in
  a table cell. They were all given at the end of the body. Notes in one
  block follow it in the order they stand there.
- **Core v0.1.31** keeps the text handed to `Append` off the heap; the
  output does not change.
- Over the corpus with spans on, against v0.4.4: one dev file (of
  10,313) changes, in the order of its blocks only (an endnote now
  follows its list item); no held-out file (of 3,414) changes.

## v0.4.4

Pins go-fast-core v0.1.30 (after v0.1.29).

- **A table in a note, comment or cell is written by core's
  `Lines.AddTable`,** in place of this library's `tableLine`: the same
  rows on lines, cells by tabs, and spans for collapsed rows and columns
  with their line breaks and tabs. What changes, core's rule for a table
  written as lines, the plain text renderer's: a line feed or tab inside
  a cell is a space, so that a row is one line (a cell of two paragraphs
  was two lines), and the table's text is not trimmed of its own, the
  block's ends are.
- Over the corpus with spans on, against v0.4.3: no dev file (of 10,313)
  and no held-out file (of 3,414) changes; none has a table in a note or
  cell with a line feed in a cell or white space at its ends.

## v0.4.3

Pins go-fast-core v0.1.29 (after v0.1.28).

- **v0.1.28 took time in the square of a run's length** when cleaning
  removed a character from it (a control character such as the U+0080
  of `&#128;`): one at the end of a long paragraph could take seconds.
  v0.1.29 reads such a run in one pass. The output is the same as
  v0.4.2's for every corpus file (10,313 dev, 3,414 held-out, spans on).
  Release on this, not on v0.4.2.

## v0.4.2

Pins go-fast-core v0.1.28 (after v0.1.26).

- **The paragraphs of a note, comment or cell are joined by core's
  `blocktext.Lines`,** in place of this library's own joining. What it
  did stays (a paragraph hidden whole goes with the line break that sets
  it apart), and two things change:
  - **A table there with a collapsed row or column** no longer hides the
    whole table: each display region is a span of its own, a collapsed
    row with its line break, a collapsed column with its tab, so that
    taking them out gives the rest of the table. Before, every reason of
    the table went on the whole of its text.
  - **The line break a hidden first paragraph takes** is part of its
    span, where it was a span beside it.
- **A line break inside hidden text is hidden, and keeps the white space
  shown before it.** `text:line-break` was written with no span, as
  shown, since only text opened a span with its run's reasons; it is now
  in a span with them, and core v0.1.28 keeps the space before it:
  "four " and a hidden line break give "four \nfive." with the line feed
  hidden, which shows "four five.".
- **The README** states the rule for hidden spans, says that XML,
  cleaning and display reasons are go-fast-core's `xmlscan`, `clean` and
  `hidden` (it still said copies of go-fast-ooxml's), and gives the
  release in its status line.
- Over the corpus with spans on, against v0.4.1: no dev file (of 10,313)
  and no held-out file (of 3,414) changes; none has a collapsed row or
  column in a note or cell, or a hidden line break after a space.

## v0.4.1

Pins go-fast-core v0.1.26 (after v0.1.23).

- **A hidden passage's span gives the text the file shows** (core
  v0.1.26). The span covers the white space the document loses with the
  passage: in "Visible <hidden>secret</hidden> end." it is "secret ", as
  the two spaces around it are one once it is not shown; a passage at the
  end of a paragraph covers the space before it. Taking the spans out of
  the text gives the text shown, where core's `DisplayedText` used to
  keep one space where two were left.
- **A hidden paragraph in a note, comment or table cell goes with its
  line break.** The paragraphs of a note are joined one a line; a
  paragraph hidden whole now has the line break before it in its span
  (the one after it, when it is the first), so a footnote "Seen", hidden
  "all unseen", "seen again" shows "Seen\nseen again", not with an empty
  line between.
- **Styles and links cover no white space at their ends, no-break spaces
  included** (core v0.1.26).
- **Core v0.1.24 and v0.1.25** (`Cut`, `AppendClean`, `Pos`, a span
  opened before a tab kept as written, `hidden.Settle` taking spans in
  any order) change nothing here.
- Over the corpus with spans on, against v0.4.0: no dev file (of 10,313)
  and no held-out file (of 3,414) changes. Speed over the 192 dev files,
  CPU of the command: the same (0.53 to 0.55 s against 0.55 s).

## v0.4.0

Pins go-fast-core v0.1.23 (after v0.1.13).

- **The text of a paragraph is built by core's `blocktext`,** in place of
  this library's own buffer: white space collapsed as OpenDocument asks
  (`text:s` and `text:tab` kept as written), the spans of runs kept and
  joined by the builder, the text cleaned and display reasons placed.
  `whole`, the label put into the text of furniture, and the shift of
  spans when notes and cells are flattened use core's `SetDisplayWhole`,
  `MarkerInText` and `AppendSpansShifted`.
- **What changes in the output,** the builder's rules, the same in every
  library that uses it. Over the corpus with spans on, against v0.3.2, 3
  of 10,313 dev files change (and 2 of 3,414 held-out files):
  - **A line break (`text:line-break`) drops the white space before it,**
    as a line break does in every library on the builder: a title
    "Medical Providers \nPrimary Roles" is "Medical Providers\nPrimary
    Roles".
  - **A span covers no white space at its ends,** and a span over white
    space only is dropped: a bold "name " is "name".
  - **Runs that say the same, a space apart, are one span:** two bold
    words with a plain space between are one bold span.
- **Speed,** in instructions against v0.3.2, one thread, over the 192
  OpenDocument dev files: -0.3 %; cycles the same.

## v0.3.2

- **Hidden pictures are reported hidden.** A picture is hidden by
  whatever hides what it is anchored in, and two cases were missed:
  - a picture with no alt text was never marked, whatever hid it (a
    hidden paragraph style or span, a hidden paragraph in a text box);
  - no picture in a hidden section, or in a paragraph hidden by a
    hidden-paragraph field, was marked, with alt text or without.

  The drawings anchored in a paragraph (pictures, text boxes) now take
  the reasons of its section and of a hidden-paragraph field. Stored data
  among them (a field code in a text box) takes no reason, as before.
  Found by a survey of the libraries' span and display arithmetic. Over
  the corpus no file changes.

## v0.3.1 (2026-11-27)

- **go-fast-core's shared packages** (core v0.1.13): XML is read with
  its `xmlscan`, strings cleaned with its `clean` and the display of text
  placed with its `hidden`, in place of this library's copies of
  go-fast-ooxml's. The output of the corpus (260 files) is the same but
  for one error message; reading takes 13 % fewer instructions over it,
  as the shared scanner has go-fast-ooxml's speed work (prefix cache,
  attributes by offsets) that this library's copy lacked.
- A file that is markup but not well-formed before its first element is
  still refused as a document of another kind (`ErrUnsupported`), now
  with the message "markup that is not an OpenDocument file".
- `gofastodf -stored=` also accepts `shape_data` and `linked_data`, the
  stored kinds go-fast-ooxml's Visio drawings use (core v0.1.10).

## v0.3.0 (2026-11-26)

- **Drawings are read**: `.odg`, the template `.otg` and the flat `.fodg`
  (`office:drawing`, written by LibreOffice Draw). A drawing holds the
  same `draw:page` elements as a presentation and is read the same way:
  one part of kind `page` per page, named by its `draw:name`; its shapes
  in reading order; the text of its master page on each page that shows
  it, as `header` or `footer` by the half of the page it stands in (29.7
  cm when the page layout gives no height); a shape on a layer with
  `draw:display="none"` `hidden`. `Formats()` adds `odg` and `fodg`; a
  drawing whose media type is not a standard one (one old producer wrote
  `application/vnd.oasis.opendocument.drawing`) is known by its body. The
  command walks `.odg`, `.otg` and `.fodg` in directories and reads
  embedded drawings. See the README's "How a drawing maps".
- **Reading order on slides and pages**: a line, connector or measure,
  which has no `svg:x`/`svg:y`, stands at its start point
  (`svg:x1`/`svg:y1`), and a group with no position of its own (as
  LibreOffice writes groups) where the first shape in it with a position
  stands; both used to take the place of the item before them. No
  presentation in the public corpus changes (126 dev and 48 held-out
  ODF files, byte-identical).
- A drawing held whole in a flat file's `draw:object` is said with
  `input.unread_content`, as a text document, spreadsheet or
  presentation held there already was; it was left out without a word.
- `FuzzDrawing` fuzzes the content of a drawing; CI runs it.
- **A document type declaration that declares nothing is skipped**, not
  refused. Files written around 2005 open `META-INF/manifest.xml` and
  embedded formulas with one (`<!DOCTYPE manifest:manifest PUBLIC "..."
  "Manifest.dtd">`); the manifest was said `input.stream_damaged` and the
  formula left unread (`input.unread_content`). A declaration with an
  internal subset, the only place entities can be declared, is still
  refused, as is one after the root element begins or a second one; an
  external DTD is never fetched. In the public ODF corpus, in JSON with
  and without cells, spans and images: 3 of 192 dev files (1 `.odt`, 2
  `.odg`) lose the false warning and nothing else changes; 1 of 68
  held-out files, an `.odt`, gains its formula; the rest are
  byte-identical.

## v0.2.2 (2026-11-24)

- **A zip archive cut short is recovered by go-fast-core's `ziprecover`**
  (go-fast-core v0.1.6, was v0.1.5), which is the recovery this library
  had copied from go-fast-ooxml, now shared by every go-fast library. The
  copy (`internal/odpkg/recover.go`) is gone, and `input.repaired` is
  worded by core, with the same text. JSON, text and errors are
  byte-identical on 3,783 ODF files, whole and cut at four places. Core's
  version also recovers two cases this copy did not: a file cut just after
  a zip stored in it, and stored members whose sizes follow their data.

## v0.2.1 (2026-11-24)

The tag v0.2.1 was made after the change to go-fast-core's `inflate`
was merged, so v0.2.1 includes it; its tree lists it under
"Unreleased".

- **go-fast-core v0.1.5** (was v0.1.2): `Document.Text` and `Markdown`
  allocate their result once (v0.1.4), and package `inflate` (v0.1.5).
  The output is unchanged.

### Faster

- **Zip members are decompressed with go-fast-core's `inflate`**
  (go-fast-core v0.1.5), about twice as fast as
  `compress/flate`, and so are the members of an encrypted package. On
  2,457 ODT files one worker takes 1.73–1.78 s instead of 2.03–2.07 s,
  and 24 workers 0.25–0.26 s instead of 0.28–0.29 s; ODS 5.0 s instead of
  5.2–5.4 s, ODP 0.22 s instead of 0.26 s (one worker). The peak with 24
  workers is 10–25% higher (ODT 162–186 MB instead of 151–172). JSON and
  text are byte-identical on 3,783 files. A damaged member keeps up to
  32 KiB more of its text before the error.

- **An absent number attribute costs nothing.** A number read from an
  attribute that is not there (a run of spaces with no count, a list
  level with no start value) made an error value each time. On 2,457 ODT
  files, 591 MB allocated becomes 558 MB; ODS 2,578 to 2,540 MB, ODP 66
  to 62 MB. JSON and text are byte-identical on 3,783 files.

- **A document's styles are reused for the next.** The style set's
  maps, emptied, keep their room; its styles and list styles come from
  slabs kept with it; the chain of a style's parents is walked without a
  map. On 2,457 ODT files, 981 MB allocated becomes 637 MB, and 24
  workers take 0.28–0.30 s instead of 0.34–0.36 s, for a peak of 140–172
  MB instead of 117–132. One worker: 2.05–2.15 s instead of 2.18–2.24 s.
  ODS allocates 2% less and ODP 15% less. JSON and text are
  byte-identical on 3,783 ODT, ODS and ODP files.

- **Spreadsheets allocate a quarter of what they did.** On 1,265 ODS
  files from Common Crawl (90 MB), reading every file allocates 3.1 GB
  instead of 11.3 GB, one worker takes 4.8 s instead of 7.6 s, and 24
  workers 0.81 s instead of 1.76 s (the garbage collector held the
  workers back). A row's cells and a cell's blocks are read into buffers
  kept for the next, paragraphs reuse theirs, a cell of one plain
  paragraph keeps its text as it is, an absent repetition attribute no
  longer makes an error value, and the column runs of a band are merged
  as they are read. ODT allocates 10% less. The JSON and text are
  byte-identical on 3,783 ODT, ODS and ODP files, with default options
  and with cells and spans asked for.
- **XML windows are reused across documents.** A stream's scanner gives
  its window (4 to 64 KiB) back when the stream is read, for the next
  stream of this document or another, instead of each stream allocating
  one. ODT allocates 22% less (1,260 to 981 MB on 2,457 files); 24
  workers on ODT take 0.33 s instead of 0.37 s. A scanner reset for a new
  stream no longer shows the last stream's token until it reads one.
  Output byte-identical on the 3,783 files.

## v0.2.0 (2026-11-23)

- **Shared warning codes** (go-fast-core v0.1.2), as every go-fast
  library raises them: `odf.unread_content` is `input.unread_content`,
  `odf.part_damaged` is `input.stream_damaged`, `odf.region_split` is
  `table.region_split`, `odf.formula_no_value` is
  `table.formula_no_value`, and `odf.control_characters_removed` is
  `text.control_characters_removed`. The JSON code strings change; the Go
  names are deprecated and have the new values. The control-character
  messages say what their number counts.
- **`input.decrypted`** (info) on a decrypted package, beside
  `Metadata.Encrypted`, naming the cipher and key derivation ("AES-256-CBC
  with a key by PBKDF2 at 100000 iterations").
- Requires go-fast-core v0.1.2.

## v0.1.3 (2026-11-22)

- The bound on names and labels that reach the output (slide names from
  titles, sheet and table names, embedded documents' names, authors,
  field names, anchors, axis titles, ...) is raised from 512 bytes to
  4 KiB: 512 bytes held only some 170 characters of a script of three
  bytes, and ordinary titles reached it. Past 4 KiB a name is cut where
  a character starts (it was cut mid-character, the pieces written as
  U+FFFD) and `limit.exceeded` is raised as before; addresses and cell
  values cut at their own bounds are cut the same way.
- Spaces past 65,536 asked for by one `text:s` are `limit.exceeded`,
  once per part with the count; they were left out silently.

## v0.1.2 (2026-11-22)

Every fixed bound that cuts what would appear in the output is now
`limit.exceeded`, severity error, once per bound per part with a count,
as the series' rule ("Bounded input") asks.

- Metadata values cut at 64 KiB, and keywords and user-defined
  properties past 256, are `limit.exceeded` on the document; they were
  `odf.property_truncated`, severity warning, which is no longer raised
  (`WarnPropertyTruncated` is kept, deprecated).
- Names and labels cut at 512 bytes that were cut silently are now
  reported, with the labels reported before, in one warning per part:
  the metadata's language, generator, author names and property names;
  the manifest's media types (on the document); the authors and dates of
  comments and deletions; paragraph anchors; list and heading labels
  from list styles; names of sheets, slides (and slide names taken from
  their titles), tables, charts and chart classes, user fields, form
  controls and their kinds, drop-down fields, named ranges and
  validations; the member names of embedded documents; the IDs of
  pictures missing from the package. A label is counted only where what
  holds it is given. The message now reads "names and labels longer than
  512 bytes were cut there"; "link addresses" now reads "addresses", and
  includes the metadata's template address.
- A picture held in a flat file in more than 64 MiB of base64 is
  `limit.exceeded` on its part; it was `odf.unread_content`, which still
  covers content of kinds this version does not read.

## v0.1.1 (2026-11-22)

- Built on go-fast-core v0.1.1: a part or document keeps at most 1,000
  warnings, and the rest are counted in one `warnings.omitted` warning.
- The OpenOffice.org 1 formats other than sxw (sxc, sxi, sxd, sxm, sxg
  and the templates stw, stc, sti, std) give `ErrUnsupported`; they were
  reported as an empty odt. A package whose media type is not
  OpenDocument's (or is missing) and whose `content.xml` is read and has
  no OpenDocument body gives `ErrUnsupported`; it was reported as an
  empty odt. One whose `content.xml` cannot be read as far as a body
  (damaged, cut short, not XML) is still read as a damaged text
  document, with its warning.
- Fixed bounds that left content out without saying so now raise
  `limit.exceeded` (severity error), once per bound on the part
  concerned, with how much was left out: table cells past column 16,384
  of a text document's table and repetitions of its rows past 2^20;
  cells past column 65,536 and rows past row 2^24 of a sheet; formula
  text and StarMath source past 64 KiB; embedded documents past 4,096
  (neither extracted nor listed); a chart's table past 16,384 rows or
  1,024 columns, or a chart cell past 64 KiB; form controls past 16,384;
  a list box's options and a drop-down field's values past 4,096;
  content validations past 16,384 (on the document); note citations,
  list and heading numbers and axis titles past 512 bytes; link
  addresses past 8 KiB; lists that continue one whose identifier or
  style name was not remembered (past 16,384 of each). What a bound
  leaves out of a master page's own content is said on each slide that
  shows it, merged with the slide's own warning for that bound; an
  embedded document or picture it leaves out is said once, on the
  document. Repeated cells are counted for every copy given.
- A sheet's rows are counted up to the sheet's bound (2^24), not 2^20:
  a row repeated more than 2^20 times no longer moves the rows after it
  to wrong addresses.
- A cell's stored value given as its text, and its formula under
  `Options.Cells`, are kept up to 64 KiB (with `limit.exceeded` past it);
  they were cut at 512 bytes.
- A StarMath source over 64 KiB is kept up to 64 KiB; it was dropped,
  and with it the formula block when the MathML gave no text. A StarMath
  source longer than the scanner's buffer was not recognised as one.
- A chart cell over 64 KiB is cut there; it was cut to 512 bytes.
- A picture held in a flat file, or the data of one in a package, that
  `MaxDecodedBytes` cannot hold raises `limit.exceeded`; the picture's
  block was given empty without a warning.
- More styles than are read (65,536) and more manifest entries than are
  read (131,072) are `limit.exceeded`, severity error, on the document;
  they were `odf.part_damaged`, severity warning.
- Of the slides left without their master page's text past the bound on
  repeated blocks, each still says so; the first now gives the number of
  slides.
- Argon2id key derivation looks at the context every 1,024 blocks, not
  once per segment, so that cancellation is prompt.

## v0.1.0 (2026-11-21)

The first release. Built on go-fast-core v0.1.0, schema 0.2.

- Reads OpenDocument text documents (odt, ott, odm, otm, oth),
  spreadsheets (ods, ots) and presentations (odp, otp), and the flat XML
  forms fodt, fods and fodp. The format is decided from the file, never
  from its name. Drawings, charts, formulas, images and databases as
  documents in their own right, and sxw, give `ErrUnsupported`.
- Decrypts encrypted packages with `Options.Password`: AES-CBC with
  PBKDF2 (ODF 1.2, 1.3), ODF 1.4's encrypted package (AES-GCM with
  Argon2id), and Blowfish CFB (ODF 1.0, 1.1). The key-derivation work a
  manifest may ask for is capped.
- Parts: a text document is one `body` part; a spreadsheet one `sheet`
  part per sheet, its used regions as tables; a presentation one `slide`
  part per slide, with master-page text and speaker notes. Values the
  file keeps and never shows go to a last `stored` part. Embedded
  formulas and charts become blocks, form controls paragraphs, and other
  embedded documents are handed to `Options.Child`.
- `Display` records only what the file declares: `hidden` and `no_ink`.
- The command `gofastodf` prints JSON, Markdown or text. Flags:
  `-format`, `-parts`, `-images`, `-password`, `-spans`, `-cells`,
  `-furniture`, `-stored[=kinds]`, `-part-markers`, `-children`,
  `-exclude-display[=reasons]`, `-max-cells`, `-max-decoded-bytes`,
  `-max-text-bytes`, `-o`, `-quiet`, `-version`.

## Before v0.1.0

Development history, newest first. Nothing was released before v0.1.0.

### Core v0.1.0

- go-fast-core pinned at its v0.1.0 tag. Nothing changes here: since
  `4499357` core changed documentation, and `TextBudget.Take` now takes a
  negative amount as 0, which this library never passes.

### Core 4499357: closed value sets, shared render flags

- go-fast-core pinned at `4499357`: stored kinds, note types and roles
  are closed sets that `Validate` checks; this library writes only core's
  values and passes.
- Command: the render flags are core's `AddRenderFlags`; their names,
  values and errors are unchanged, and `-stored`'s help text gives core's
  examples.

### Core d4cd8e2

- go-fast-core pinned at `d4cd8e2`: `Validate` now rejects an inferred
  `thematic_break`; this library emits only declared ones and passes.

### Changed: no inferred thematic break

- A `thematic_break` is emitted only where the file declares one: an
  empty paragraph of the body in LibreOffice's "Horizontal Line" style
  (or one inheriting from it), now with `Origin` `native` (was
  `inferred`).
- Removed: an empty paragraph with only a bottom border no longer
  becomes a break; it is a border and gives no block. The adjacency
  check that took a break back when the next paragraph shared its
  border, and the paragraph-border reading only it used, are gone.
- The "Horizontal Line" break is now read wherever paragraphs are read,
  not only in the body: list items, frames and text boxes, shapes,
  presentation and drawing text, headers and footers (the break goes
  with the header's or footer's blocks), footnotes and endnotes (the
  break follows the note block, whose text cannot hold it). Not in table
  cells, whose paragraphs become the cell's text, nor in comments, speaker
  notes or tracked deletions, which are not the document's text: there
  the empty paragraph is left out as before.
  Headings in that style are not breaks.

### Changed: stored kinds

- Pins go-fast-core `ebecf3c` (`RenderOptions.StoredKinds`,
  `StoredKindNames`, and the `Validate` rule that every `type=field` note
  carries `stored=field_code`).
- Conditional-text field notes (condition and both values) carry
  `stored=field_code`: Markdown and text show the field's current value
  and leave the condition out unless stored data is asked for.
- Command: `-stored[=kinds]`, as `COMMAND_FLAGS.md`: alone, `=true` or
  `=all` for every kind, `=false` or `=` for none, `=k1,k2` (or `+`) for
  those kinds; an unknown kind is an error listing the kinds, exit 2.

### Added: sheets and slides

- `odf.formula_no_value` (info): a sheet's cells that hold a formula and
  no stored result (no `office:*value` attribute, no text) are counted,
  one warning per sheet, worded as go-fast-ooxml's
  `ooxml.formula_no_value`. The formulas stay in `Table.Cells`.
- ods header rows: `table:table-header-rows` (print titles) give a
  region's `HeaderRows` when they are its first rows; a region exactly
  equal to a declared `table:database-range` with a header (the default)
  gets `HeaderRows: 1` and `Origin` `native` (was `inferred`).
- odp master-page text: shapes of a used `style:master-page` that are not
  placeholders are given on every slide that uses the master and shows
  its objects (`presentation:background-objects-visible`, followed
  through the drawing-page style's parents), before the notes, as
  `header` (upper half) or `footer` (lower half), as go-fast-ooxml does.
  A hidden slide's copy is hidden with it. The copies are bounded at
  2^20 blocks over a presentation, each charged to the text budget; a
  slide past the bound gets `limit.exceeded`.

### Changed: decryption limits

- Argon2id is capped at 256 MiB of memory per key (was 1 GiB), memory
  times passes at 1 GiB per key (was 4 GiB) and 2 GiB per package (was
  8 GiB). LibreOffice's 64 MiB, 3 passes, 4 lanes is well within.
- An encrypted member that the archive also compresses is inflated no
  further than the size of the package; past it, `ErrMalformed`, before
  any decryption. Stored encrypted members, which writers produce, are
  read as before.
- ODF 1.4's inner package is capped at `Options.Limits.MaxInputBytes`
  (core's default when unset), counted as it is inflated; past it,
  `ErrLimitExceeded`. Its members share the outer package's
  key-derivation caps instead of having their own.

### Added: decryption

- Packages encrypted with AES-CBC and PBKDF2 (SHA-1 or SHA-256 start
  key; `SHA1/1K` or `sha256-1k` checksum) are decrypted with
  `Options.Password`; a password that does not match gives
  `ErrWrongPassword`, none still `ErrPasswordRequired`.
- ODF 1.4's `encrypted-package` (AES-GCM, Argon2id) is decrypted and read
  as the package it holds. `internal/argon2` implements Argon2id and
  BLAKE2b from RFC 9106 and RFC 7693, tested on their vectors.
- Caps on the key-derivation work a manifest may ask for (PBKDF2
  iterations; Argon2 memory, passes, lanes): over one gives
  `ErrLimitExceeded`. Decrypted members are inflated within the decode
  budget.
- `Metadata.Encrypted` is set on every decrypted document.
- `testdata/encrypted`: LibreOffice 26.8 files, password `go-fast`.
- Blowfish CFB (ODF 1.0, 1.1) is decrypted: `internal/blowfish`, its
  tables computed from pi with `math/big`, tested on Schneier's vectors.

### Added: embedded documents in the command

- Pins go-fast-core `787b056` (`RenderOptions.Children`).
- `cmd/gofastodf` sets `Options.Child`: embedded objects and documents of
  the OpenDocument media types this library reads are extracted with it,
  bounded by core's depth limit; anything else is `ErrUnsupported` and
  listed unread.
- Flag `-children` (default true): in Markdown and text, embedded
  documents follow, each after a line naming it; `-children=false` leaves
  them out.

### Changed: declared, not judged

- Pins go-fast-core `05bbddb`, schema 0.2. Blocks, spans, table regions
  and parts carry `Display` with only what the file declares: `hidden`
  (`text:display="none"` in styles and fields, hidden sections,
  paragraphs and conditional text the file records as hidden, collapsed
  and filtered rows and columns, sheets with `table:display="false"`,
  hidden slides, frames, shapes and layers with `draw:display="none"`,
  headers and footers switched off) and `no_ink` (`loext:opacity` 0 on a
  definite colour).
- Everything is extracted; characters are kept as written, zero-width and
  bidirectional controls and tag characters included.
- A form control placed by a `draw:control` declared `draw:display="none"`
  (or on a layer so declared) gives `hidden` paragraphs; `form:hidden` and
  unplaced controls stay in the stored part as `form_field`, password
  fields keep their value, all with no reason.
- Filtered rows and LibreOffice's cached copies of linked sheets are now
  reported `hidden`.
- Command: `-exclude-hidden` became `-exclude-display[=reasons]`
  (`hidden`, `no_ink`, `all`; `unknown` is an error); `-stored` added;
  the render flags and their help text follow the series' shared table.
  `text.hidden` is no longer echoed to standard error.

### Removed

- The checks that judged visibility, kept only as history here: the
  low-contrast check with all background resolution, the tiny-text check
  with font-size and text-scale resolution, the `transparent` and
  `invisible_chars` flags, core's outlier rule as applied here, the
  `text.hidden` and `text.unshown_outlier` warnings, `HiddenChecked`, the
  link-cache-sheet exemption, and the reading of a "literally true"
  condition as hidden.
- `after_end` does not apply to OpenDocument and is not produced.

### Added: earlier phases

- Phase 1: package reading with zip limits, recovery, mimetype and
  manifest; encrypted packages detected (`ErrPasswordRequired`,
  `ErrUnsupported`); metadata; text documents (headings, lists, tables
  with merges, sections, frames, images, notes, comments, tracked
  deletions, fields, headers and footers); the stored part for user
  fields; limits, warnings, fuzz targets.
- Phase 2: spreadsheets (sheets as parts, used regions, merges, repeats
  bounded, cell formulas, types and values, validations, annotations,
  named and database ranges), presentations (slides, speaker notes,
  footers), flat XML files, and the command `gofastodf` printing JSON,
  Markdown or text.
- Run 3: thematic breaks; embedded formulas (MathML to plain text, the
  StarMath source kept), charts as tables, other objects and OLE handed
  to `ExtractChild`; form controls and their values.
- Runs 4 and 5: bounds on paragraphs inside paragraphs, overlapping
  merges and sheet cells; a corpus test and benchmarks. The visibility
  checks added then were removed by the change above.
