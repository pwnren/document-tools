package main

import (
 "archive/zip"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "log"
 "math"
 "net/http"
 "os"
 "os/exec"
 "path/filepath"
 "sort"
 "strconv"
 "strings"
 "sync"
 "time"
)

const maxAttachment int64=40<<20
const maxRecords=2000
const maxText=400000
type Attachment struct {
 ID string `json:"id"`
 Name string `json:"name"`
 MIME string `json:"mime"`
 Size int64 `json:"size"`
 SHA256 string `json:"sha256"`
 Indexed bool `json:"indexed"`
}
type Record struct {
 ID string `json:"id"`
 Fields map[string]string `json:"fields"`
 Created string `json:"created"`
 Updated string `json:"updated"`
 Attachments []Attachment `json:"attachments"`
}
type State struct {
 Version int `json:"version"`
 Records []Record `json:"records"`
}
type Store struct{mu sync.Mutex;root string;state State;cfg Config}
func openStore(cfg Config)(*Store,error){
 for _,d:=range []string{cfg.DataDir,filepath.Join(cfg.DataDir,"files"),filepath.Join(cfg.DataDir,"texts")}{
  if err:=os.MkdirAll(d,0700);err!=nil{return nil,err}
 }
 s:=&Store{root:cfg.DataDir,cfg:cfg,state:State{Version:1,Records:[]Record{}}}
 b,err:=os.ReadFile(filepath.Join(s.root,"records.json"))
 if !os.IsNotExist(err){
  if err!=nil{return nil,err}
  if err:=json.Unmarshal(b,&s.state);err!=nil{return nil,fmt.Errorf("records.json is damaged; restore a backup before starting: %w",err)}
  if s.state.Version!=1||len(s.state.Records)>maxRecords{return nil,errors.New("unsupported or oversized data store")}
  seen:=map[string]bool{}
  for i,r:=range s.state.Records{
   if r.Attachments==nil{s.state.Records[i].Attachments=[]Attachment{}}
   if !validID(r.ID)||seen[r.ID]{return nil,errors.New("invalid record ID in data store")};seen[r.ID]=true
   if _,err:=validateFields(cfg,r.Fields);err!=nil{return nil,fmt.Errorf("invalid saved record: %w",err)}
   for _,a:=range r.Attachments{
    if !validID(a.ID)||seen[a.ID]||a.Size<0||a.Size>maxAttachment{return nil,errors.New("invalid attachment in data store")};seen[a.ID]=true
    if _,ok:=fileTypes[strings.ToLower(filepath.Ext(a.Name))];!ok{return nil,errors.New("unsupported attachment in store")}
   }
  }
  if s.state.Records==nil{s.state.Records=[]Record{}}
 }
 return s,nil
}
func (s *Store) persist(next []Record)error{
 payload,err:=json.MarshalIndent(State{Version:1,Records:next},"","  ");if err!=nil{return err}
 f,err:=os.CreateTemp(s.root,".records-*.tmp");if err!=nil{return err};name:=f.Name();defer os.Remove(name)
 if _,err=f.Write(payload);err!=nil{f.Close();return err}
 if err=f.Sync();err!=nil{f.Close();return err}
 if err=f.Close();err!=nil{return err}
 if err=os.Rename(name,filepath.Join(s.root,"records.json"));err!=nil{return err}
 s.state=State{Version:1,Records:next};return nil
}
func copyRecords(src []Record)[]Record{
 next:=make([]Record,len(src));copy(next,src);return next
}
func (s *Store) find(id string)int{for i,r:=range s.state.Records{if r.ID==id{return i}};return -1}
func (s *Store) findAttachment(id string)(int,int){for i,r:=range s.state.Records{for j,a:=range r.Attachments{if a.ID==id{return i,j}}};return -1,-1}
func dateBounds(value string)(time.Time,time.Time,error){
 layouts:=map[int]string{4:"2006",7:"2006-01",10:"2006-01-02"}
 layout,ok:=layouts[len(value)];if !ok{return time.Time{},time.Time{},errors.New("use YYYY, YYYY-MM or YYYY-MM-DD")}
 t,err:=time.Parse(layout,value);if err!=nil||t.Year()<1{return time.Time{},time.Time{},errors.New("invalid date")}
 switch len(value){case 4:return t,t.AddDate(1,0,0).Add(-time.Second),nil;case 7:return t,t.AddDate(0,1,0).Add(-time.Second),nil}
 return t,t.AddDate(0,0,1).Add(-time.Second),nil
}
func validateFields(cfg Config,fields map[string]string)(map[string]string,error){
 if fields==nil{fields=map[string]string{}}
 out:=map[string]string{}
 defs:=map[string]Field{}
 for _,f:=range cfg.Fields{defs[f.Key]=f}
 for k,v:=range fields{
  f,ok:=defs[k];if !ok{return nil,fmt.Errorf("unknown field %q",k)}
  v=strings.TrimSpace(v);limit:=2000;if f.Type=="textarea"{limit=50000}
  if len(v)>limit{return nil,fmt.Errorf("%s is too long",f.Label)}
  if v!=""{
   switch f.Type{
   case "select": found:=false;for _,o:=range f.Options{if v==o{found=true;break}};if !found{return nil,fmt.Errorf("invalid %s",f.Label)}
   case "date": if _,err:=time.Parse("2006-01-02",v);err!=nil{return nil,fmt.Errorf("invalid %s",f.Label)}
   case "partialdate": if _,_,err:=dateBounds(v);err!=nil{return nil,fmt.Errorf("%s: %v",f.Label,err)}
   case "year": n,err:=strconv.Atoi(v);if err!=nil||len(v)!=4||n<1||n>9999{return nil,fmt.Errorf("%s must be a four-digit year",f.Label)}
   case "number": n,err:=strconv.ParseFloat(v,64);if err!=nil||math.IsNaN(n)||math.IsInf(n,0)||n<0||n>1e12{return nil,fmt.Errorf("%s must be a nonnegative number",f.Label)}
   }
  }
  out[k]=v
 }
 for _,f:=range cfg.Fields{if f.Required&&out[f.Key]==""{return nil,fmt.Errorf("%s is required",f.Label)}}
 if cfg.Kind=="timeline"&&out["end"]!=""&&out["start"]!=""{
  start,_,_:=dateBounds(out["start"]);_,end,_:=dateBounds(out["end"])
  if end.Before(start){return nil,errors.New("end date is before the start date")}
 }
 return out,nil
}
func (s *Store) newRecord(fields map[string]string)(Record,error){
 v,err:=validateFields(s.cfg,fields);if err!=nil{return Record{},err}
 id,err:=newID();if err!=nil{return Record{},err}
 now:=time.Now().UTC().Format(time.RFC3339)
 return Record{ID:id,Fields:v,Created:now,Updated:now,Attachments:[]Attachment{}},nil
}
func (s *Store) matches(r Record,q string)bool{
 if q==""{return true}
 for _,v:=range r.Fields{if strings.Contains(strings.ToLower(v),q){return true}}
 for _,a:=range r.Attachments{
  if strings.Contains(strings.ToLower(a.Name),q){return true}
  if a.Indexed{b,err:=os.ReadFile(filepath.Join(s.root,"texts",a.ID+".txt"));if err==nil&&strings.Contains(strings.ToLower(string(b)),q){return true}}
 }
 return false
}
var fileTypes=map[string]string{
 ".pdf":"application/pdf",".txt":"text/plain",".md":"text/plain",".csv":"text/csv",
 ".png":"image/png",".jpg":"image/jpeg",".jpeg":"image/jpeg",".webp":"image/webp",
}
func magicOK(ext string,header []byte)bool{
 switch ext{
 case ".pdf":return strings.Contains(string(header),"%PDF-")
 case ".png":return len(header)>=8&&string(header[:8])=="\x89PNG\r\n\x1a\n"
 case ".jpg",".jpeg":return len(header)>=3&&header[0]==0xff&&header[1]==0xd8&&header[2]==0xff
 case ".webp":return len(header)>=12&&string(header[:4])=="RIFF"&&string(header[8:12])=="WEBP"
 default:return true
 }
}
func (s *Store) indexFile(ctx context.Context,a Attachment,ext string)bool{
 if s.cfg.Kind!="research"{return false}
 file:=filepath.Join(s.root,"files",a.ID+".bin")
 textPath:=filepath.Join(s.root,"texts",a.ID+".txt")
 var raw []byte
 if ext==".txt"||ext==".md"||ext==".csv"{
  f,err:=os.Open(file);if err!=nil{return false};defer f.Close()
  raw,err=io.ReadAll(io.LimitReader(f,maxText));if err!=nil{return false}
 }else if ext==".pdf"{
  tmp,err:=os.CreateTemp(s.root,".excerpt-*.txt");if err!=nil{return false};name:=tmp.Name();tmp.Close();defer os.Remove(name)
  ictx,cancel:=context.WithTimeout(ctx,45*time.Second);defer cancel()
  if cmd,err:=exec.LookPath("pdftotext");err==nil{
   if err:=exec.CommandContext(ictx,cmd,"-f","1","-l","150","-enc","UTF-8",file,name).Run();err!=nil{return false}
  }else{
   // Only a bounded text excerpt is retained; no external network services.
   code:=`import sys
from pypdf import PdfReader
r=PdfReader(sys.argv[1])
if r.is_encrypted: raise ValueError("encrypted PDF")
with open(sys.argv[2],"w",encoding="utf-8") as out:
    left=400000
    for i,p in enumerate(r.pages):
        if i>=150 or left<=0: break
        text=(p.extract_text() or "")[:left]
        out.write(text+"\n")
        left-=len(text)+1
`
   if err:=exec.CommandContext(ictx,pythonExecutable(),"-I","-c",code,file,name).Run();err!=nil{return false}
  }
  f,err:=os.Open(name);if err!=nil{return false};defer f.Close()
  raw,err=io.ReadAll(io.LimitReader(f,maxText));if err!=nil{return false}
 }
 return len(strings.TrimSpace(string(raw)))>0&&os.WriteFile(textPath,raw,0600)==nil
}
func registerApp(mux *http.ServeMux,cfg Config)error{
 s,err:=openStore(cfg);if err!=nil{return err}
 mux.HandleFunc("/api/records",func(w http.ResponseWriter,r *http.Request){
  switch r.Method{
  case "GET":
   q:=strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
   s.mu.Lock();rows:=make([]Record,0,len(s.state.Records));for _,rec:=range s.state.Records{if s.matches(rec,q){rows=append(rows,rec)}};s.mu.Unlock()
   writeJSON(w,200,rows)
  case "POST":
   var request struct{ID string `json:"id"`;Fields map[string]string `json:"fields"`}
   if err:=decodeJSON(w,r,&request,1<<20);err!=nil{problem(w,400,"Invalid record: "+err.Error());return}
   s.mu.Lock();defer s.mu.Unlock()
   next:=copyRecords(s.state.Records)
   var rec Record
   var err error
   if request.ID==""{
    if len(next)>=maxRecords{problem(w,409,"Record limit reached.");return}
    rec,err=s.newRecord(request.Fields);if err!=nil{problem(w,400,err.Error());return};next=append(next,rec)
   }else{
    i:=s.find(request.ID);if i<0{problem(w,404,"Record not found.");return}
    fields,e:=validateFields(cfg,request.Fields);if e!=nil{problem(w,400,e.Error());return}
    rec=next[i];rec.Fields=fields;rec.Updated=time.Now().UTC().Format(time.RFC3339);next[i]=rec
   }
   if err:=s.persist(next);err!=nil{problem(w,500,"Could not save: "+err.Error());return}
   writeJSON(w,200,rec)
  default:problem(w,405,"Method not allowed.")
  }
 })
 mux.HandleFunc("/api/records/",func(w http.ResponseWriter,r *http.Request){
  if !method(w,r,"DELETE"){return};id:=strings.TrimPrefix(r.URL.Path,"/api/records/")
  s.mu.Lock();defer s.mu.Unlock()
  i:=s.find(id);if i<0{problem(w,404,"Record not found.");return}
  rec:=s.state.Records[i];next:=append(copyRecords(s.state.Records[:i]),s.state.Records[i+1:]...)
  if err:=s.persist(next);err!=nil{problem(w,500,"Could not save removal.");return}
  for _,a:=range rec.Attachments{_ = os.Remove(filepath.Join(s.root,"files",a.ID+".bin"));_ = os.Remove(filepath.Join(s.root,"texts",a.ID+".txt"))}
  writeJSON(w,200,map[string]bool{"ok":true})
 })
 mux.HandleFunc("/api/import",func(w http.ResponseWriter,r *http.Request){
  if !method(w,r,"POST"){return}
  var in []map[string]string
  if err:=decodeJSON(w,r,&in,8<<20);err!=nil{problem(w,400,"Invalid import: "+err.Error());return}
  if len(in)==0{problem(w,400,"No records to import.");return}
  s.mu.Lock();defer s.mu.Unlock()
  if len(in)+len(s.state.Records)>maxRecords{problem(w,409,"Import would exceed 2,000 records.");return}
  next:=copyRecords(s.state.Records)
  for i,fields:=range in{rec,err:=s.newRecord(fields);if err!=nil{problem(w,400,fmt.Sprintf("Row %d: %v",i+1,err));return};next=append(next,rec)}
  if err:=s.persist(next);err!=nil{problem(w,500,"Could not save imported records.");return}
  writeJSON(w,200,map[string]int{"imported":len(in)})
 })
 mux.HandleFunc("/api/attachments",func(w http.ResponseWriter,r *http.Request){
  if !method(w,r,"POST"){return}
  id:=r.URL.Query().Get("record")
  r.Body=http.MaxBytesReader(w,r.Body,maxAttachment+(1<<20))
  if err:=r.ParseMultipartForm(2<<20);err!=nil{problem(w,400,"Upload too large or invalid (40 MiB maximum).");return}
  defer r.MultipartForm.RemoveAll()
  f,h,err:=r.FormFile("file");if err!=nil{problem(w,400,"Choose a file.");return};defer f.Close()
  name:=safeName(h.Filename);ext:=strings.ToLower(filepath.Ext(name));typ,ok:=fileTypes[ext]
  if !ok{problem(w,400,"Supported attachments: PDF, TXT, MD, CSV, PNG, JPG and WebP.");return}
  if h.Size>maxAttachment||h.Size==0{problem(w,400,"Attachment must be 1 byte to 40 MiB.");return}
  var head [1024]byte;n,_:=f.Read(head[:]);if !magicOK(ext,head[:n]){problem(w,400,"File signature does not match its extension.");return}
  if _,err:=f.Seek(0,io.SeekStart);err!=nil{problem(w,400,"Could not read attachment.");return}
  aid,err:=newID();if err!=nil{problem(w,500,"Could not create attachment ID.");return}
  path:=filepath.Join(s.root,"files",aid+".bin");out,err:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
  if err!=nil{problem(w,500,"Could not store attachment.");return}
  keep:=false;defer func(){if !keep{_ = os.Remove(path);_ = os.Remove(filepath.Join(s.root,"texts",aid+".txt"))}}()
  hash:=sha256.New();size,err:=io.Copy(io.MultiWriter(out,hash),io.LimitReader(f,maxAttachment+1));closeErr:=out.Close()
  if err!=nil||closeErr!=nil||size>maxAttachment||size==0{problem(w,400,"Could not save attachment or size limit exceeded.");return}
  a:=Attachment{ID:aid,Name:name,MIME:typ,Size:size,SHA256:hex.EncodeToString(hash.Sum(nil))}
  a.Indexed=s.indexFile(r.Context(),a,ext)
  s.mu.Lock();defer s.mu.Unlock()
  i:=s.find(id);if i<0{problem(w,404,"Save a record before adding attachments.");return}
  next:=copyRecords(s.state.Records);rec:=next[i]
  if len(rec.Attachments)>=20{problem(w,409,"Maximum 20 attachments per record.");return}
  rec.Attachments=append(append([]Attachment{},rec.Attachments...),a);rec.Updated=time.Now().UTC().Format(time.RFC3339);next[i]=rec
  if err:=s.persist(next);err!=nil{problem(w,500,"Could not save attachment metadata.");return}
  keep=true;writeJSON(w,200,a)
 })
 mux.HandleFunc("/api/attachments/",func(w http.ResponseWriter,r *http.Request){
  id:=strings.TrimPrefix(r.URL.Path,"/api/attachments/");s.mu.Lock();defer s.mu.Unlock()
  i,j:=s.findAttachment(id);if i<0{problem(w,404,"Attachment not found.");return}
  a:=s.state.Records[i].Attachments[j]
  switch r.Method{
  case "GET":
   w.Header().Set("Content-Type",a.MIME);w.Header().Set("Content-Disposition",attachmentHeader(a.Name));http.ServeFile(w,r,filepath.Join(s.root,"files",a.ID+".bin"))
  case "DELETE":
   next:=copyRecords(s.state.Records);rec:=next[i];atts:=append([]Attachment{},rec.Attachments[:j]...);atts=append(atts,rec.Attachments[j+1:]...);rec.Attachments=atts;rec.Updated=time.Now().UTC().Format(time.RFC3339);next[i]=rec
   if err:=s.persist(next);err!=nil{problem(w,500,"Could not remove attachment.");return};_ = os.Remove(filepath.Join(s.root,"files",a.ID+".bin"));_ = os.Remove(filepath.Join(s.root,"texts",a.ID+".txt"));writeJSON(w,200,map[string]bool{"ok":true})
  default:problem(w,405,"Method not allowed.")
  }
 })
 mux.HandleFunc("/api/backup",func(w http.ResponseWriter,r *http.Request){
  if !method(w,r,"GET"){return}
  s.mu.Lock();defer s.mu.Unlock()
  // Check all expected files before starting the ZIP response.
  paths:=[]string{};for _,rec:=range s.state.Records{for _,a:=range rec.Attachments{
   paths=append(paths,"files/"+a.ID+".bin");if a.Indexed{paths=append(paths,"texts/"+a.ID+".txt")}
  }}
  sort.Strings(paths);for _,p:=range paths{if info,err:=os.Stat(filepath.Join(s.root,filepath.FromSlash(p)));err!=nil||!info.Mode().IsRegular(){problem(w,409,"A saved attachment is missing; inspect the data directory before backing up.");return}}
  data,err:=json.MarshalIndent(s.state,"","  ");if err!=nil{problem(w,500,"Could not create backup.");return}
  w.Header().Set("Content-Type","application/zip");w.Header().Set("Content-Disposition",attachmentHeader(cfg.Slug+"-backup.zip"))
  z:=zip.NewWriter(w)
  entry,e:=z.Create("records.json");if e==nil{_,e=entry.Write(data)}
  if e==nil{entry,e=z.Create("RESTORE.txt");if e==nil{_,e=io.WriteString(entry,"Stop the app. Back up any existing data directory. Extract this ZIP into an empty data directory. Launch the app with -data pointing to that directory, or replace the existing data only after checking the backup.\n")}}
  for _,p:=range paths{
   if e!=nil{break};f,err:=os.Open(filepath.Join(s.root,filepath.FromSlash(p)));if err!=nil{e=err;break}
   entry,e=z.Create(p);if e==nil{_,e=io.Copy(entry,f)};f.Close()
  }
  if err:=z.Close();err!=nil&&e==nil{e=err};if e!=nil{log.Printf("backup interrupted: %v",e)}
 })
 return nil
}
