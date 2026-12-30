// Image to PDF — a local, standard-library Go application.
// Build: go build -o image-to-pdf image_to_pdf_v3.go
// No arguments: opens a browser-based local interface.
// For WebP, BMP and TIFF, install ImageMagick (magick or convert on Linux).
package main

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	maxImages = 200
	maxFileBytes = 64 << 20
	maxPixels = 40_000_000
	maxUpload = 256 << 20
)

type settings struct {
	page, orientation string
	margin float64
	perPage int
	arrangement string
}

type source struct {
	path, name string
}

func (s settings) validate() error {
	switch s.page {
	case "letter", "a4", "image":
	default:
		return errors.New("page must be letter, a4, or image")
	}
	switch s.orientation {
	case "auto", "portrait", "landscape":
	default:
		return errors.New("orientation must be auto, portrait, or landscape")
	}
	if s.perPage != 1 && s.perPage != 2 && s.perPage != 4 {
		return errors.New("images per page must be 1, 2, or 4")
	}
	if s.arrangement != "vertical" && s.arrangement != "horizontal" {
		return errors.New("layout must be vertical or horizontal")
	}
	if math.IsNaN(s.margin) || math.IsInf(s.margin, 0) || s.margin < 0 || s.margin > 144 {
		return errors.New("margin must be 0 to 144 points")
	}
	return nil
}

func supported(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".tiff", ".tif":
		return true
	}
	return false
}

// Expand directories alphabetically; keep explicitly supplied files in order.
func collect(args []string) ([]source, error) {
	var result []source
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if info.IsDir() {
			entries, err := os.ReadDir(arg)
			if err != nil { return nil, err }
			sort.SliceStable(entries, func(i, j int) bool {
				return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name())
			})
			for _, e := range entries {
				if !e.IsDir() && supported(e.Name()) {
					result = append(result, source{filepath.Join(arg, e.Name()), e.Name()})
				}
			}
		} else {
			if !supported(arg) { return nil, fmt.Errorf("unsupported image extension: %s", arg) }
			result = append(result, source{arg, filepath.Base(arg)})
		}
	}
	if len(result) == 0 { return nil, errors.New("no supported images found") }
	if len(result) > maxImages { return nil, fmt.Errorf("limit: %d images per job", maxImages) }
	return result, nil
}

func checkDimensions(w, h int) error {
	if w <= 0 || h <= 0 || w > 32000 || h > 32000 || int64(w) > maxPixels/int64(h) {
		return fmt.Errorf("image exceeds the %d-pixel safety limit", maxPixels)
	}
	return nil
}

// Standard JPEG, PNG and GIF are decoded directly, without external packages.
// Other supported formats are normalized to PNG by ImageMagick's first frame.
func readImage(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil { return nil, err }
	defer file.Close()
	st, err := file.Stat()
	if err != nil { return nil, err }
	if !st.Mode().IsRegular() || st.Size() > maxFileBytes {
		return nil, errors.New("image must be a regular file no larger than 64 MiB")
	}
	cfg, _, err := image.DecodeConfig(file)
	if err == nil {
		if err = checkDimensions(cfg.Width, cfg.Height); err != nil { return nil, err }
		if _, err = file.Seek(0, io.SeekStart); err != nil { return nil, err }
		im, _, err := image.Decode(file)
		return im, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".webp", ".bmp", ".tif", ".tiff":
	default:
		return nil, fmt.Errorf("cannot decode image: %w", err)
	}
	magick, err := exec.LookPath("magick")
	if err != nil && runtime.GOOS != "windows" {
		magick, err = exec.LookPath("convert")
	}
	if err != nil {
		return nil, errors.New("WebP/BMP/TIFF support requires ImageMagick (install imagemagick)")
	}
	// Use a generated filename to avoid ImageMagick's special filename syntax.
	dir, err := os.MkdirTemp("", "image-to-pdf-decode-")
	if err != nil { return nil, err }
	defer os.RemoveAll(dir)
	tmpInput := filepath.Join(dir, "source"+ext)
	dst, err := os.Create(tmpInput)
	if err != nil { return nil, err }
	if _, err = file.Seek(0, io.SeekStart); err != nil { dst.Close(); return nil, err }
	_, copyErr := io.Copy(dst, file)
	closeErr := dst.Close()
	if copyErr != nil { return nil, copyErr }
	if closeErr != nil { return nil, closeErr }
	tmpOutput := filepath.Join(dir, "decoded.png")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, magick, "-limit", "memory", "256MiB", "-limit", "map", "512MiB",
		"-limit", "disk", "1GiB", "-limit", "area", "40MP", tmpInput+"[0]",
		"-auto-orient", "-background", "white", "-alpha", "remove", "-alpha", "off", "-strip", "PNG24:"+tmpOutput)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ImageMagick could not decode %s: %v: %s", filepath.Base(path), err, strings.TrimSpace(string(msg)))
	}
	f, err := os.Open(tmpOutput)
	if err != nil { return nil, err }
	defer f.Close()
	cfg, _, err = image.DecodeConfig(f)
	if err != nil { return nil, err }
	if err = checkDimensions(cfg.Width, cfg.Height); err != nil { return nil, err }
	if _, err = f.Seek(0, io.SeekStart); err != nil { return nil, err }
	im, _, err := image.Decode(f)
	return im, err
}

// Lossless Deflate compression of RGB pixels; transparency is rendered on white.
func encodeRGB(im image.Image) ([]byte, int, int, error) {
	b := im.Bounds()
	w, h := b.Dx(), b.Dy()
	if err := checkDimensions(w,h); err != nil { return nil,0,0,err }
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	row := make([]byte, w*3)
	for y:=b.Min.Y; y<b.Max.Y; y++ {
		for x:=b.Min.X; x<b.Max.X; x++ {
			r,g,bl,a := im.At(x,y).RGBA() // RGBA returns alpha-premultiplied channels.
			i := (x-b.Min.X)*3
			row[i] = byte((r+65535-a)>>8)
			row[i+1] = byte((g+65535-a)>>8)
			row[i+2] = byte((bl+65535-a)>>8)
		}
		if _,err := zw.Write(row); err != nil { return nil,0,0,err }
	}
	if err := zw.Close(); err != nil { return nil,0,0,err }
	return buf.Bytes(),w,h,nil
}

// Grid layouts always preserve aspect ratios and fit within the printable area.
type dimensions struct { w, h int }
type placement struct { w, h, x, y float64 }

func pageLayout(s settings, images []dimensions) (pw, ph float64, positions []placement) {
	cols, rows := 1, 1
	switch len(images) {
	case 2:
		if s.arrangement == "horizontal" { cols=2 } else { rows=2 }
	case 3,4:
		cols,rows=2,2
	}
	const gap=12.0
	maxW,maxH:=0.0,0.0
	for _,im:=range images {
		maxW=math.Max(maxW,float64(im.w))
		maxH=math.Max(maxH,float64(im.h))
	}
	extraW:=2*s.margin+float64(cols-1)*gap
	extraH:=2*s.margin+float64(rows-1)*gap
	naturalW,naturalH:=float64(cols)*maxW,float64(rows)*maxH
	switch s.page {
	case "a4": pw,ph=595.276,841.890
	case "image":
		scale:=math.Min(0.75,math.Min((14400-extraW)/naturalW,(14400-extraH)/naturalH))
		pw,ph=naturalW*scale+extraW,naturalH*scale+extraH
	default: pw,ph=612,792
	}
	if s.page!="image" && (s.orientation=="landscape" || (s.orientation=="auto" && naturalW>naturalH)) {
		pw,ph=ph,pw
	}
	cw,ch:=(pw-extraW)/float64(cols),(ph-extraH)/float64(rows)
	for i,im:=range images {
		col,row:=i%cols,i/cols
		left:=s.margin+float64(col)*(cw+gap)
		// PDF origin is bottom-left, so place the first image in the top row.
		bottom:=ph-s.margin-float64(row+1)*ch-float64(row)*gap
		// Center a lone image in the final row of a 2x2 grid.
		if cols==2 && len(images)==3 && i==2 { left+=(cw+gap)/2 }
		scale:=math.Min(cw/float64(im.w),ch/float64(im.h))
		w,h:=float64(im.w)*scale,float64(im.h)*scale
		positions=append(positions,placement{w,h,left+(cw-w)/2,bottom+(ch-h)/2})
	}
	return
}

func pageCount(n,perPage int) int { return (n+perPage-1)/perPage }

type pdfWriter struct {
	out io.Writer
	offsets []int64
	pos int64
	err error
}

func (p *pdfWriter) put(b []byte) {
	if p.err != nil { return }
	n,err := p.out.Write(b)
	p.pos += int64(n)
	if err != nil { p.err = err } else if n != len(b) { p.err = io.ErrShortWrite }
}
func (p *pdfWriter) printf(format string,a ...any) { p.put([]byte(fmt.Sprintf(format,a...))) }
func (p *pdfWriter) begin(id int) {
	p.offsets[id] = p.pos
	p.printf("%d 0 obj\n",id)
}
func (p *pdfWriter) end() { p.printf("\nendobj\n") }
func (p *pdfWriter) stream(id int,dict string,data []byte) {
	p.begin(id)
	p.printf("<< %s /Length %d >>\nstream\n",dict,len(data))
	p.put(data)
	p.printf("\nendstream")
	p.end()
}

func writePDF(out io.Writer,images []source,s settings) error {
	if len(images)==0 { return errors.New("no images") }
	if err:=s.validate();err!=nil{return err}
	pages:=pageCount(len(images),s.perPage)
	// Every page has a page and content object. Every source has one image object.
	num:=2+pages*2+len(images)
	imageBase:=3+pages*2
	p:=pdfWriter{out:out,offsets:make([]int64,num+1)}
	p.put([]byte("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n"))
	p.begin(1)
	p.printf("<< /Type /Catalog /Pages 2 0 R >>")
	p.end()
	p.begin(2)
	p.printf("<< /Type /Pages /Count %d /Kids [",pages)
	for i:=0;i<pages;i++ { p.printf("%d 0 R ",3+i*2) }
	p.printf("] >>")
	p.end()
	for page:=0;page<pages;page++ {
		first:=page*s.perPage
		last:=first+s.perPage
		if last>len(images){last=len(images)}
		var sizes []dimensions
		// Write one image object at a time to avoid retaining whole page groups in memory.
		for i:=first;i<last;i++ {
			src:=images[i]
			im,err:=readImage(src.path)
			if err!=nil{return fmt.Errorf("%s: %w",src.name,err)}
			data,w,h,err:=encodeRGB(im)
			if err!=nil{return fmt.Errorf("%s: %w",src.name,err)}
			sizes=append(sizes,dimensions{w,h})
			p.stream(imageBase+i,fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode",w,h),data)
			if p.err!=nil{return p.err}
		}
		pw,ph,positions:=pageLayout(s,sizes)
		pageID,contentID:=3+page*2,4+page*2
		p.begin(pageID)
		p.printf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.3f %.3f] /Resources << /XObject << ",pw,ph)
		for i:=range sizes { p.printf("/Im%d %d 0 R ",i,imageBase+first+i) }
		p.printf(">> >> /Contents %d 0 R >>",contentID)
		p.end()
		var content bytes.Buffer
		for i,pos:=range positions {
			fmt.Fprintf(&content,"q\n%.3f 0 0 %.3f %.3f %.3f cm\n/Im%d Do\nQ\n",pos.w,pos.h,pos.x,pos.y,i)
		}
		p.stream(contentID,"",content.Bytes())
		if p.err!=nil{return p.err}
	}
	xref:=p.pos
	p.printf("xref\n0 %d\n0000000000 65535 f \n",num+1)
	for id:=1;id<=num;id++ { p.printf("%010d 00000 n \n",p.offsets[id]) }
	p.printf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",num+1,xref)
	return p.err
}

// Write to a temporary file first, then install the result without overwriting.
func savePDF(path string,images []source,s settings) error {
	dir:=filepath.Dir(path)
	tmp,err:=os.CreateTemp(dir,".image-to-pdf-*.tmp")
	if err!=nil{return err}
	defer os.Remove(tmp.Name())
	err=writePDF(tmp,images,s)
	if closeErr:=tmp.Close();err==nil{err=closeErr}
	if err!=nil{return err}
	return copyNewFile(tmp.Name(),path)
}

// Install the fully generated file without overwriting an existing destination.
func copyNewFile(sourcePath,destination string) error {
	in,err:=os.Open(sourcePath)
	if err!=nil{return err}
	defer in.Close()
	dest,err:=os.OpenFile(destination,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
	if err!=nil {
		if errors.Is(err,os.ErrExist){return fmt.Errorf("a file already exists at %s; choose another filename",destination)}
		return err
	}
	_,err=io.Copy(dest,in)
	if closeErr:=dest.Close();err==nil{err=closeErr}
	if err!=nil{os.Remove(destination)}
	return err
}

func outputSpec(mode string) (name,extension,description string) {
	if mode=="separate" {return "individual-pdfs.zip",".zip","ZIP archives"}
	return "images.pdf",".pdf","PDF documents"
}

func normalizeDestination(raw,mode string) (string,error) {
	raw=strings.TrimSpace(raw)
	if raw=="" {return "",nil}
	if strings.HasPrefix(raw,"~/") || (runtime.GOOS=="windows"&&strings.HasPrefix(raw,"~\\")) {
		home,err:=os.UserHomeDir()
		if err!=nil{return "",err}
		raw=filepath.Join(home,raw[2:])
	}
	if !filepath.IsAbs(raw) {return "",errors.New("choose an absolute Save As path or use Browse")}
	if strings.HasSuffix(raw,string(os.PathSeparator)){return "",errors.New("include a filename in the Save As path")}
	_,ext,_:=outputSpec(mode)
	path:=filepath.Clean(raw)
	if filepath.Ext(path)=="" {path+=ext}
	if !strings.EqualFold(filepath.Ext(path),ext) {
		return "",fmt.Errorf("the Save As filename must end with %s",ext)
	}
	return path,nil
}

func validateNewDestination(path string) error {
	if path=="" {return nil}
	info,err:=os.Stat(filepath.Dir(path))
	if err!=nil{return fmt.Errorf("cannot access destination folder: %w",err)}
	if !info.IsDir(){return errors.New("the destination folder is not a directory")}
	if _,err=os.Lstat(path);err==nil {
		return fmt.Errorf("a file already exists at %s; choose another filename",path)
	} else if !errors.Is(err,os.ErrNotExist) {return err}
	return nil
}

// KDE Plasma uses kdialog; GNOME or other Linux desktops can use zenity.
// Windows uses its native save dialog. The user can always type a path instead.
func browseDestination(ctx context.Context,raw,mode string) (string,error) {
	name,ext,description:=outputSpec(mode)
	home,err:=os.UserHomeDir()
	if err!=nil{return "",err}
	initial:=filepath.Join(home,"Downloads",name)
	if info,err:=os.Stat(filepath.Dir(initial));err!=nil||!info.IsDir(){initial=filepath.Join(home,name)}
	if candidate,err:=normalizeDestination(raw,mode);err==nil && candidate!="" {initial=candidate}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		powershell,err:=exec.LookPath("powershell.exe")
		if err!=nil{return "",errors.New("Windows PowerShell was not found; type the full path in Save As instead")}
		script:="Add-Type -AssemblyName System.Windows.Forms; $d=New-Object System.Windows.Forms.SaveFileDialog; $d.InitialDirectory=[IO.Path]::GetDirectoryName($env:IMAGEPDF_START); $d.FileName=[IO.Path]::GetFileName($env:IMAGEPDF_START); $d.Filter=$env:IMAGEPDF_FILTER; $d.OverwritePrompt=$false; $d.AddExtension=$true; if ($d.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::OutputEncoding=[Text.Encoding]::UTF8; [Console]::WriteLine($d.FileName) }"
		cmd=exec.CommandContext(ctx,powershell,"-NoProfile","-STA","-Command",script)
		cmd.Env=append(os.Environ(),"IMAGEPDF_START="+initial,"IMAGEPDF_FILTER="+description+" (*"+ext+")|*"+ext)
	case "darwin":
		return "",errors.New("type the full Save As path or leave it blank for browser download on macOS")
	default:
		if kdialog,err:=exec.LookPath("kdialog");err==nil {
			cmd=exec.CommandContext(ctx,kdialog,"--title","Save As","--getsavefilename",initial,"*"+ext+"|"+description)
		} else if zenity,err:=exec.LookPath("zenity");err==nil {
			cmd=exec.CommandContext(ctx,zenity,"--file-selection","--save","--title=Save As","--filename="+initial,"--file-filter="+description+" | *"+ext)
		} else {
			return "",errors.New("install kdialog (KDE) or zenity, or type the full Save As path")
		}
	}
	output,err:=cmd.Output()
	if err!=nil {
		var exit *exec.ExitError
		if errors.As(err,&exit) && exit.ExitCode()==1 && len(bytes.TrimSpace(exit.Stderr))==0 {return "",nil}
		return "",fmt.Errorf("file chooser could not open: %w",err)
	}
	path:=strings.TrimRight(string(output),"\r\n")
	if path==""{return "",nil}
	return normalizeDestination(path,mode)
}

func browseHTTP(w http.ResponseWriter,r *http.Request) {
	if r.Method!="POST"{http.Error(w,"POST required",405);return}
	w.Header().Set("Cache-Control","no-store")
	r.Body=http.MaxBytesReader(w,r.Body,16<<10)
	if err:=r.ParseForm();err!=nil{http.Error(w,"Invalid Save As request",400);return}
	path,err:=browseDestination(r.Context(),r.FormValue("savePath"),r.FormValue("mode"))
	if err!=nil{http.Error(w,err.Error(),400);return}
	if path==""{w.WriteHeader(http.StatusNoContent);return}
	w.Header().Set("Content-Type","text/plain; charset=utf-8")
	_,_=io.WriteString(w,path)
}

func uniquePDFName(name string,used map[string]bool) string {
	base:=strings.TrimSuffix(filepath.Base(name),filepath.Ext(name))
	base=strings.Map(func(r rune) rune {
		if r<32 || strings.ContainsRune("/\\:*?\x22<>|",r) { return '_' }
		return r
	},base)
	base=strings.Trim(base," .")
	if base==""{base="image"}
	switch strings.ToUpper(strings.SplitN(base,".",2)[0]) {
	case "CON","PRN","AUX","NUL","COM1","COM2","COM3","COM4","COM5","COM6","COM7","COM8","COM9","LPT1","LPT2","LPT3","LPT4","LPT5","LPT6","LPT7","LPT8","LPT9":
		base="_"+base
	}
	for i:=1;;i++ {
		n:=base+".pdf"
		if i>1{n=fmt.Sprintf("%s_%d.pdf",base,i)}
		key:=strings.ToLower(n)
		if !used[key] {used[key]=true;return n}
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows": cmd=exec.Command("rundll32","url.dll,FileProtocolHandler",url)
	case "darwin": cmd=exec.Command("open",url)
	default: cmd=exec.Command("xdg-open",url)
	}
	if err:=cmd.Start();err==nil{go func(){_ = cmd.Wait()}()}
}

func gui() error {
	listener,err:=net.Listen("tcp","127.0.0.1:0")
	if err!=nil{return err}
	defer listener.Close()
	token:=make([]byte,16)
	if _,err=rand.Read(token);err!=nil{return err}
	base:="/"+hex.EncodeToString(token)
	mux:=http.NewServeMux()
	mux.HandleFunc(base+"/",func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path!=base+"/" || r.Method!="GET" { http.NotFound(w,r);return }
		w.Header().Set("Content-Type","text/html; charset=utf-8")
		w.Header().Set("Cache-Control","no-store")
		w.Header().Set("X-Content-Type-Options","nosniff")
		_,_=io.WriteString(w,uiHTML)
	})
	mux.HandleFunc(base+"/convert",convertHTTP)
	mux.HandleFunc(base+"/browse",browseHTTP)
	url:="http://"+listener.Addr().String()+base+"/"
	fmt.Printf("Image to PDF is running locally at:\n%s\nClose this terminal or press Ctrl+C to stop.\n",url)
	openBrowser(url)
	server:=&http.Server{Handler:mux,ReadHeaderTimeout:10*time.Second,ReadTimeout:5*time.Minute,WriteTimeout:15*time.Minute,MaxHeaderBytes:1<<20}
	return server.Serve(listener)
}

func convertHTTP(w http.ResponseWriter,r *http.Request) {
	if r.Method!="POST"{http.Error(w,"POST required",405);return}
	w.Header().Set("Cache-Control","no-store")
	r.Body=http.MaxBytesReader(w,r.Body,maxUpload)
	if err:=r.ParseMultipartForm(8<<20);err!=nil{http.Error(w,"Upload could not be read (256 MiB limit): "+err.Error(),400);return}
	defer r.MultipartForm.RemoveAll()
	files:=r.MultipartForm.File["images"]
	if len(files)==0 || len(files)>maxImages{http.Error(w,"Choose 1 to 200 images",400);return}
	s:=settings{page:r.FormValue("page"),orientation:r.FormValue("orientation"),margin:24,perPage:1,arrangement:"vertical"}
	if v:=r.FormValue("perPage"); v!="" {
		if _,err:=fmt.Sscan(v,&s.perPage);err!=nil{http.Error(w,"Invalid images per page",400);return}
	}
	if v:=r.FormValue("arrangement"); v!="" {s.arrangement=v}
	if r.FormValue("margin")!="" {
		var m float64
		if _,err:=fmt.Sscan(r.FormValue("margin"),&m);err!=nil{http.Error(w,"Invalid margin",400);return}
		s.margin=m
	}
	if err:=s.validate();err!=nil{http.Error(w,err.Error(),400);return}
	mode:=r.FormValue("mode")
	destination,err:=normalizeDestination(r.FormValue("savePath"),mode)
	if err!=nil{http.Error(w,err.Error(),400);return}
	if err=validateNewDestination(destination);err!=nil{http.Error(w,err.Error(),400);return}
	dir,err:=os.MkdirTemp("","image-to-pdf-upload-")
	if err!=nil{http.Error(w,err.Error(),500);return}
	defer os.RemoveAll(dir)
	var images []source
	for i,h:=range files {
		if !supported(h.Filename) || h.Size>maxFileBytes {http.Error(w,"Unsupported image or larger than 64 MiB: "+h.Filename,400);return}
		path:=filepath.Join(dir,fmt.Sprintf("input-%03d%s",i,strings.ToLower(filepath.Ext(h.Filename))))
		in,err:=h.Open()
		if err!=nil{http.Error(w,err.Error(),400);return}
		f,err:=os.Create(path)
		if err!=nil{in.Close();http.Error(w,err.Error(),500);return}
		n,err:=io.Copy(f,io.LimitReader(in,maxFileBytes+1))
		in.Close()
		if closeErr:=f.Close();err==nil{err=closeErr}
		if err!=nil||n>maxFileBytes{http.Error(w,"Could not read image: "+h.Filename,400);return}
		images=append(images,source{path,h.Filename})
	}
	outName:="images.pdf"
	contentType:="application/pdf"
	outPath:=filepath.Join(dir,outName)
	if mode=="separate" {
		outName="individual-pdfs.zip"
		contentType="application/zip"
		outPath=filepath.Join(dir,outName)
		err=createZip(outPath,images,s)
	} else {
		err=savePDF(outPath,images,s)
	}
	if err!=nil{http.Error(w,err.Error(),400);return}
	if destination!="" {
		if err=copyNewFile(outPath,destination);err!=nil{http.Error(w,err.Error(),400);return}
		w.Header().Set("Content-Type","text/plain; charset=utf-8")
		_,_=io.WriteString(w,destination)
		return
	}
	f,err:=os.Open(outPath)
	if err!=nil{http.Error(w,err.Error(),500);return}
	defer f.Close()
	st,err:=f.Stat()
	if err!=nil{http.Error(w,err.Error(),500);return}
	w.Header().Set("Content-Type",contentType)
	w.Header().Set("Content-Disposition",mime.FormatMediaType("attachment",map[string]string{"filename":outName}))
	http.ServeContent(w,r,outName,st.ModTime(),f)
}

func createZip(path string,images []source,s settings) error {
	f,err:=os.Create(path)
	if err!=nil{return err}
	defer f.Close()
	zw:=zip.NewWriter(f)
	used:=map[string]bool{}
	for _,src:=range images {
		entry,err:=zw.Create(uniquePDFName(src.name,used))
		if err!=nil{zw.Close();return err}
		if err=writePDF(entry,[]source{src},s);err!=nil{zw.Close();return err}
	}
	if err=zw.Close();err!=nil{return err}
	return f.Close()
}

// A small local smoke test: write two generated images to a PDF and check
// that the header, page count, image objects and cross-reference are present.
func selfTest() error {
	dir,err:=os.MkdirTemp("","image-to-pdf-test-")
	if err!=nil{return err}
	defer os.RemoveAll(dir)
	var images []source
	for i,dim:=range []image.Point{{X:12,Y:20},{X:20,Y:12}} {
		im:=image.NewRGBA(image.Rect(0,0,dim.X,dim.Y))
		im.SetRGBA(0,0,color.RGBA{R:255,A:255})
		path:=filepath.Join(dir,fmt.Sprintf("sample-%d.png",i))
		f,err:=os.Create(path)
		if err!=nil{return err}
		err=png.Encode(f,im)
		if closeErr:=f.Close();err==nil{err=closeErr}
		if err!=nil{return err}
		images=append(images,source{path,filepath.Base(path)})
	}
	cases:=[]struct{ n,per,expected int; arrangement string }{
		{2,1,2,"vertical"},{2,2,1,"vertical"},{2,2,1,"horizontal"},{3,2,2,"vertical"},{4,4,1,"vertical"},{3,4,1,"horizontal"},
	}
	for _,tc:=range cases {
		var inputs []source
		for i:=0;i<tc.n;i++ {inputs=append(inputs,images[i%len(images)])}
		s:=settings{page:"letter",orientation:"auto",margin:24,perPage:tc.per,arrangement:tc.arrangement}
		var out bytes.Buffer
		if err=writePDF(&out,inputs,s);err!=nil{return err}
		b:=out.Bytes()
		if !bytes.HasPrefix(b,[]byte("%PDF-1.4")) ||
			!bytes.Contains(b,[]byte(fmt.Sprintf("/Count %d /Kids",tc.expected))) ||
			bytes.Count(b,[]byte("/Subtype /Image"))!=tc.n ||
			bytes.Count(b,[]byte("/Type /Page "))!=tc.expected ||
			!bytes.HasSuffix(b,[]byte("%%EOF\n")) {
			return fmt.Errorf("PDF smoke test failed: %d images / %d per page",tc.n,tc.per)
		}
		i:=bytes.LastIndex(b,[]byte("startxref\n"))
		if i<0{return errors.New("missing PDF cross-reference")}
		var offset int
		if _,err=fmt.Sscan(string(b[i+len("startxref\n"):]),&offset);err!=nil{return err}
		if offset<0||offset>=len(b)||!bytes.HasPrefix(b[offset:],[]byte("xref\n")){
			return errors.New("invalid PDF cross-reference offset")
		}
	}
	for _,s:=range []settings{
		{page:"letter",orientation:"portrait",margin:24,perPage:2,arrangement:"vertical"},
		{page:"letter",orientation:"landscape",margin:24,perPage:2,arrangement:"horizontal"},
		{page:"image",orientation:"auto",margin:0,perPage:4,arrangement:"horizontal"},
	} {
		dims:=[]dimensions{{1080,2048},{2048,1080},{640,480},{800,800}}
		pw,ph,positions:=pageLayout(s,dims[:s.perPage])
		for i,r:=range positions {
			if r.x<s.margin-0.01||r.y<s.margin-0.01||r.x+r.w>pw-s.margin+0.01||r.y+r.h>ph-s.margin+0.01 {
				return errors.New("grid placement falls outside page margins")
			}
			for _,q:=range positions[:i] {
				if r.x<q.x+q.w-0.01 && r.x+r.w>q.x+0.01 && r.y<q.y+q.h-0.01 && r.y+r.h>q.y+0.01 {
					return errors.New("grid images overlap")
				}
			}
		}
	}
	sourceFile:=filepath.Join(dir,"save-source.txt")
	if err=os.WriteFile(sourceFile,[]byte("save-as test"),0600);err!=nil{return err}
	saved,err:=normalizeDestination(filepath.Join(dir,"saved"),"combined")
	if err!=nil{return err}
	if filepath.Ext(saved)!=".pdf"{return errors.New("Save As extension normalization failed")}
	if err=validateNewDestination(saved);err!=nil{return err}
	if err=copyNewFile(sourceFile,saved);err!=nil{return err}
	if err=copyNewFile(sourceFile,saved);err==nil{return errors.New("Save As allowed overwrite")}
	if err=validateNewDestination(saved);err==nil{return errors.New("existing destination not detected")}
	if data,err:=os.ReadFile(saved);err!=nil||string(data)!="save-as test"{return errors.New("Save As content check failed")}
	if _,err=normalizeDestination(filepath.Join(dir,"wrong.zip"),"combined");err==nil{return errors.New("Save As accepted incorrect extension")}
	fmt.Println("Self-test passed: 1, 2 and 4 images per page, both two-image layouts, odd image counts, page bounds and safe Save As.")
	return nil
}

func run() error {
	output:=flag.String("o","","Output PDF (combined), or destination directory (separate)")
	separate:=flag.Bool("separate",false,"Make one PDF per input")
	page:=flag.String("page","letter","Page size: letter, a4, image")
	orientation:=flag.String("orientation","auto","Orientation: auto, portrait, landscape")
	margin:=flag.Float64("margin",24,"White margin in points (72 points = 1 inch)")
	perPage:=flag.Int("per-page",1,"Images per PDF page: 1, 2, or 4")
	arrangement:=flag.String("layout","vertical","Two-image layout: vertical or horizontal")
	guiFlag:=flag.Bool("gui",false,"Open local graphical interface")
	testFlag:=flag.Bool("self-test",false,"Run a PDF generation smoke test")
	flag.Usage=func(){
		fmt.Fprintf(flag.CommandLine.Output(),"Image to PDF — combine photos and screenshots locally.\n\nUsage:\n  %s                         # graphical interface\n  %s -o output.pdf image1.webp image2.png\n  %s -separate -o PDFs ./photos\n\nOptions (before input paths):\n",os.Args[0],os.Args[0],os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()
	if *testFlag{return selfTest()}
	if *guiFlag||flag.NArg()==0{return gui()}
	s:=settings{page:*page,orientation:*orientation,margin:*margin,perPage:*perPage,arrangement:*arrangement}
	if err:=s.validate();err!=nil{return err}
	images,err:=collect(flag.Args())
	if err!=nil{return err}
	if *separate {
		dest:=*output
		if dest==""{dest="pdf_output"}
		if err=os.MkdirAll(dest,0755);err!=nil{return err}
		used:=map[string]bool{}
		entries,err:=os.ReadDir(dest)
		if err!=nil{return err}
		for _,e:=range entries{used[strings.ToLower(e.Name())]=true}
		for _,src:=range images {
			path:=filepath.Join(dest,uniquePDFName(src.name,used))
			if err=savePDF(path,[]source{src},s);err!=nil{return err}
			fmt.Println("Saved:",path)
		}
		return nil
	}
	dest:=*output
	if dest==""{dest="images.pdf"}
	if !strings.EqualFold(filepath.Ext(dest),".pdf"){return errors.New("combined output must have a .pdf extension")}
	if err=savePDF(dest,images,s);err!=nil{return err}
	fmt.Printf("Saved: %s (%d pages, %d images)\n",dest,pageCount(len(images),s.perPage),len(images))
	return nil
}

func main(){
	if err:=run();err!=nil{fmt.Fprintln(os.Stderr,"Error:",err);os.Exit(1)}
}

const uiHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Image to PDF</title>
<style>
:root{color-scheme:light dark;--accent:#0e7490;--border:#a6b4bd;--muted:#52616b}
*{box-sizing:border-box}body{font-family:system-ui,sans-serif;margin:0;background:#f3f6f8;color:#14232d;line-height:1.4}
main{max-width:820px;margin:42px auto;padding:0 20px}h1{font-size:2rem;margin:0 0 7px}p{margin:6px 0 16px}
.panel{background:white;border:1px solid #d1d9de;border-radius:14px;padding:20px;margin:18px 0}
.drop{border:2px dashed #9caeb8;border-radius:10px;padding:25px;text-align:center;background:#f8fafb}
.drop.over{border-color:var(--accent);background:#e8f7f8}
button,.choose{display:inline-block;font:inherit;font-weight:600;border:1px solid var(--border);border-radius:8px;padding:9px 13px;background:white;color:inherit;cursor:pointer}
.save-row{display:flex;gap:9px;align-items:center;flex-wrap:wrap;margin-top:5px}.save-row input{margin:0;flex:1;min-width:180px}.save-row button{white-space:nowrap}.save-note{margin-top:8px}
button:hover,.choose:hover{border-color:var(--accent)}button:disabled{opacity:.4;cursor:not-allowed}.primary{background:var(--accent);color:white;border:0;padding:12px 22px}.subtle{color:#52616b;font-size:.88rem}
#files{list-style:none;padding:0;margin:15px 0 0;max-height:350px;overflow:auto}
#files li{display:flex;align-items:center;gap:7px;padding:9px 0;border-bottom:1px solid #dbe2e6}
.name{flex:1;min-width:0;overflow-wrap:anywhere}.row{display:flex;align-items:center;gap:10px;flex-wrap:wrap;justify-content:space-between}
.config{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:14px}
label{font-weight:600}select,input[type=number],input[type=text]{display:block;margin-top:5px;width:100%;font:inherit;border:1px solid var(--border);padding:9px;border-radius:7px;background:white;color:inherit}
#status{white-space:pre-wrap;overflow-wrap:anywhere;min-height:24px;font-weight:500;margin:15px 0 0}.error{color:#b42318}
@media(prefers-color-scheme:dark){body{background:#152026;color:#edf5f7}.panel,.drop{background:#1f2b32;border-color:#44545e}button,.choose,select,input[type=number],input[type=text]{background:#293943;color:#edf5f7}.subtle{color:#b9c8d0}.drop.over{background:#204852}#files li{border-color:#44545e}.error{color:#ffb4aa}}
</style>
</head>
<body><main>
<h1>Image to PDF</h1>
<p class="subtle">Convert photos and screenshots on this computer. No external upload.</p>
<section class="panel">
<div id="drop" class="drop">
<label class="choose" for="picker">Choose images</label>
<input id="picker" type="file" accept=".jpg,.jpeg,.png,.gif,.webp,.bmp,.tif,.tiff" multiple hidden>
<p>or drop images here</p><span class="subtle">JPEG, PNG, GIF, WebP, BMP, TIFF</span>
</div>
<div class="row" style="margin-top:12px"><strong id="count">0 images</strong><button id="clear">Clear all</button></div>
<ol id="files"></ol>
</section>
<section class="panel">
<div class="config">
<label>Output<select id="mode"><option value="combined">One PDF</option><option value="separate">Individual PDFs (ZIP)</option></select></label>
<label>Images per page<select id="perPage"><option value="1">1 image</option><option value="2">2 images</option><option value="4">4 images (2 × 2)</option></select></label>
<label>Two-image layout / final pair<select id="arrangement"><option value="vertical">One above the other</option><option value="horizontal">Side by side</option></select></label>
<label>Page size<select id="page"><option value="letter">US Letter</option><option value="a4">A4</option><option value="image">Fit to image</option></select></label>
<label>Orientation<select id="orientation"><option value="auto">Automatic</option><option value="portrait">Portrait</option><option value="landscape">Landscape</option></select></label>
<label>Margin (points)<input id="margin" type="number" value="24" min="0" max="144" step="1"></label>
</div>
<p class="subtle">Images are fitted without cropping. An odd final image fills its own page. Animated images use their first frame. WebP/BMP/TIFF require ImageMagick.</p>
<label for="savePath">Save As</label>
<div class="save-row">
<input type="text" id="savePath" placeholder="Choose folder and filename, or leave blank to download" aria-describedby="saveNote">
<button id="browse" type="button">Browse…</button>
<button class="primary" id="convert" disabled>Convert to PDF</button>
</div>
<p id="saveNote" class="subtle save-note">Choose a new filename. Existing files will not be overwritten.</p>
<p id="status" role="status" aria-live="polite"></p>
</section>
</main>
<script>
const el=id=>document.getElementById(id);
let files=[], busy=false;
function status(msg,error=false){el('status').textContent=msg;el('status').className=error?'error':''}
function add(list){if(busy)return;const valid=[...list].filter(f=>/\.(jpe?g|png|gif|webp|bmp|tiff?)$/i.test(f.name));files.push(...valid);render();status(valid.length===list.length?'':'Unsupported files were skipped.',valid.length!==list.length)}
function move(i,d){const j=i+d;if(j<0||j>=files.length)return;[files[i],files[j]]=[files[j],files[i]];render()}
function button(label,aria,handler,disabled=false){let b=document.createElement('button');b.type='button';b.textContent=label;b.setAttribute('aria-label',aria);b.disabled=busy||disabled;b.onclick=handler;return b}
function render(){const combined=el('mode').value==='combined';el('perPage').disabled=!combined||busy;el('arrangement').disabled=!combined||el('perPage').value==='1'||busy;el('orientation').disabled=el('page').value==='image'||busy;el('savePath').disabled=busy;el('browse').disabled=busy;el('mode').disabled=busy;el('page').disabled=busy;el('margin').disabled=busy;el('convert').textContent=combined?'Convert to PDF':'Convert to ZIP';const pages=combined?Math.ceil(files.length/Number(el('perPage').value)):files.length;el('count').textContent=files.length+' image'+(files.length===1?'':'s')+' · '+pages+' page'+(pages===1?'':'s');el('clear').disabled=busy||!files.length;el('picker').disabled=busy;el('convert').disabled=busy||!files.length;el('files').replaceChildren();files.forEach((f,i)=>{let li=document.createElement('li'),name=document.createElement('span');name.className='name';name.textContent=(i+1)+'. '+f.name;li.append(name,button('↑','Move up',()=>move(i,-1),i===0),button('↓','Move down',()=>move(i,1),i===files.length-1),button('Remove','Remove '+f.name,()=>{files.splice(i,1);render()}));el('files').append(li)})}
el('picker').onchange=e=>{add(e.target.files);e.target.value=''};
el('clear').onclick=()=>{if(!busy){files=[];render();status('')}};
for(const event of ['dragenter','dragover'])el('drop').addEventListener(event,e=>{e.preventDefault();if(!busy)el('drop').classList.add('over')});
for(const event of ['dragleave','drop'])el('drop').addEventListener(event,e=>{e.preventDefault();el('drop').classList.remove('over')});
el('drop').addEventListener('drop',e=>add(e.dataTransfer.files));
for(const id of ['page','perPage','arrangement'])el(id).onchange=render;
el('mode').onchange=()=>{const f=el('savePath');if(f.value)f.value=f.value.replace(/\.(pdf|zip)$/i,el('mode').value==='separate'?'.zip':'.pdf');render()};
el('browse').onclick=async()=>{if(busy)return;busy=true;render();status('Opening Save As dialog…');
try{
const form=new URLSearchParams({mode:el('mode').value,savePath:el('savePath').value});
const res=await fetch('browse',{method:'POST',body:form});
if(!res.ok)throw new Error((await res.text()).trim()||'Could not open the file chooser');
if(res.status===204){status('Selection canceled.');return}
el('savePath').value=await res.text();status('Save location selected.');
}catch(e){status(e.message,true)}finally{busy=false;render()}};

el('convert').onclick=async()=>{if(busy||!files.length)return;
if(files.length>200||files.some(f=>f.size>64*1024*1024)||files.reduce((a,f)=>a+f.size,0)>250*1024*1024){status('Choose up to 200 images, 64 MiB each and 250 MiB total.',true);return}
if(!el('margin').reportValidity())return;
busy=true;render();status('Converting '+files.length+' image(s)…');
try{const form=new FormData();for(const f of files)form.append('images',f);for(const id of ['mode','page','orientation','margin','perPage','arrangement','savePath'])form.append(id,el(id).value);
const res=await fetch('convert',{method:'POST',body:form});if(!res.ok)throw new Error((await res.text()).trim()||'Conversion failed');
if((res.headers.get('Content-Type')||'').startsWith('text/plain')){status('Saved successfully to:\n'+await res.text());return}
const blob=await res.blob();const url=URL.createObjectURL(blob),a=document.createElement('a');a.href=url;a.download=form.get('mode')==='separate'?'individual-pdfs.zip':'images.pdf';document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),10000);
status('Conversion complete. Check your browser downloads.');
}catch(e){status('Error: '+e.message,true)}finally{busy=false;render()}};
render();
</script></body></html>`
