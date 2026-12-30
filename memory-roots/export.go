package main

import (
 "archive/zip"
 "bytes"
 "context"
 "encoding/xml"
 "errors"
 "fmt"
 "hash/crc32"
 "net/http"
 "io"
 "net/url"
 "os"
 "os/exec"
 "path/filepath"
 "runtime"
 "sort"
 "strings"
 "time"
)

type paragraph struct { Style, Text string }
type exportFile struct { Extension, MIME string; Data []byte }

func memoryDate(m Memory) string {
 switch m.Precision {
 case "year": return fmt.Sprintf("Around %d",m.Year)
 case "range": return fmt.Sprintf("%d–%d",m.Year,m.EndYear)
 case "season":
  if m.Year==0 {return m.Season+" · year unknown"};return fmt.Sprintf("%s %d",m.Season,m.Year)
 case "month": return fmt.Sprintf("%s %d",time.Month(m.Month),m.Year)
 case "exact": return fmt.Sprintf("%s %d, %d",time.Month(m.Month),m.Day,m.Year)
 default:return "Date unknown"
 }
}
func storySort(m []Memory) []Memory {
 out:=append([]Memory{},m...)
 key:=func(m Memory)int{
  month:=m.Month;if month==0{month=map[string]int{"Spring":3,"Summer":6,"Autumn":9,"Winter":12}[m.Season]};return month*32+m.Day
 }
 sort.SliceStable(out,func(i,j int)bool{
  a,b:=out[i],out[j]
  if a.Year!=b.Year{if a.Year==0{return false};if b.Year==0{return true};return a.Year<b.Year}
  if a.Year!=0&&key(a)!=key(b){return key(a)<key(b)}
  return strings.ToLower(a.Title)<strings.ToLower(b.Title)
 })
 return out
}
func storyParagraphs(memories []Memory, single bool) []paragraph{
 title:="My Life Story — MemoryRoots";if single{title="MemoryRoots"}
 p:=[]paragraph{{"Title",title}}
 add:=func(style,s string){p=append(p,paragraph{style,s})}
 for _,m:=range storySort(memories){
  cleanTitle:=strings.Join(strings.Fields(m.Title)," ")
  add("Heading1",cleanTitle)
  status:="Remembering";if m.Status=="ready"{status="Ready to write"}
  confidence:=map[string]string{"clear":"Clear recollection","partial":"Partial recollection","uncertain":"Uncertain","documented":"Supported by a record"}[m.Confidence];if confidence==""{confidence="Not assessed"}
  add("Meta","Date: "+memoryDate(m));add("Meta","Status: "+status);add("Meta","Confidence: "+confidence)
  fields:=[]struct{label,value string}{
   {"Time clues",m.DateNote},{"Where",m.Place},{"Who",m.People},{"What happened",m.What},{"Why / significance",m.Why},{"How it unfolded",m.How},{"Sensory clues",m.Cues},{"How I felt then",m.FeltThen},{"How I feel now",m.FeltNow},{"Scripture",m.Scripture},{"Scripture reflection",m.ScriptureMeaning},{"What I learned",m.Lesson},{"Evidence / sources",m.Evidence},{"Questions to revisit",m.Followup},{"Tags",m.Tags},
  }
  for _,f:=range fields{if strings.TrimSpace(f.value)!=""{
   add("Heading2",f.label)
   for _,line:=range strings.Split(strings.ReplaceAll(strings.ReplaceAll(f.value,"\r\n","\n"),"\r","\n"),"\n"){add("Body",line)}
  }}
 }
 return p
}

func textExport(p []paragraph,md bool)[]byte{
 var b strings.Builder
 for _,x:=range p{
  if md{
   switch x.Style{
   case "Title":b.WriteString("# ")
   case "Heading1":b.WriteString("## ")
   case "Heading2":b.WriteString("### ")
   case "Meta":if i:=strings.Index(x.Text,": ");i>=0{b.WriteString("**"+x.Text[:i]+":** "+x.Text[i+2:]+"\n\n");continue}
   }
  }
  b.WriteString(x.Text);b.WriteString("\n\n")
 };return []byte(b.String())
}
func xmlText(s string)string{
 var b bytes.Buffer
 // Remove control characters which cannot occur in XML 1.0.
 for _,r:=range s {if r==9||r==10||r==13||(r>=32&&r<=0xD7FF)||(r>=0xE000&&r<=0xFFFD)||(r>=0x10000&&r<=0x10FFFF){b.WriteRune(r)}}
 var escaped bytes.Buffer
 _=xml.EscapeText(&escaped,b.Bytes());return escaped.String()
}
type zipPart struct{Name,Content string;Stored bool}
func makeZip(parts []zipPart)([]byte,error){
 var b bytes.Buffer;z:=zip.NewWriter(&b)
 for _,p:=range parts{
  h:=&zip.FileHeader{Name:p.Name,Method:zip.Deflate};if p.Stored{h.Method=zip.Store}
  var w io.Writer;var e error
  if p.Stored{
   h.CRC32=crc32.ChecksumIEEE([]byte(p.Content));h.CompressedSize64=uint64(len(p.Content));h.UncompressedSize64=h.CompressedSize64
   w,e=z.CreateRaw(h)
  }else{w,e=z.CreateHeader(h)}
  if e!=nil{return nil,e};if _,e=w.Write([]byte(p.Content));e!=nil{return nil,e}
 }
 if e:=z.Close();e!=nil{return nil,e};return b.Bytes(),nil
}
const declaration=`<?xml version="1.0" encoding="UTF-8"?>`
const wordNS=`http://schemas.openxmlformats.org/wordprocessingml/2006/main`
func makeDOCX(p []paragraph)([]byte,error){
 var b strings.Builder
 b.WriteString(declaration+`<w:document xmlns:w="`+wordNS+`"><w:body>`)
 for _,x:=range p{
  b.WriteString(`<w:p><w:pPr><w:pStyle w:val="`+x.Style+`"/></w:pPr><w:r><w:t xml:space="preserve">`+xmlText(x.Text)+`</w:t></w:r></w:p>`)
 }
 b.WriteString(`<w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1152" w:right="1152" w:bottom="1152" w:left="1152" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr></w:body></w:document>`)
 styles:=declaration+`<w:styles xmlns:w="`+wordNS+`">
 <w:style w:type="paragraph" w:default="1" w:styleId="Body"><w:name w:val="Body"/><w:pPr><w:spacing w:after="120" w:line="300" w:lineRule="auto"/></w:pPr><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/><w:sz w:val="22"/></w:rPr></w:style>
 <w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/><w:basedOn w:val="Body"/><w:pPr><w:keepNext/><w:spacing w:after="320"/></w:pPr><w:rPr><w:b/><w:color w:val="275F47"/><w:sz w:val="48"/></w:rPr></w:style>
 <w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="Heading 1"/><w:basedOn w:val="Body"/><w:pPr><w:keepNext/><w:spacing w:before="320" w:after="120"/><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:color w:val="275F47"/><w:sz w:val="34"/></w:rPr></w:style>
 <w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="Heading 2"/><w:basedOn w:val="Body"/><w:pPr><w:keepNext/><w:spacing w:before="160" w:after="60"/><w:outlineLvl w:val="1"/></w:pPr><w:rPr><w:b/><w:color w:val="40594A"/><w:sz w:val="24"/></w:rPr></w:style>
 <w:style w:type="paragraph" w:styleId="Meta"><w:name w:val="Memory Metadata"/><w:basedOn w:val="Body"/><w:pPr><w:spacing w:after="40"/></w:pPr><w:rPr><w:color w:val="56645A"/><w:sz w:val="20"/></w:rPr></w:style>
 </w:styles>`
 return makeZip([]zipPart{
  {"[Content_Types].xml",declaration+`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/></Types>`,false},
  {"_rels/.rels",declaration+`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,false},
  {"word/_rels/document.xml.rels",declaration+`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`,false},
  {"word/document.xml",b.String(),false},{"word/styles.xml",styles,false},
 })
}
const odtMIME="application/vnd.oasis.opendocument.text"
const odtNS=`xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"`
func odtText(s string) string{
 // Explicit spaces and tabs preserve indentation in OpenDocument readers.
 var b strings.Builder
 for _,r:=range s{
  if r==' ' {b.WriteString("<text:s/>")}else if r=='\t'{b.WriteString("<text:tab/>")}else{b.WriteString(xmlText(string(r)))}
 };return b.String()
}
func makeODT(p []paragraph)([]byte,error){
 var body strings.Builder
 body.WriteString(declaration+`<office:document-content `+odtNS+` office:version="1.2"><office:body><office:text>`)
 for _,x:=range p{
  text:=odtText(x.Text)
  if x.Style=="Heading1"||x.Style=="Heading2"{
   level:="1";if x.Style=="Heading2"{level="2"}
   body.WriteString(`<text:h text:style-name="`+x.Style+`" text:outline-level="`+level+`">`+text+`</text:h>`)
  }else{body.WriteString(`<text:p text:style-name="`+x.Style+`">`+text+`</text:p>`)}
 }
 body.WriteString(`</office:text></office:body></office:document-content>`)
 styles:=declaration+`<office:document-styles `+odtNS+` office:version="1.2">
 <office:styles>
 <style:default-style style:family="paragraph"><style:paragraph-properties fo:margin-bottom="0.08in" fo:line-height="125%"/><style:text-properties fo:font-family="Liberation Sans" fo:font-size="11pt" fo:color="#22362D"/></style:default-style>
 <style:style style:name="Body" style:family="paragraph"><style:paragraph-properties fo:margin-bottom="0.08in"/></style:style>
 <style:style style:name="Title" style:family="paragraph"><style:paragraph-properties fo:margin-bottom="0.24in" fo:keep-with-next="always"/><style:text-properties fo:font-size="24pt" fo:font-weight="bold" fo:color="#275F47"/></style:style>
 <style:style style:name="Heading1" style:family="paragraph"><style:paragraph-properties fo:margin-top="0.22in" fo:margin-bottom="0.08in" fo:keep-with-next="always"/><style:text-properties fo:font-size="17pt" fo:font-weight="bold" fo:color="#275F47"/></style:style>
 <style:style style:name="Heading2" style:family="paragraph"><style:paragraph-properties fo:margin-top="0.12in" fo:margin-bottom="0.04in" fo:keep-with-next="always"/><style:text-properties fo:font-size="12pt" fo:font-weight="bold" fo:color="#40594A"/></style:style>
 <style:style style:name="Meta" style:family="paragraph"><style:paragraph-properties fo:margin-bottom="0.03in"/><style:text-properties fo:font-size="10pt" fo:color="#56645A"/></style:style>
 </office:styles>
 <office:automatic-styles><style:page-layout style:name="Letter"><style:page-layout-properties fo:page-width="8.5in" fo:page-height="11in" style:print-orientation="portrait" fo:margin="0.8in"/></style:page-layout></office:automatic-styles>
 <office:master-styles><style:master-page style:name="Standard" style:page-layout-name="Letter"/></office:master-styles></office:document-styles>`
 manifest:=declaration+`<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.2"><manifest:file-entry manifest:full-path="/" manifest:media-type="application/vnd.oasis.opendocument.text" manifest:version="1.2"/><manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/><manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/></manifest:manifest>`
 return makeZip([]zipPart{{"mimetype",odtMIME,true},{"content.xml",body.String(),false},{"styles.xml",styles,false},{"META-INF/manifest.xml",manifest,false}})
}
func findOffice()string{
 for _,name:=range []string{"soffice","libreoffice","soffice.exe"}{if path,e:=exec.LookPath(name);e==nil{return path}}
 candidates:=[]string{}
 if runtime.GOOS=="darwin"{candidates=append(candidates,"/Applications/LibreOffice.app/Contents/MacOS/soffice")}
 if runtime.GOOS=="windows"{
  for _,k:=range []string{"ProgramFiles","ProgramFiles(x86)","ProgramW6432"}{if base:=os.Getenv(k);base!=""{candidates=append(candidates,filepath.Join(base,"LibreOffice","program","soffice.exe"))}}
 }
 for _,path:=range candidates{if st,e:=os.Stat(path);e==nil&&!st.IsDir(){return path}}
 return ""
}
func officeConvert(ctx context.Context,office,format string,odt []byte)([]byte,error){
 if office==""{return nil,errors.New("This format needs LibreOffice Writer. On Debian: sudo apt install libreoffice-writer. Then retry the export.")}
 dir,e:=os.MkdirTemp("","memoryroots-export-*");if e!=nil{return nil,e};defer os.RemoveAll(dir)
 input:=filepath.Join(dir,"story.odt");if e=os.WriteFile(input,odt,0600);e!=nil{return nil,e}
 profile:=filepath.ToSlash(filepath.Join(dir,"profile"));if !strings.HasPrefix(profile,"/"){profile="/"+profile}
 profileURL:=(&url.URL{Scheme:"file",Path:profile}).String()
 filter:=map[string]string{"doc":"doc:MS Word 97","pdf":"pdf:writer_pdf_Export"}[format]
 if filter==""{return nil,errors.New("Invalid conversion format.")}
 ctx,cancel:=context.WithTimeout(ctx,90*time.Second);defer cancel()
 cmd:=exec.CommandContext(ctx,office,"-env:UserInstallation="+profileURL,"--headless","--nologo","--nodefault","--nofirststartwizard","--norestore","--convert-to",filter,"--outdir",dir,input)
 if e=cmd.Run();e!=nil{return nil,errors.New("LibreOffice conversion failed or timed out. Check your local Writer installation and retry.")}
 output,e:=os.ReadFile(filepath.Join(dir,"story."+format));if e!=nil{return nil,errors.New("LibreOffice did not create the requested file. Check your Writer installation.")}
 if format=="pdf"&&!bytes.HasPrefix(output,[]byte("%PDF-")){return nil,errors.New("LibreOffice did not produce a valid PDF.")}
 if format=="doc"&&!bytes.HasPrefix(output,[]byte{0xd0,0xcf,0x11,0xe0,0xa1,0xb1,0x1a,0xe1}){return nil,errors.New("LibreOffice did not produce a valid legacy Word document.")}
 return output,nil
}
func buildExport(ctx context.Context,format string,p []paragraph)(exportFile,error){
 var f exportFile;var e error
 switch format{
 case "md":f=exportFile{"md","text/markdown; charset=utf-8",textExport(p,true)}
 case "txt":f=exportFile{"txt","text/plain; charset=utf-8",textExport(p,false)}
 case "docx":f.Extension="docx";f.MIME="application/vnd.openxmlformats-officedocument.wordprocessingml.document";f.Data,e=makeDOCX(p)
 case "odt":f.Extension="odt";f.MIME=odtMIME;f.Data,e=makeODT(p)
 case "doc","pdf":
  f.Extension=format;if format=="doc"{f.MIME="application/msword"}else{f.MIME="application/pdf"}
  var odt []byte;odt,e=makeODT(p);if e==nil{f.Data,e=officeConvert(ctx,findOffice(),format,odt)}
 default:return f,errors.New("Unsupported export format.")
 };return f,e
}
func (s *Store) export(w http.ResponseWriter,r *http.Request){
 if r.Method!="GET"{fail(w,405,"Unsupported request.");return}
 if r.URL.Path=="/api/export/formats"{writeJSON(w,200,map[string]bool{"office":findOffice()!=""});return}
 format:=r.URL.Query().Get("format")
 switch format{case "md","txt","docx","odt","doc","pdf":default:fail(w,400,"Unsupported export format.");return}
 id:=r.URL.Query().Get("id")
 s.mu.Lock();records:=append([]Memory{},s.records...);s.mu.Unlock()
 name:="memoryroots-story"
 if id!=""{
  if !validID(id){fail(w,400,"Invalid memory ID.");return}
  var found []Memory;for _,m:=range records{if m.ID==id{found=append(found,m);break}}
  if len(found)==0{fail(w,404,"Memory not found.");return};records=found;name="memory-"+id[:8]
 }
 if len(records)==0{fail(w,400,"Save a memory before exporting.");return}
 f,e:=buildExport(r.Context(),format,storyParagraphs(records,id!=""))
 if e!=nil{fail(w,500,e);return}
 w.Header().Set("Content-Type",f.MIME);w.Header().Set("Content-Disposition",fmt.Sprintf("attachment; filename=%q",name+"."+f.Extension))
 w.WriteHeader(200);_,_=w.Write(f.Data)
}
