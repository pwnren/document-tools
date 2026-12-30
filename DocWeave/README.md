# DocWeave

A self-hosted Go document formatting application for creating consistently styled, printable research papers. The original theme recreates the teal, gold, navy research collection. It formats your existing writing; it does not invent research, rewrite sentences, or generate citations.

## Debian / Ubuntu installation

![DocWeave Document Editor](docweaveprev.png)

### Document Preview
![DocWeave Document Preview](docweaveprev2.png)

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


