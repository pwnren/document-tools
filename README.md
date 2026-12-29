# PDF Toolkit

Local PDF operations with a Go web server and an offline pdf processing engine.

![PDF Toolkit Screenshot](pdftoolkit.png)

## Features

- Merge PDFs in the selected order.
- Extract, duplicate or reorder pages using ranges such as `1,4-6,2` or `8-1`.
- Split into individual pages or page groups and download a ZIP.
- Rotate selected pages by 90°, 180° or 270°.
- Lossless content-stream optimization (output is not guaranteed to be smaller).
- Add a clickable text-note annotation at chosen page coordinates.
- Inspect document metadata/page counts and extract selectable text.
- Drag-and-drop, source preview, output preview and download.

## Workflow

Select an operation, add PDF files, arrange their order if merging, and enter the operation settings. Inspect files to check page count and dimensions. Preview the result and download it. Input files are never overwritten.

The Go server calls a local Python 3 / pypdf engine; no cloud processing. Installer creates a project-local virtual environment. Limits: 20 input files, 128 MiB combined, 3,000 pages, 180 MiB result, four-minute job timeout. Password-protected PDFs and OCR are not supported. Digital signatures, complex forms, interactive content and bookmarks may not survive rewriting. Annotation coordinates are PDF points, not pixels. Optimization is lossless and does not downsample images. Use trusted documents and keep originals.
## Linux (Debian / Ubuntu)

```bash
chmod +x install-debian.sh run.sh
./install-debian.sh
```

After installation, run `./run.sh`. Use `./install-debian.sh --no-launch` to install without launching. Do not run the scripts with sudo; the installer requests elevated access only for apt packages.

## Windows 10 / 11

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\install-windows.ps1
```

For later launches:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\run.ps1
```

Use `-NoLaunch` to install only. The execution-policy setting applies to the launched PowerShell process only. The installer uses winget for missing dependencies and requires internet access. Follow any package prompts.

The launcher confirms the HTTP server responds, then opens Chrome (or another available browser). Keep the terminal open; Ctrl+C stops the service. On Linux set `FORGE_BROWSER=firefox ./run.sh` to choose a browser, or `./run.sh --no-browser` to avoid opening one. On Windows use `-NoBrowser` with run.ps1 to avoid opening one. If no browser tab appears, open the address manually. Linux browser errors are written to the project-specific browser log in `~/.local/state/`.

## Privacy

The service binds to 127.0.0.1; no external upload or accounts. Files are held in a temporary working directory for each request, which is removed when the request completes under normal operation. Downloads are saved by your browser. Temporary files may remain if the process is killed mid-operation; do not process untrusted documents or expose the service to the internet.

## Development

Go 1.20+ is required. There are no third-party Go modules. Frontend assets are embedded in the compiled Go binary. Build and test with:

```bash
go test ./...
go build -trimpath .
```

PDF operations also require Python and pypdf 5–6 (handled by the installer).

This is an initial release for local use and evaluation. The PDF engine and launcher logic were tested with sample data; full native Go compilation and direct Windows/GUI execution were not available in the creation environment. The included Go tests run during installation.
