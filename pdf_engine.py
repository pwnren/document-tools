"""Bounded local PDF processing backend for the Go PDF Toolkit server."""
from pathlib import Path
import json, re, sys, zipfile, math
try:
    from pypdf import PdfReader, PdfWriter
    from pypdf.annotations import Text
except ImportError:
    sys.exit("Missing pypdf. Run the PDF Toolkit installer.")

MAX_PAGES = 3000
MAX_OUTPUT = 180 * 1024 * 1024

def selection(expression, n, allow_all=True):
    if not expression.strip():
        if allow_all:
            return list(range(n))
        raise ValueError("Enter a page range, for example 1,4-6,2.")
    result=[]
    for item in expression.split(","):
        m=re.fullmatch(r"\s*(\d+)\s*(?:-\s*(\d+)\s*)?",item)
        if not m:
            raise ValueError("Invalid page range: "+item)
        first=int(m.group(1)); last=int(m.group(2) or first)
        if not 1<=first<=n or not 1<=last<=n:
            raise ValueError(f"Page range must be between 1 and {n}.")
        result.extend(i-1 for i in range(first,last+(1 if last>=first else -1),1 if last>=first else -1))
        if len(result)>MAX_PAGES:
            raise ValueError("Selected page count exceeds 3,000.")
    return result

def reader_for(path):
    reader=PdfReader(path,strict=False)
    if reader.is_encrypted:
        raise ValueError("Encrypted or password-protected PDFs are not supported. Use a locally unlocked copy.")
    if len(reader.pages)==0:
        raise ValueError("One PDF has no pages.")
    if len(reader.pages)>MAX_PAGES:
        raise ValueError("A source file exceeds 3,000 pages.")
    return reader

def append(writer, reader, pages=None):
    writer.append(reader, pages=pages, import_outline=False)

def write_pdf(writer, path):
    with open(path,"wb") as f:
        writer.write(f)
    if Path(path).stat().st_size>MAX_OUTPUT:
        raise ValueError("Result exceeds the 180 MiB output limit.")

def process(job_path):
    job=json.loads(Path(job_path).read_text(encoding="utf-8"))
    files=[Path(f"input-{i+1:02d}.pdf") for i in range(len(job["names"]))]
    op=job["operation"]
    if op=="inspect":
        result=[]
        for file,name in zip(files,job["names"]):
            try:
                r=PdfReader(file,strict=False)
                encrypted=r.is_encrypted
                pages=None if encrypted else len(r.pages)
                row={"name":name,"bytes":file.stat().st_size,"encrypted":encrypted,"pages":pages}
                if not encrypted:
                    meta=r.metadata
                    row["title"]=str(meta.title or "")[:500] if meta else ""
                    row["author"]=str(meta.author or "")[:500] if meta else ""
                    row["subject"]=str(meta.subject or "")[:500] if meta else ""
                    if pages:
                        p=r.pages[0]
                        row["firstPage"]=f"{float(p.mediabox.width):.0f} × {float(p.mediabox.height):.0f} pt"
                result.append(row)
            except Exception as e:
                result.append({"name":name,"bytes":file.stat().st_size,"error":str(e)[:300]})
        Path("result.json").write_text(json.dumps(result),encoding="utf-8")
        return
    readers=[reader_for(p) for p in files]
    if sum(len(r.pages) for r in readers)>MAX_PAGES:
        raise ValueError("Combined input exceeds 3,000 pages.")
    r=readers[0]
    if op=="text":
        pages=selection(job["range"],len(r.pages))
        left=4_000_000
        with open("result.txt","w",encoding="utf-8") as f:
            for i in pages:
                text=(r.pages[i].extract_text() or "")[:left]
                f.write(f"--- Page {i+1} ---\n{text}\n\n")
                left-=len(text)
                if left<=0:
                    f.write("[Text truncated at 4 million characters.]\n")
                    break
        return
    if op=="split":
        group=job["group"]
        if not 1<=group<=1000: raise ValueError("Invalid pages per output.")
        total=0
        with zipfile.ZipFile("result.zip","w",compression=zipfile.ZIP_DEFLATED) as archive:
            for start in range(0,len(r.pages),group):
                w=PdfWriter(); stop=min(start+group,len(r.pages))
                append(w,r,list(range(start,stop)))
                path=Path(f"pages-{start+1:04d}-{stop:04d}.pdf")
                write_pdf(w,path); total+=path.stat().st_size
                if total>MAX_OUTPUT: raise ValueError("Split output exceeds the 180 MiB limit.")
                archive.write(path,path.name);path.unlink()
        return
    writer=PdfWriter()
    if op=="merge":
        for reader in readers: append(writer,reader)
    elif op=="extract":
        append(writer,r,selection(job["range"],len(r.pages),False))
    elif op in ("rotate","compress","annotate"):
        append(writer,r)
        if op=="rotate":
            angle=job["rotation"]
            if angle not in (90,180,270): raise ValueError("Invalid rotation.")
            for i in selection(job["range"],len(r.pages)): writer.pages[i].rotate(angle)
        elif op=="compress":
            # Lossless content-stream compression, not raster downsampling.
            for page in writer.pages: page.compress_content_streams(level=9)
            try: writer.compress_identical_objects(remove_identicals=True,remove_orphans=True)
            except (AttributeError,TypeError):
                pass
        else:
            i=job["page"]-1; x=float(job["x"]);y=float(job["y"])
            if not 0<=i<len(writer.pages): raise ValueError("Annotation page is out of range.")
            page=writer.pages[i]
            box=page.cropbox
            left,bottom,right,top=map(float,(box.left,box.bottom,box.right,box.top))
            if not math.isfinite(x+y) or x<left or y<bottom or x+22>right or y+22>top:
                raise ValueError("The 22 × 22 pt annotation icon would be outside the page crop box. Adjust X and Y.")
            writer.add_annotation(page_number=i, annotation=Text(rect=(x,y,x+22,y+22),text=job["note"],open=False))
    else: raise ValueError("Unknown operation.")
    try:
        if r.metadata:
            safe={k:str(v)[:2000] for k,v in r.metadata.items() if k in ("/Title","/Author","/Subject","/Keywords") and isinstance(v,str)}
            writer.add_metadata(safe)
    except Exception:
        pass
    write_pdf(writer,"result.pdf")

if __name__=="__main__":
    try:
        process(sys.argv[1])
    except Exception as exc:
        sys.exit(f"PDF operation failed: {exc}")
