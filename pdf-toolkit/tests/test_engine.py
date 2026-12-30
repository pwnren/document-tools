"""Run after installing pypdf: python tests/test_engine.py."""
from pathlib import Path
import io,json,shutil,subprocess,sys,tempfile,zipfile
from pypdf import PdfReader
root=Path(__file__).resolve().parents[1]
with tempfile.TemporaryDirectory() as tmp:
    d=Path(tmp)
    shutil.copy(root/"examples/sample-one.pdf",d/"input-01.pdf")
    shutil.copy(root/"examples/sample-two.pdf",d/"input-02.pdf")
    def run(op,names=("a.pdf",),**kw):
        job=dict(operation=op,names=names,range="",group=1,rotation=90,page=1,note="Test note",x=36,y=36)
        job.update(kw)
        (d/"job.json").write_text(json.dumps(job),encoding="utf-8")
        subprocess.run([sys.executable,"-I",str(root/"pdf_engine.py"),"job.json"],cwd=d,check=True)
    def pdf(): return PdfReader(d/"result.pdf")
    run("inspect",("a.pdf","b.pdf"))
    assert [x["pages"] for x in json.loads((d/"result.json").read_text())]==[4,2]
    run("merge",("a.pdf","b.pdf")); assert len(pdf().pages)==6
    assert "Source 2 Page 1" in pdf().pages[4].extract_text()
    run("extract",range="4-2,1,1"); assert len(pdf().pages)==5
    assert "Source 1 Page 4" in pdf().pages[0].extract_text()
    run("split",group=2)
    with zipfile.ZipFile(d/"result.zip") as z:
        assert len(z.namelist())==2
        assert all(len(PdfReader(io.BytesIO(z.read(n))).pages)==2 for n in z.namelist())
    run("rotate",range="2-3",rotation=90); assert [p.rotation for p in pdf().pages]==[0,90,90,0]
    run("compress"); assert len(pdf().pages)==4
    run("annotate",page=2); assert pdf().pages[1]["/Annots"][0].get_object()["/Contents"]=="Test note"
    run("text",range="3"); assert "Source 1 Page 3" in (d/"result.txt").read_text()
    try:
        run("extract",range="999")
    except subprocess.CalledProcessError:
        pass
    else:
        raise AssertionError("Invalid page range was accepted")
print("All eight PDF operations and invalid range checks passed.")
