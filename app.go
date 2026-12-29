package main

import (
 "context"
 _ "embed"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
 "strings"
 "time"
)

//go:embed pdf_engine.py
var pdfEngine []byte

const maxPDFSize int64=128<<20
type Job struct{
 Operation string `json:"operation"`
 Range string `json:"range"`
 Group int `json:"group"`
 Rotation int `json:"rotation"`
 Page int `json:"page"`
 Note string `json:"note"`
 X float64 `json:"x"`
 Y float64 `json:"y"`
}
func validateJob(j Job,files int)error{
 allowed:=map[string]bool{"inspect":true,"merge":true,"extract":true,"split":true,"rotate":true,"compress":true,"annotate":true,"text":true}
 if !allowed[j.Operation]{return errors.New("unknown PDF operation")}
 if files<1||files>20{return errors.New("choose between 1 and 20 PDF files")}
 if j.Operation!="merge"&&j.Operation!="inspect"&&files!=1{return errors.New("this operation requires exactly one PDF")}
 if len(j.Range)>1000||len(j.Note)>4000{return errors.New("page range or note is too long")}
 if j.Operation=="split"&&(j.Group<1||j.Group>1000){return errors.New("pages per file must be between 1 and 1000")}
 if j.Operation=="rotate"&&j.Rotation!=90&&j.Rotation!=180&&j.Rotation!=270{return errors.New("rotation must be 90, 180 or 270 degrees")}
 if j.Operation=="annotate"&&(j.Page<1||strings.TrimSpace(j.Note)==""||j.X<0||j.Y<0||j.X>2000||j.Y>2000){return errors.New("provide a page, a note and coordinates between 0 and 2000")}
 if j.Operation=="extract"&&strings.TrimSpace(j.Range)==""{return errors.New("enter a page range such as 1,4-6,2")}
 return nil
}
func registerApp(mux *http.ServeMux,cfg Config)error{
 mux.HandleFunc("/api/status",func(w http.ResponseWriter,r *http.Request){if method(w,r,"GET"){writeJSON(w,200,map[string]bool{"pdfEngine":checkPython()})}})
 mux.HandleFunc("/api/pdf",func(w http.ResponseWriter,r *http.Request){
  if !method(w,r,"POST"){return}
  r.Body=http.MaxBytesReader(w,r.Body,maxPDFSize+(2<<20))
  if err:=r.ParseMultipartForm(4<<20);err!=nil{problem(w,400,"Invalid upload or total size exceeds 128 MiB.");return};defer r.MultipartForm.RemoveAll()
  var j Job;d:=json.NewDecoder(strings.NewReader(r.FormValue("job")));d.DisallowUnknownFields();if err:=d.Decode(&j);err!=nil{problem(w,400,"Invalid job options.");return}
  uploads:=r.MultipartForm.File["files"]
  if err:=validateJob(j,len(uploads));err!=nil{problem(w,400,err.Error());return}
  dir,err:=os.MkdirTemp("","pdf-toolkit-");if err!=nil{problem(w,500,"Could not create temporary workspace.");return};defer os.RemoveAll(dir)
  var names []string
  for i,h:=range uploads{
   if h.Size<5||h.Size>maxPDFSize||!strings.EqualFold(filepath.Ext(h.Filename),".pdf"){problem(w,400,"Choose valid PDF files.");return}
   f,err:=h.Open();if err!=nil{problem(w,400,"Could not read PDF.");return}
   head:=make([]byte,1024);n,_:=f.Read(head);if !strings.Contains(string(head[:n]),"%PDF-"){f.Close();problem(w,400,"A file is not a PDF.");return}
   if _,err=f.Seek(0,io.SeekStart);err!=nil{f.Close();problem(w,400,"Could not read PDF.");return}
   target:=filepath.Join(dir,fmt.Sprintf("input-%02d.pdf",i+1));out,err:=os.OpenFile(target,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
   if err!=nil{f.Close();problem(w,500,"Could not create temporary file.");return}
   size,err:=io.Copy(out,io.LimitReader(f,maxPDFSize+1));closeErr:=out.Close();f.Close()
   if err!=nil||closeErr!=nil||size>maxPDFSize{problem(w,400,"Could not save input PDF.");return}
   names=append(names,safeName(h.Filename))
  }
  payload,err:=json.Marshal(struct{Job;Names []string `json:"names"`}{j,names});if err!=nil{problem(w,500,"Could not create job.");return}
  if err:=os.WriteFile(filepath.Join(dir,"job.json"),payload,0600);err!=nil{problem(w,500,"Could not save job.");return}
  if err:=os.WriteFile(filepath.Join(dir,"engine.py"),pdfEngine,0600);err!=nil{problem(w,500,"Could not load PDF engine.");return}
  ctx,cancel:=context.WithTimeout(r.Context(),4*time.Minute);defer cancel()
  cmd:=exec.CommandContext(ctx,pythonExecutable(),"-I","engine.py","job.json");cmd.Dir=dir
  output,err:=cmd.CombinedOutput()
  if err!=nil{
   msg:=strings.TrimSpace(string(output));if len(msg)>1800{msg=msg[:1800]}
   if ctx.Err()!=nil{msg="Job timed out or was cancelled."}
   if msg==""{msg="PDF engine unavailable. Run the installer and ensure Python/pypdf are installed: "+err.Error()}
   problem(w,422,msg);return
  }
  switch j.Operation{
  case "inspect":
   b,err:=os.ReadFile(filepath.Join(dir,"result.json"));if err!=nil||!json.Valid(b){problem(w,500,"PDF inspection failed.");return}
   w.Header().Set("Content-Type","application/json");_,_=w.Write(b);return
  }
  ext:=".pdf";typ:="application/pdf"
  if j.Operation=="split"{ext=".zip";typ="application/zip"}else if j.Operation=="text"{ext=".txt";typ="text/plain; charset=utf-8"}
  result:=filepath.Join(dir,"result"+ext);info,err:=os.Stat(result)
  if err!=nil||info.Size()==0{problem(w,500,"PDF engine returned no output.");return}
  w.Header().Set("Content-Type",typ)
  w.Header().Set("Content-Disposition",attachmentHeader("pdf-toolkit-"+j.Operation+ext))
  w.Header().Set("X-Input-Bytes",strconv.FormatInt(sumSizes(uploadsSizes(dir,len(uploads))),10))
  w.Header().Set("X-Output-Bytes",strconv.FormatInt(info.Size(),10))
  http.ServeFile(w,r,result)
 })
 return nil
}
func uploadsSizes(dir string,n int)[]int64{a:=[]int64{};for i:=0;i<n;i++{if f,err:=os.Stat(filepath.Join(dir,fmt.Sprintf("input-%02d.pdf",i+1)));err==nil{a=append(a,f.Size())}};return a}
func sumSizes(a []int64)int64{var n int64;for _,v:=range a{n+=v};return n}
