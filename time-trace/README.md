# TimeTrace

A chronological organizer for personal milestones, projects and research timelines.

![TimeTrace Application](timetrace.png)

Local URL: **http://127.0.0.1:8790**

## Features

- Interactive chronological timeline grouped by year.
- Day-, month- and year-level dates; optional date ranges.
- Categories, tags, locations, references, notes and attachments.
- Search, category filtering, printable timeline, CSV/JSON export and import.
- Full ZIP backups including original images and documents.

## Workflow

Create an event using YYYY, YYYY-MM or YYYY-MM-DD. An optional end date shows a range; the original date precision is preserved. Add notes and attachments, filter by category, and select Print view to print or save the filtered timeline through your browser's PDF printer. Use the data page for exports and backups.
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
### Upgrading from TimelineForge

TimeTrace uses a new default data directory. If you already have records, stop both apps and back up your existing data. Copy your old data directory to the new one **only if the new directory does not exist**.

- Linux: `~/.config/TimelineForge` → `~/.config/TimeTrace`
- Windows: `%APPDATA%\TimelineForge` → `%APPDATA%\TimeTrace`

Alternatively, start the new binary with `-data` pointing to your existing directory. Do not run both apps against the same data directory or port at the same time.

## Development

Go 1.20+ is required. There are no third-party Go modules. Frontend assets are embedded in the compiled Go binary. Build and test with:

```bash
go test ./...
go build -trimpath .
```

This is an initial release for local use and evaluation. The PDF engine and launcher logic were tested with sample data; full native Go compilation and direct Windows/GUI execution were not available in the creation environment. The included Go tests run during installation.

For later launches:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\run.ps1
```

Use `-NoLaunch` to install only. The execution-policy setting applies to the launched PowerShell process only. The installer uses winget for missing dependencies and requires internet access. Follow any package prompts.

The launcher confirms the HTTP server responds, then opens Chrome (or another available browser). Keep the terminal open; Ctrl+C stops the service. On Linux set `TIMETRACE_BROWSER=firefox ./run.sh` to choose a browser, or `./run.sh --no-browser` to avoid opening one. On Windows use `-NoBrowser` with run.ps1 to avoid opening one. If no browser tab appears, open the address manually. Linux browser errors are written to the project-specific browser log in `~/.local/state/`.

## Data and backup

Data is stored under the current user's configuration directory (typically `~/.config/TimeTrace` on Linux and `%APPDATA%\TimeTrace` on Windows). The exact path is shown in the application's Data & backups page and the terminal. Files are private to the host account, but not encrypted by the application.

Export JSON/CSV for metadata only, or download the complete ZIP for records and attachments. Import adds records rather than replacing existing records. To restore a complete ZIP, stop the application and extract it into an empty directory, then start the binary with `-data /path/to/restored-folder`. Back up existing data before replacing it.

