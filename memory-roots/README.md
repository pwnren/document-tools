# MemoryRoots

A private, offline-first guided memory journal for reconstructing life events, reflections, and personal testimony one detail at a time. Built in Go with an embedded browser interface (HTML/CSS/JavaScript) and no required third-party Go dependencies. LibreOffice Writer is optional for legacy DOC and PDF export.

## Screenshots

![MemoryRoots screenshot 1](./memroots1.png)

![MemoryRoots screenshot 2](./2.png)

![MemoryRoots screenshot 3](./3.png)

![MemoryRoots screenshot 4](./4.png)

## Quick start

Requires **Go 1.22 or later**. No database server, Node, Python, accounts or API keys are necessary to run the application.

### Debian / Linux
```bash
sudo apt install golang-go
unzip MemoryRoots-Go-v1.1.0.zip
cd MemoryRoots
chmod +x run.sh
./run.sh
```

The application opens a browser at http://127.0.0.1:8791. Press Ctrl+C in the terminal to stop the server. If your distro's Go package is older than 1.22, install a newer Go toolchain first.

### Windows
Install Go from https://go.dev/dl/, extract the ZIP, then double-click **run.bat** or use PowerShell:
```powershell
.\run.ps1
```
If local script execution is restricted, use run.bat instead.

### macOS
Install Go, extract, and run `chmod +x run.sh && ./run.sh`.

### Options
```bash
./run.sh -no-browser -port 8792
./run.sh -data /path/to/private/data
```
Port 0 chooses a free port. Run only one application instance per data directory to avoid concurrent writers. The app binds only to 127.0.0.1.

## Your memory workflow

1. Select **New memory**.
2. Give it a title. If that's all you know, save now.
3. Choose a date precision: unknown, approximate year, range, season (even without a known year), month/year, or exact date.
4. Add any people, place, time clues, what happened, why, how, and sensory cues.
5. Record how you felt then and how you feel now. Add Scripture references and your own interpretation, prayers, and lessons if useful.
6. Record any supporting sources or questions separately. Indicate how confident you are; avoid filling gaps with assumptions.
7. Save. Search, filter, and return whenever you remember more. Mark it **Ready to write** when ready for your testimony or memoir.

The timeline uses approximate dates as best-effort sort keys; a year or season doesn't imply an exact date. Unknown years appear last in chronological views. The year selector shows recorded starting years and can include matching ranges when selected.

## Backup and export

- **Backup** downloads a versioned JSON archive containing all saved memories. Keep a private copy on a second trusted device.
- **Restore / import** merges a previously downloaded backup, skipping duplicate IDs; it will not overwrite existing records. For a complete restore, start with a fresh data directory and import the backup.
- **Export story** opens a format picker and exports all saved records chronologically, with unknown dates last.
- **Export memory** opens the same picker for one saved record. Unsaved edits aren't exported.

| Format | Extension | Requirements |
| --- | --- | --- |
| Microsoft Word | .docx | Built in |
| Legacy Microsoft Word 97–2003 | .doc | LibreOffice Writer |
| LibreOffice Writer / OpenDocument | .odt | Built in |
| PDF | .pdf | LibreOffice Writer |
| Markdown | .md | Built in |
| Plain text | .txt | Built in |

For DOC and PDF exports on Debian, install Writer:
```bash
sudo apt install libreoffice-writer
```
On Windows and macOS, install LibreOffice normally. The app searches PATH and common installation directories. The conversion runs locally with an isolated temporary LibreOffice profile and deletes temporary files afterwards. The exported files themselves are not encrypted. If Writer is not available, DOCX, ODT, Markdown and TXT remain available.

**Updating from v1.0:** Stop the old app, back up your journal, and extract the new source into a fresh folder. Run the launcher again. The default data directory and JSON archive are unchanged; if you previously used a custom `-data` path, use the same path.
- **Delete** removes a memory from the active local archive, not from prior backups.

## Privacy and storage

MemoryRoots has no telemetric services, account, external API, or external assets. All records are stored in a JSON file under the local OS user configuration path:
- Linux: `~/.config/MemoryRoots/memories.json` (or $XDG_CONFIG_HOME)
- Windows: `%APPDATA%\MemoryRoots\memories.json`
- macOS: `~/Library/Application Support/MemoryRoots/memories.json`

Data and files are **not encrypted by the application**. Anyone with access to your OS account, unencrypted backups, or storage may be able to read them. Use OS account protection and disk encryption if needed. Do not expose the local server via a tunnel or proxy. Do not share a backup without reviewing its contents. The app helps organize recollections; it does not verify historical facts or interpret Scripture automatically.

## Development
```bash
go test ./...
go build .
```
The Go tests cover date validation, persistence, basic API CRUD, import, origin checks, and document export structure. A working local LibreOffice installation is needed to exercise the actual DOC/PDF conversions.
