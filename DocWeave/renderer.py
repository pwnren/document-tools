"""ReportLab renderer for DocWeave. Invoked by Go with a Pandoc AST."""
import json, sys, re, os, math
from pathlib import Path
from xml.sax.saxutils import escape, quoteattr
from urllib.parse import urlparse, unquote
from reportlab.platypus import (SimpleDocTemplate, Paragraph, Spacer, PageBreak,
    ListFlowable, ListItem, LongTable, TableStyle, Image, HRFlowable)
from reportlab.lib import colors
from reportlab.lib.pagesizes import letter, A4, legal
from reportlab.lib.styles import ParagraphStyle
from reportlab.lib.enums import TA_LEFT, TA_CENTER, TA_JUSTIFY
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont
from PIL import Image as PILImage

data=json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
root=Path.cwd().resolve()
fontdir=Path("/usr/share/fonts/truetype/dejavu")
for name,prefix,italic in [("Serif","DejaVuSerif","Italic"),("Sans","DejaVuSans","Oblique"),("Mono","DejaVuSansMono","Oblique")]:
    for suffix,f in [("",prefix),("Bold",prefix+"-Bold"),("Italic",prefix+"-"+italic),("BoldItalic",prefix+"-Bold"+italic)]:
        pdfmetrics.registerFont(TTFont(name+suffix,str(fontdir/(f+".ttf"))))
    pdfmetrics.registerFontFamily(name,normal=name,bold=name+"Bold",italic=name+"Italic",boldItalic=name+"BoldItalic")
font={"serif":"Serif","sans":"Sans","mono":"Mono"}[data["font"]]
title=colors.HexColor(data["title_color"])
head=colors.HexColor(data["heading_color"])
ink=colors.HexColor(data["body_color"])
accent=colors.HexColor(data["accent_color"])
muted=colors.HexColor("#53646A")
light=colors.HexColor("#EFF4F1")
page_size={"letter":letter,"a4":A4,"legal":legal}[data["paper"]]
margin=data["margin"]; width=page_size[0]-2*margin-12
body_size=data["body_size"]; spacing=data["spacing"]; leading=body_size*spacing
align={"left":TA_LEFT,"center":TA_CENTER,"justify":TA_JUSTIFY}[data["align"]]
styles={}
def style(name,**kwargs):
    base=dict(fontName=font,fontSize=body_size,leading=leading,textColor=ink,spaceAfter=10,splitLongWords=True)
    base.update(kwargs);styles[name]=ParagraphStyle(name,**base)
style("body",alignment=align)
style("title",fontName=font+"Bold",fontSize=data["title_size"],leading=data["title_size"]*1.24,textColor=title,spaceAfter=11)
style("subtitle",fontSize=body_size+2.5,leading=(body_size+2.5)*1.45,textColor=muted,spaceAfter=15)
style("tag",fontName="SansBold",fontSize=9.5,leading=14,textColor=head,spaceAfter=10)
for i in range(1,7):
    size=data["heading_size"]+(2 if i==1 else 0) if i<=2 else max(10,data["heading_size"]-1)
    style("h"+str(i),fontName="SansBold",fontSize=size,leading=size*1.32,textColor=head,spaceBefore=10,spaceAfter=6,keepWithNext=True)
style("small",fontName="Sans",fontSize=max(8,body_size-2),leading=max(11,body_size+1),textColor=muted,spaceAfter=8)
style("quote",fontName=font+"Italic",leftIndent=15,borderColor=head,borderWidth=.7,borderPadding=7,backColor=light,textColor=title)
style("code",fontName="Mono",fontSize=max(8,body_size-1),leading=leading,backColor=light,borderPadding=5)
style("cell",fontSize=max(8,body_size-1.6),leading=max(10,body_size*1.2),spaceAfter=2)
style("cell_head",fontName="SansBold",fontSize=max(8,body_size-1.8),leading=max(10,body_size*1.2),spaceAfter=2,textColor=title)
style("note",fontSize=max(8,body_size-1.8),leading=max(11,body_size*1.25),spaceAfter=6)
notes=[]
def typ(n):return n.get("t","") if isinstance(n,dict) else ""
def con(n):return n.get("c") if isinstance(n,dict) else None
def plain(x):
    if x is None:return ""
    if isinstance(x,str):return x
    if isinstance(x,list):return "".join(plain(v) for v in x)
    if isinstance(x,dict):
        t,c=typ(x),con(x)
        if t in ("Space","SoftBreak","LineBreak"):return " "
        if t in ("Link","Image"):return plain(c[1])
        if t in ("Code","Math"):return plain(c[1])
        if t=="Header":return plain(c[2])
        if t in ("RawInline","RawBlock"):return plain(c[-1])
        return plain(c)
    return ""
def inline(xs):
    if not isinstance(xs,list):return escape(plain(xs))
    out=[]
    for n in xs:
        t,c=typ(n),con(n)
        if t=="Str":out.append(escape(c))
        elif t in ("Space","SoftBreak"):out.append(" ")
        elif t=="LineBreak":out.append("<br/>")
        elif t in ("Strong","Emph","Underline","Strikeout","Superscript","Subscript"):
            tag={"Strong":"b","Emph":"i","Underline":"u","Strikeout":"strike","Superscript":"super","Subscript":"sub"}[t]
            out.append("<"+tag+">"+inline(c)+"</"+tag+">")
        elif t=="SmallCaps":out.append(escape(plain(c).upper()))
        elif t=="Quoted":
            q=("‘","’") if typ(c[0])=="SingleQuote" else ("“","”")
            out.append(q[0]+inline(c[1])+q[1])
        elif t=="Code":out.append('<font name="Mono">'+escape(c[1])+'</font>')
        elif t=="Math":out.append(escape(c[1]))
        elif t=="Link":
            label=inline(c[1]); target=c[2][0]
            if urlparse(target).scheme in ("https","http","mailto"):
                out.append('<link href='+quoteattr(target)+' color="'+data["heading_color"]+'">'+label+"</link>")
            else:out.append(label)
        elif t=="Image":out.append(escape("[Image: "+(plain(c[1]) or "embedded illustration")+"]"))
        elif t=="Note":
            notes.append(c);out.append("<super>["+str(len(notes))+"]</super>")
        elif t=="Span":out.append(inline(c[1]))
        elif t=="Cite":out.append(inline(c[1]))
        elif t=="RawInline":out.append(escape(plain(n)))
        else:out.append(escape(plain(n)))
    return "".join(out)
def p(s,name="body"):return Paragraph(s or "&#160;",styles[name])
def textp(s,name="body"):return p(escape(str(s)),name)
def image_flow(n,caption=""):
    c=con(n); filepath=c[2][0]
    try:
        parsed=urlparse(filepath)
        if parsed.scheme or parsed.netloc:raise ValueError("external image")
        target=(root/unquote(parsed.path)).resolve()
        target.relative_to(root/"media")
        if not target.is_file():raise ValueError("missing image")
        with PILImage.open(target) as image:
            w,h=image.size
            if w*h>40_000_000:raise ValueError("large image")
            image.thumbnail((2200,2200))
            if image.mode not in ("RGB","RGBA"):image=image.convert("RGB")
            out=root/("render-image-"+str(image_flow.count)+".png")
            image_flow.count+=1;image.save(out)
        factor=min(width/w,(page_size[1]-2*margin-135)/h,1)
        img=Image(str(out),width=w*factor,height=h*factor)
        img.hAlign="CENTER"
        label=caption or plain(c[1])
        result=[Spacer(1,5),img,Spacer(1,5)]
        if label:result.append(textp(label,"small"))
        return result
    except Exception:
        return [textp("[Image unavailable: "+(caption or plain(c[1]) or "embedded illustration")+"]","small")]
image_flow.count=0
def cell_text(blocks):
    return "<br/>".join(inline(con(b)) if typ(b) in ("Para","Plain") else escape(plain(b)) for b in blocks)
def table_flow(c):
    try:
        if len(c)!=6:raise ValueError("old structure")
        _,caption,cols,thead,bodies,tfoot=c
        rows=[(r,True) for r in thead[1]]
        for b in bodies:rows.extend((r,True) for r in b[2]);rows.extend((r,False) for r in b[3])
        rows.extend((r,False) for r in tfoot[1])
        result=[]; label=plain(caption[1]).strip()
        if label:result.append(textp(label,"small"))
        count=len(cols)
        if not rows or count==0:return result
        if count>8 or any(cell[2]!=1 or cell[3]!=1 for row,_ in rows for cell in row[1]):
            for row,isheader in rows:
                result.append(p(" | ".join(cell_text(cell[4]) for cell in row[1]),"cell_head" if isheader else "body"))
            return result
        table=[]; header_rows=0
        for row,isheader in rows:
            cells=[p(cell_text(cell[4]),"cell_head" if isheader else "cell") for cell in row[1]]
            if len(cells)<count:cells.extend(p("","cell") for _ in range(count-len(cells)))
            if isheader and header_rows==len(table):header_rows+=1
            table.append(cells[:count])
        t=LongTable(table,colWidths=[width/count]*count,repeatRows=header_rows,splitByRow=1,splitInRow=1)
        commands=[("VALIGN",(0,0),(-1,-1),"TOP"),("LEFTPADDING",(0,0),(-1,-1),6),("RIGHTPADDING",(0,0),(-1,-1),6),("TOPPADDING",(0,0),(-1,-1),5),("BOTTOMPADDING",(0,0),(-1,-1),5),("LINEBELOW",(0,0),(-1,-1),.35,colors.HexColor("#DCE4E1"))]
        if header_rows:commands.append(("BACKGROUND",(0,0),(-1,header_rows-1),light))
        t.setStyle(TableStyle(commands))
        return result+[t,Spacer(1,8)]
    except (IndexError,TypeError,ValueError):
        return [textp(plain(c),"body")]
def flows(blocks,main=False,depth=0):
    result=[]
    for b in blocks or []:
        t,c=typ(b),con(b)
        if t=="Header":
            level=max(1,min(6,int(c[0])))
            if main and data["section_pages"] and level<=2 and result and not isinstance(result[-1],PageBreak):result.append(PageBreak())
            result.append(p(inline(c[2]),"h"+str(level)))
        elif t in ("Para","Plain"):
            if plain(c).strip().upper() in ("[PAGE BREAK]","[PAGEBREAK]"):
                if main and result and not isinstance(result[-1],PageBreak):result.append(PageBreak())
            else:
                # Render inline pictures as separate figures, keeping surrounding text.
                chunk=[]
                for n in c:
                    if typ(n)=="Image":
                        if plain(chunk).strip():result.append(p(inline(chunk)))
                        chunk=[];result.extend(image_flow(n))
                    else:chunk.append(n)
                if plain(chunk).strip() or any(typ(n)=="Note" for n in chunk):result.append(p(inline(chunk)))
        elif t=="Figure":
            label=plain(c[1][1]).strip()
            for inner in c[2]:
                if typ(inner) in ("Plain","Para") and any(typ(n)=="Image" for n in con(inner)):
                    for n in con(inner):
                        if typ(n)=="Image":result.extend(image_flow(n,label))
                else:result.extend(flows([inner],depth=depth+1))
        elif t=="BlockQuote":result.append(p("<br/>".join(cell_text([v]) for v in c),"quote"))
        elif t in ("BulletList","OrderedList"):
            items=c if t=="BulletList" else c[1]
            for index,item in enumerate(items):
                # Use individual styled paragraphs, rather than nested unbreakable list boxes.
                marker="•" if t=="BulletList" else str(c[0][0]+index)+"."
                for j,part in enumerate(item):
                    if typ(part) in ("Para","Plain"):
                        st=ParagraphStyle("list",parent=styles["body"],leftIndent=14+depth*10,firstLineIndent=-10,spaceAfter=5)
                        result.append(Paragraph((escape(marker)+"  " if j==0 else "")+inline(con(part)),st))
                    else:result.extend(flows([part],depth=depth+1))
            result.append(Spacer(1,3))
        elif t=="DefinitionList":
            for term,definitions in c:
                result.append(p("<b>"+inline(term)+"</b>"))
                for definition in definitions:result.extend(flows(definition,depth=depth+1))
        elif t=="CodeBlock":result.append(p(escape(c[1]).replace("\n","<br/>").replace(" ","&#160;"),"code"))
        elif t=="HorizontalRule":result.append(HRFlowable(width="100%",thickness=.7,color=accent,spaceBefore=6,spaceAfter=10))
        elif t=="Table":result.extend(table_flow(c))
        elif t=="Div":result.extend(flows(c[1],main=main,depth=depth))
        elif t=="LineBlock":result.append(p("<br/>".join(inline(v) for v in c)))
        elif t=="RawBlock":
            if "pagebreak" in plain(c).lower() and main:result.append(PageBreak())
            else:result.append(textp(plain(c)))
        elif t not in ("Null",""):result.append(textp(plain(c)))
    while result and isinstance(result[-1],PageBreak):result.pop()
    return result
def label(s):
    return s.replace("{series}",data["series"]).replace("{date}",data["date"]).replace("{title}",data["title"])
def one_line(canvas,s,maxwidth):
    s=" ".join(s.split())
    while s and pdfmetrics.stringWidth(s,"Sans",8)>maxwidth:
        s=s[:-1]
    return s if len(s)==len(" ".join(s.split())) else s
def decorate(c,d):
    w,h=d.pagesize
    c.setStrokeColor(colors.HexColor("#DCE4E1"));c.setLineWidth(.65);c.line(margin,h-margin+11,w-margin,h-margin+11)
    c.setFillColor(muted);c.setFont("Sans",8)
    if data["header"]:c.drawString(margin,h-margin+20,one_line(c,label(data["header"]),width))
    c.setStrokeColor(accent);c.line(margin,margin-9,w-margin,margin-9)
    if data["footer"]:c.drawString(margin,margin-23,one_line(c,label(data["footer"]),width-(42 if data["page_numbers"] else 0)))
    if data["page_numbers"]:c.drawRightString(w-margin,margin-23,str(d.page+data["start_page"]-1))
doc=SimpleDocTemplate(sys.argv[2],pagesize=page_size,rightMargin=margin,leftMargin=margin,topMargin=margin+6,bottomMargin=margin+6,title=data["title"],author=data["author"] or "")
story=[]
if data["cover"]:story.append(Spacer(1,50))
if data["series"]:story.append(textp(data["series"],"tag"))
story.append(textp(data["title"],"title"))
if data["subtitle"]:story.append(textp(data["subtitle"],"subtitle"))
meta="  |  ".join(v for v in (data["author"],data["date"]) if v)
if meta:story.append(textp(meta,"small"))
body=flows(data["blocks"],main=True)
if data["cover"] and body:story.append(PageBreak())
story.extend(body)
if notes:
    story.append(textp("Notes","h2"))
    # Notes generated while rendering are numbered in reading order.
    for i,n in enumerate(notes[:1000],1):story.append(p("["+str(i)+"] "+cell_text(n),"note"))
doc.build(story,onFirstPage=decorate,onLaterPages=decorate)
