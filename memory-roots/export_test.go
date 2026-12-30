package main

import (
 "archive/zip"
 "bytes"
 "context"
 "encoding/xml"
 "io"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)
func TestStoryParagraphs(t *testing.T){
 p:=storyParagraphs([]Memory{
  {Title:"Unknown year",Precision:"season",Season:"Summer",Lesson:"Patience"},
  {Title:"Later",Precision:"year",Year:2021},
  {Title:"Earlier",Precision:"year",Year:2020,Scripture:"Psalm 34:18",What:"A & B < C\nSecond line"},
 },false)
 md:=string(textExport(p,true))
 if !strings.Contains(md,"### Scripture\n\nPsalm 34:18")||!strings.Contains(md,"### What I learned\n\nPatience"){t.Fatal(md)}
 if strings.Index(md,"## Earlier")>strings.Index(md,"## Later")||strings.Index(md,"## Later")>strings.Index(md,"## Unknown year"){t.Fatal("Incorrect chronology.")}
 if !strings.Contains(md,"Summer · year unknown"){t.Fatal("Unknown year was lost.")}
}
func TestNativeExports(t *testing.T){
 p:=storyParagraphs([]Memory{{Title:"Unicode — memory & <test>",What:"First line\nSecond line",Scripture:"Psalm 34:18"}},false)
 for _,format:=range []string{"docx","odt","md","txt"}{
  f,e:=buildExport(context.Background(),format,p);if e!=nil{t.Fatal(e)};if len(f.Data)==0||f.Extension!=format{t.Fatal(format)}
  if format!="docx"&&format!="odt"{continue}
  z,e:=zip.NewReader(bytes.NewReader(f.Data),int64(len(f.Data)));if e!=nil{t.Fatal(e)}
  if format=="odt"&&(z.File[0].Name!="mimetype"||z.File[0].Method!=zip.Store){t.Fatal("ODT mimetype must be first and uncompressed.")}
  body:=""
  for _,item:=range z.File{
   if !strings.HasSuffix(item.Name,".xml")&&!strings.HasSuffix(item.Name,".rels"){continue}
   r,e:=item.Open();if e!=nil{t.Fatal(e)}
   data,e:=io.ReadAll(r);r.Close();if e!=nil{t.Fatal(e)}
   d:=xml.NewDecoder(bytes.NewReader(data));for {_,e=d.Token();if e==io.EOF{break};if e!=nil{t.Fatalf("%s invalid XML: %v",item.Name,e)}}
   if item.Name=="word/document.xml"||item.Name=="content.xml"{body=string(data)}
  }
  if !strings.Contains(body,"Psalm")||!strings.Contains(body,"&amp;")||!strings.Contains(body,"&lt;"){t.Fatal("Missing or unescaped document text.")}
 }
}
func TestExportHTTP(t *testing.T){
 s,e:=loadStore(t.TempDir());if e!=nil{t.Fatal(e)}
 s.records=[]Memory{{ID:"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",Title:"Event",Precision:"unknown",Lesson:"Patience"}}
 h:=setup(s,"8791")
 for _,format:=range []string{"docx","odt","md","txt"}{
  w:=httptest.NewRecorder();r:=httptest.NewRequest(http.MethodGet,"http://127.0.0.1:8791/api/export?format="+format+"&id="+s.records[0].ID,nil);h.ServeHTTP(w,r)
  if w.Code!=200||!strings.Contains(w.Header().Get("Content-Disposition"),"memory-aaaaaaaa."+format){t.Fatal(w.Code,w.Body.String())}
 }
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest(http.MethodGet,"http://127.0.0.1:8791/api/export?format=invalid",nil));if w.Code!=400{t.Fatal(w.Code)}
}
func TestLibreOfficeConversions(t *testing.T){
 office:=findOffice();if office==""{t.Skip("LibreOffice Writer not installed")}
 p:=storyParagraphs([]Memory{{Title:"Example memory",What:"One line of text",Lesson:"Patience"}},false)
 odt,e:=makeODT(p);if e!=nil{t.Fatal(e)}
 for _,format:=range []string{"doc","pdf"}{data,e:=officeConvert(context.Background(),office,format,odt);if e!=nil{t.Fatal(format,e)};if len(data)==0{t.Fatal(format)}}
}
