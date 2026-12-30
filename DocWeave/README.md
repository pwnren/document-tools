# DocWeave

A self-hosted Go document-formatting application for creating consistently styled, printable research papers. The original theme recreates the teal, gold, navy and serif typography of the *Battle for the Human Soul* research collection. It formats your existing writing; it does not invent research, rewrite sentences, or generate citations.

## Debian / Ubuntu installation

Open a terminal in the extracted DocWeave folder:

```bash
chmod +x install-debian.sh run.sh
./install-debian.sh
./run.sh
```

Open **http://127.0.0.1:8765** in your browser. Stop the app with Ctrl+C in the terminal. The service listens on loopback only and does not need an account. Use files from sources you trust; do not expose the service to the internet.

For the older binary Word format (.doc), install with `./install-debian.sh --legacy-doc`, or install `libreoffice-writer` separately.

Manual setup:
```bash
sudo apt install golang-go pandoc python3 python3-reportlab python3-pil fonts-dejavu-core
go build -trimpath -o docweave .
./docweave --serve
```

Requires Go 1.20+ (the Go language compiler, not the Debian package named "go"), Pandoc 2.17+ recommended (tested rendering with 3.1.11.1), Python 3, ReportLab 3.6+ and DejaVu fonts. No external Go modules. No AI/API keys. The Python renderer and HTML UI are embedded into the Go binary, but Pandoc/Python/ReportLab must be installed on the machine.

## Workflow

1. Upload a file or choose **Write / paste** to write and edit Markdown in the interface.
2. Enter the paper title, subtitle, author, date, and collection label. Leave title empty for automatic detection. Source metadata supplies blank title/subtitle/author/date fields.
3. Select a preset or choose four individual colors: title, headings, body and accent.
4. Adjust font, font sizes, line spacing, margin, page size, alignment, optional cover, section page breaks, header/footer and page numbering.
5. Generate the PDF preview and download it. Changes apply to a new generation, not the original document.
6. Export settings to JSON and import them for subsequent papers. If the title is set, clear it for a different paper.

### Source formats

- TXT (UTF-8): common research headings are inferred; blank lines separate paragraphs. For precise formatting use Markdown (.md).
- DOCX and ODT: Pandoc imports headings, paragraphs, lists, supported tables, images embedded in the source, links and notes.
- RTF, HTML, Markdown, reStructuredText, Org, EPUB: imported via Pandoc.
- DOC: first converted to DOCX by LibreOffice then imported.

For uploaded documents, edit the source using your regular word processor. The paste/write mode is an editable Markdown document, not a WYSIWYG editor for an uploaded Word file. A PDF is newly typeset; source page boundaries, fonts and arbitrary styling are not copied exactly.

### Page and section control

- `[PAGE BREAK]` or `[PAGEBREAK]` on a line by itself, surrounded by blank lines, forces a new page within the body.
- Use the separate title page toggle, or start major sections on new pages.
- Header/footer support `{series}`, `{date}`, and `{title}` placeholders.
- Print on US Letter, A4 or US Legal paper.
- Blank title metadata triggers filename fallback if no plausible title is detected. For best results use a document Title style or Markdown metadata.
- For printed heading structure, use Word's Heading styles or Markdown `##`/ `###`. The source text remains yours.

### Markdown sample

```markdown
# My Research Paper

## Abstract

This is my research. **Important terms** and *emphasis* remain formatted.

## Biblical foundations

> A quotation or reflection.

[PAGE BREAK]

## Conclusion

My conclusion.

## References

- A citation as supplied in the source.
```

See examples/research-paper.md and examples/research-paper.docx.

## Command line

```bash
./docweave --input examples/research-paper.docx --output paper.pdf
./docweave --input notes.txt --output notes.pdf --title "My Research" --date "January 2027" --heading-color '#85394b' --title-color '#4d2030' --accent-color '#bd8b62' --paper a4 --body-size 12 --cover
./docweave --input chapter.docx --output chapter.pdf --config docweave-settings.json
./docweave --help
```

Exported JSON settings override command-line layout options when provided. Omit --output to create a new file next to the input with suffix _formatted.pdf. Existing PDFs are never overwritten. For a folder of DOCX files, after exporting your chosen settings (with an empty title), use:

```bash
mkdir -p formatted
for f in manuscripts/*.docx; do
  [ -f "$f" ] || continue
  ./docweave --input "$f" --output "formatted/$(basename "${f%.docx}").pdf" --config docweave-settings.json
done
```

## Limitations

Complex Word shapes, smart art, fields, tracked changes, text boxes, exact original pagination, advanced table merging, and unsupported image types may not survive import or may be simplified. Inline pictures are placed as figures when possible. Remote images are not rendered; external image files referenced by text/HTML are not imported. Embedded DOCX/ODT/EPUB images supported by Pillow are extracted and displayed. Math may be displayed as literal source notation. Hyperlinks have visual link text; Word notes become endnotes. Table columns are equally sized. Local fonts are DejaVu serif, sans or mono, and other scripts may require a different font. Check the actual PDF for completeness before publishing. A very large or highly complex document may need to be split into several papers.

The application is written in Go for its CLI, local web server, import and conversion orchestration. It invokes Pandoc and a bundled Python/ReportLab PDF renderer to match the prior papers. It does not upload documents as part of its own processing; Pandoc and LibreOffice handle third-party input, so trust the files you convert and consider disconnecting the network when processing sensitive documents.

## Tests

```bash
go test ./...
```

The sample PDF was produced and visually inspected using the actual Pandoc DOCX import and ReportLab rendering pipeline. The alternate palette, A4 title page, embedded image, and endnote were tested. The Go compiler is unavailable in the creation environment, so the Go executable and end-to-end local interface have not been compiled or runtime-tested there. Build and run the tests on Debian before using it for important documents.
