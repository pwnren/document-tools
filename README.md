# image-to-pdf
Lightweight, offline image-to-PDF converter written in Go, featuring a graphical interface, multi-image page layouts, custom save locations, and cross-platform Linux and Windows support.
# Image to PDF

A lightweight, local image-to-PDF converter written in Go. Merge photographs, screenshots and scanned documents into a single printable PDF, or create individual PDFs.

Designed for **Linux (including Debian and KDE Plasma)** and **Windows**, with a browser based graphical interface and a command-line interface. Conversion runs on your computer; images are not uploaded to an external conversion service.

## Features

- Drag and drop or browse for images.
- Reorder or remove images before converting.
- Combine images into one PDF or export individual PDFs in a ZIP archive.
- Place **1, 2 or 4 images per page**.
- Stack two images vertically or arrange them side by side.
- Arrange four images in a 2 × 2 grid.
- Select US Letter, A4 or a page sized to fit the image layout.
- Choose automatic, portrait or landscape orientation.
- Adjust printable margins.
- Browse for an output folder and filename using **Save As**.
- Save directly to a chosen location or use browser downloads.
- Protect existing files from accidental overwriting.
- Preserve image aspect ratios and pixel dimensions without cropping
### Options

| Flag | Description |
| --- | --- |
| `-gui` | Open the graphical interface |
| `-o <path>` | Output PDF path or output folder in separate mode |
| `-separate` | Create individual PDFs |
| `-per-page 1\|2\|4` | Images per combined PDF page |
| `-layout vertical\|horizontal` | Arrangement of two images or a final pair |
| `-page letter\|a4\|image` | Page size |
| `-orientation auto\|portrait\|landscape` | Page orientation except in fit-to-image mode |
| `-margin <points>` | Margin in points (default 24; 72 points = 1 inch) |
| `-self-test` | Run local smoke tests |
| `-h` | Show usage |
.
- Launch from a desktop icon or terminal.
- Run built-in PDF generation, layout and Save As smoke tests.

## Supported formats

| Format | Support |
| --- | --- |
| JPEG / JPG | Built in |
| PNG | Built in |
| GIF | Built in (first frame) |
| WebP | ImageMagick required |
| BMP | ImageMagick required |
| TIFF / TIF | ImageMagick required (first page) |

The PDF writer uses lossless compressed RGB image data. Transparency is rendered on white. The native JPEG decoder does not automatically apply EXIF rotation.

## Requirements

- Go 1.18 or newer to build the program.
- A modern browser for the graphical interface.
- ImageMagick for WebP, BMP and TIFF.
- On Linux, KDialog (KDE Plasma) or Zenity for the native Save As dialog.
- On Windows, Windows PowerShell for the native Save As dialog and optional launcher.

The Go application uses the standard library and does not require third-party Go modules. After dependencies are installed, it can run offline.

## Linux installation (Debian / Ubuntu)

Open a terminal in the downloaded project folder.

### 1. Install dependencies

For KDE Plasma:

```bash
sudo apt update
sudo apt install golang-go imagemagick kdialog
```

For GNOME or desktops using Zenity, install `zenity` instead of `kdialog`.

### 2. Build and launch

```bash
go build -o image-to-pdf image_to_pdf_v3.go
./image-to-pdf
```

The application opens in your default browser. If necessary, copy the local URL printed in the terminal.

### 3. Optional desktop shortcut

```bash
bash ./install-image-to-pdf-icon.sh "$(pwd)/image-to-pdf"
```

The installer copies the executable to `~/.local/bin/image-to-pdf`, adds a desktop icon, and creates an application menu entry.

To launch from CLI after installing the shortcut:

```bash
~/.local/bin/image-to-pdf
```

You can pin the application to the KDE task manager from the application menu. Keep the underlying terminal open during conversion.

## Windows installation

### 1. Install dependencies

- Download and install [Go](https://go.dev/dl/).
- For WebP, BMP and TIFF, install [ImageMagick](https://imagemagick.org/script/download.php#windows). Ensure `magick.exe` is on your PATH.

Open a new PowerShell window and verify:

```powershell
go version
magick -version
```

ImageMagick is optional for PNG, JPG and GIF.

### 2. Run the PowerShell launcher

Put `image_to_pdf_v3.go` and `run-windows.ps1` in the same directory. Open PowerShell in that directory.

```powershell
.\run-windows.ps1
```

The script automatically builds `bin\image-to-pdf.exe` when needed, then opens the browser interface.

If Windows blocks the downloaded script, review the source first. Unblock only that file and use a process-scoped execution policy:

```powershell
Unblock-File -LiteralPath .\run-windows.ps1
powershell.exe -NoProfile -ExecutionPolicy RemoteSigned -File .\run-windows.ps1
```

Do not change the machine-wide execution policy.

Additional launcher options:

```powershell
.\run-windows.ps1 -BuildOnly
.\run-windows.ps1 -Rebuild
.\run-windows.ps1 -SelfTest
```

### 3. Manual build (optional)

```powershell
go build -o .\image-to-pdf.exe .\image_to_pdf_v3.go
.\image-to-pdf.exe
```

Keep the PowerShell window open while using the graphical interface. Press **Ctrl+C** to stop it.

## How to use the graphical interface

1. Select or drop the images you want to convert.
2. Use the up and down buttons to reorder the images.
3. Select **One PDF** or **Individual PDFs (ZIP)**.
4. Choose **1, 2 or 4 images per page**.
5. Set the layout, page size, orientation and margins.
6. Click **Browse** next to **Convert to PDF**, then choose a folder and filename.
7. Click **Convert to PDF** (or **Convert to ZIP** in separate mode).

With Save As filled in, the result is saved directly to the selected location. You can also enter a full destination path manually. Leave the field blank to use the browser's download behavior.

Existing files are not overwritten; select a different filename if one already exists.

## Command-line examples

Flags must be placed before the image or folder paths.

### Linux

Combine an entire folder of images:

```bash
./image-to-pdf -o combined.pdf ~/Pictures
```

Place two images side by side on one page:

```bash
./image-to-pdf -per-page 2 -layout horizontal -o combined.pdf photo1.webp photo2.png
```

Stack two images on each page:

```bash
./image-to-pdf -per-page 2 -layout vertical -o stacked.pdf ~/Pictures
```

Four images per A4 page:

```bash
./image-to-pdf -per-page 4 -page a4 -o grid.pdf ~/Pictures
```

Create an individual PDF for every image:

```bash
./image-to-pdf -separate -o PDFs ~/Pictures
```

### Windows PowerShell

If you build using the PowerShell launcher:

```powershell
.\bin\image-to-pdf.exe -per-page 2 -layout horizontal -o combined.pdf photo1.webp photo2.png
.\bin\image-to-pdf.exe -per-page 4 -page a4 -o grid.pdf "$HOME\Pictures"
.\bin\image-to-pdf.exe -separate -o PDFs "$HOME\Pictures"
```

If you manually built `image-to-pdf.exe` in the project folder, use `.\image-to-pdf.exe` instead.

Explicit image paths retain the supplied order. Folder contents are collected alphabetically; subdirectories are not searched.

## Architecture and privacy

```text
Image selection / drag and drop
              |
              v
Local browser interface (127.0.0.1)
              |
              v
Go HTTP server and image decoder
              |
              v
Image layout + PDF writer
              |
              v
Save As destination or browser download
```

- The graphical server listens only on the loopback interface and uses a random local URL.
- JPEG, PNG and GIF use Go's standard library; additional formats use locally installed ImageMagick.
- No accounts, cloud conversion APIs or external services are required.
- Temporary upload and conversion files are removed when a conversion request finishes.
- Existing output files are protected from overwriting.

Use trusted source images and keep Go, your browser and ImageMagick updated.

## Limits and troubleshooting

- Up to 200 images per job; each input file may be up to 64 MiB.
- The graphical interface accepts up to approximately 250 MiB of image data per job (server request limit: 256 MiB).
- Images are limited to 40 million pixels and 32,000 pixels on either side.
- Animated GIFs and multi-page TIFF files use their first frame or page.
- If WebP, BMP or TIFF conversion fails, verify ImageMagick with `magick -version`.
- If Browse fails on Linux, install `kdialog` or `zenity`, or enter an absolute path manually.
- If the browser interface does not open, open the local URL printed in the terminal.
- PDF output may be large because image pixels are preserved without aggressive downsampling.
- If a rebuild fails on Windows because the executable is in use, close the application and try again.
- On macOS, manual Save As paths or browser downloads can be used; a native Browse dialog is not implemented.

## Self-test

On Linux:

```bash
./image-to-pdf -self-test
```

On Windows:

```powershell
.\run-windows.ps1 -SelfTest
```

The smoke test covers 1, 2 and 4 images per page, both two-image layouts, odd image counts, page bounds, PDF cross-reference offsets, and Save As filename validation and overwrite protection.

**Validation status:** Browser-interface logic, independent layout calculations and the Linux desktop-install script were checked in the development workspace. Go, PowerShell and native desktop file choosers were unavailable there. Build and run the supplied self-test locally before distributing or relying on the application.
