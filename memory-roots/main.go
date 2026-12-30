package main

import (
 "crypto/rand"
 "embed"
 "encoding/hex"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "io"
 "io/fs"
 "log"
 "net"
 "net/http"
 "os"
 "os/exec"
 "path/filepath"
 "runtime"
 "strconv"
 "strings"
 "sync"
 "time"
)

//go:embed web/*
var assets embed.FS

type Memory struct {
 ID string `json:"id"`
 Title string `json:"title"`
 Precision string `json:"precision"`
 Year int `json:"year"`
 EndYear int `json:"endYear"`
 Month int `json:"month"`
 Day int `json:"day"`
 Season string `json:"season"`
 DateNote string `json:"dateNote"`
 Place string `json:"place"`
 People string `json:"people"`
 What string `json:"what"`
 Why string `json:"why"`
 How string `json:"how"`
 FeltThen string `json:"feltThen"`
 FeltNow string `json:"feltNow"`
 Scripture string `json:"scripture"`
 ScriptureMeaning string `json:"scriptureMeaning"`
 Lesson string `json:"lesson"`
 Cues string `json:"cues"`
 Evidence string `json:"evidence"`
 Followup string `json:"followup"`
 Confidence string `json:"confidence"`
 Tags string `json:"tags"`
 Status string `json:"status"`
 Created string `json:"created"`
 Updated string `json:"updated"`
}
type Archive struct {
 Version int `json:"version"`
 Memories []Memory `json:"memories"`
}
type Store struct {
 mu sync.Mutex
 path string
 records []Memory
}

func validID(s string) bool {
 if len(s)!=32 {return false}
 _,e:=hex.DecodeString(s);return e==nil
}
func newID() (string,error) {
 b:=make([]byte,16); if _,e:=rand.Read(b);e!=nil{return "",e};return hex.EncodeToString(b),nil
}
func normalize(m *Memory) error {
 m.Title=strings.TrimSpace(m.Title)
 if m.Title=="" || len([]rune(m.Title))>160 {return errors.New("Enter a title (1–160 characters).")}
 if m.Year<0 || m.Year>9999 || m.EndYear<0 || m.EndYear>9999 {return errors.New("Enter a valid year.")}
 switch m.Precision {
 case "", "unknown": m.Precision="unknown";m.Year=0;m.EndYear=0;m.Month=0;m.Day=0;m.Season=""
 case "year": if m.Year==0{return errors.New("Enter a year.")};m.EndYear=0;m.Month=0;m.Day=0;m.Season=""
 case "range": if m.Year==0||m.EndYear<m.Year{return errors.New("Enter a valid year range.")};m.Month=0;m.Day=0;m.Season=""
 case "season":
  if m.Season!="Spring"&&m.Season!="Summer"&&m.Season!="Autumn"&&m.Season!="Winter"{return errors.New("Choose a season.")};m.EndYear=0;m.Month=0;m.Day=0
 case "month","exact":
  if m.Year==0||m.Month<1||m.Month>12{return errors.New("Enter a year and month.")}
  m.EndYear=0;m.Season=""
  if m.Precision=="exact" {
   if m.Day<1||m.Day>31{return errors.New("Enter a valid day.")}
   d:=time.Date(m.Year,time.Month(m.Month),m.Day,0,0,0,0,time.UTC)
   if d.Month()!=time.Month(m.Month)||d.Day()!=m.Day{return errors.New("That calendar date does not exist.")}
  } else {m.Day=0}
 default: return errors.New("Invalid date precision.")
 }
 if m.Status=="" {m.Status="remembering"}
 if m.Status!="remembering"&&m.Status!="ready"{return errors.New("Invalid status.")}
 if m.Confidence=="" {m.Confidence="unspecified"}
 switch m.Confidence {case "unspecified","clear","partial","uncertain","documented":default:return errors.New("Invalid confidence.")}
 b,e:=json.Marshal(m);if e!=nil{return e};if len(b)>512*1024{return errors.New("This memory is too large (512 KB limit).")}
 return nil
}
func loadStore(dir string)(*Store,error){
 if e:=os.MkdirAll(dir,0700);e!=nil{return nil,e}
 s:=&Store{path:filepath.Join(dir,"memories.json"),records:[]Memory{}}
 b,e:=os.ReadFile(s.path)
 if os.IsNotExist(e){return s,nil};if e!=nil{return nil,e}
 var a Archive
 if e=json.Unmarshal(b,&a);e!=nil{return nil,fmt.Errorf("cannot read existing archive (not overwritten): %w",e)}
 if a.Version!=1{return nil,errors.New("Unsupported archive version.")}
 seen:=map[string]bool{}
 for i:=range a.Memories{
  m:=&a.Memories[i];if !validID(m.ID)||seen[m.ID]{return nil,errors.New("Archive has invalid or duplicate IDs.")}
  if e=normalize(m);e!=nil{return nil,fmt.Errorf("invalid saved memory: %w",e)};seen[m.ID]=true
 }
 if a.Memories!=nil{s.records=a.Memories};return s,nil
}
func (s *Store) commit(records []Memory) error{
 b,e:=json.MarshalIndent(Archive{1,records},"","  ");if e!=nil{return e}
 f,e:=os.CreateTemp(filepath.Dir(s.path),".memoryroots-*.tmp");if e!=nil{return e}
 tmp:=f.Name();defer os.Remove(tmp)
 if _,e=f.Write(b);e!=nil{f.Close();return e}
 if e=f.Sync();e!=nil{f.Close();return e};if e=f.Close();e!=nil{return e}
 if e=os.Rename(tmp,s.path);e!=nil{return e}
 s.records=records;return nil
}
func writeJSON(w http.ResponseWriter,code int,v any){
 w.Header().Set("Content-Type","application/json; charset=utf-8");w.WriteHeader(code);_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter,code int,e any){writeJSON(w,code,map[string]string{"error":fmt.Sprint(e)})}
func decode(w http.ResponseWriter,r *http.Request,v any,limit int64)error{
 if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")),"application/json"){return errors.New("Expected application/json.")}
 r.Body=http.MaxBytesReader(w,r.Body,limit);d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if e:=d.Decode(v);e!=nil{return e};var extra any;if e:=d.Decode(&extra);e!=io.EOF{return errors.New("Expected a single JSON object.")};return nil
}
func (s *Store) api(w http.ResponseWriter,r *http.Request){
 s.mu.Lock();defer s.mu.Unlock()
 if r.URL.Path=="/api/backup"&&r.Method=="GET" {
  w.Header().Set("Content-Disposition","attachment; filename=\"memoryroots-backup.json\"");writeJSON(w,200,Archive{1,s.records});return
 }
 if r.URL.Path=="/api/import"&&r.Method=="POST"{
  var a Archive
  if e:=decode(w,r,&a,32<<20);e!=nil{fail(w,400,e);return}
  if a.Version!=1{fail(w,400,"Unsupported backup version.");return}
  seen:=map[string]bool{};for _,m:=range s.records{seen[m.ID]=true}
  next:=append([]Memory{},s.records...);added,skipped:=0,0
  for _,m:=range a.Memories{
   if !validID(m.ID){fail(w,400,"A backup entry has an invalid ID.");return}
   if e:=normalize(&m);e!=nil{fail(w,400,e);return}
   if seen[m.ID]{skipped++;continue};seen[m.ID]=true
   next=append(next,m);added++
  }
  if added>0 {if e:=s.commit(next);e!=nil{fail(w,500,"Could not save backup import.");return}}
  writeJSON(w,200,map[string]int{"added":added,"skipped":skipped});return
 }
 if r.URL.Path=="/api/memories" {
  switch r.Method{
  case "GET":writeJSON(w,200,s.records);return
  case "POST":
   var m Memory;if e:=decode(w,r,&m,1<<20);e!=nil{fail(w,400,e);return}
   if e:=normalize(&m);e!=nil{fail(w,400,e);return}
   id,e:=newID();if e!=nil{fail(w,500,"Could not create an ID.");return}
   m.ID=id;m.Created=time.Now().UTC().Format(time.RFC3339Nano);m.Updated=m.Created
   next:=append(append([]Memory{},s.records...),m);if e=s.commit(next);e!=nil{fail(w,500,"Could not save memory.");return}
   writeJSON(w,201,m);return
  }
 }
 if strings.HasPrefix(r.URL.Path,"/api/memories/"){
  id:=strings.TrimPrefix(r.URL.Path,"/api/memories/")
  i:=-1;for j,m:=range s.records{if m.ID==id{i=j;break}}
  if i<0{fail(w,404,"Memory not found.");return}
  switch r.Method{
  case "PUT":
   var m Memory;if e:=decode(w,r,&m,1<<20);e!=nil{fail(w,400,e);return}
   if e:=normalize(&m);e!=nil{fail(w,400,e);return}
   old:=s.records[i];m.ID=id;m.Created=old.Created;m.Updated=time.Now().UTC().Format(time.RFC3339Nano)
   next:=append([]Memory{},s.records...);next[i]=m
   if e:=s.commit(next);e!=nil{fail(w,500,"Could not save memory.");return};writeJSON(w,200,m);return
  case "DELETE":
   next:=append([]Memory{},s.records[:i]...);next=append(next,s.records[i+1:]...)
   if e:=s.commit(next);e!=nil{fail(w,500,"Could not delete memory.");return};writeJSON(w,200,map[string]bool{"deleted":true});return
  }
 }
 fail(w,405,"Unsupported request.")
}
func setup(s *Store,port string) http.Handler{
 sub,_:=fs.Sub(assets,"web")
 mux:=http.NewServeMux()
 mux.HandleFunc("/api/export",s.export)
 mux.HandleFunc("/api/export/formats",s.export)
 mux.HandleFunc("/api/",s.api)
 mux.Handle("/",http.FileServer(http.FS(sub)))
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  host, p, e:=net.SplitHostPort(r.Host)
  if e!=nil || p!=port || (host!="127.0.0.1"&&host!="localhost"){
   fail(w,403,"Local requests only.");return
  }
  if origin:=r.Header.Get("Origin");origin!=""&&origin!="http://"+r.Host{
   fail(w,403,"Cross-origin requests are not allowed.");return
  }
  if r.Header.Get("Sec-Fetch-Site")=="cross-site"{fail(w,403,"Cross-site requests are not allowed.");return}
  w.Header().Set("Content-Security-Policy","default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
  w.Header().Set("X-Content-Type-Options","nosniff")
  w.Header().Set("Referrer-Policy","no-referrer")
  w.Header().Set("Cache-Control","no-store")
  mux.ServeHTTP(w,r)
 })
}
func launch(url string){
 var cmd *exec.Cmd
 switch runtime.GOOS{case "windows":cmd=exec.Command("rundll32","url.dll,FileProtocolHandler",url);case "darwin":cmd=exec.Command("open",url);default:cmd=exec.Command("xdg-open",url)}
 if e:=cmd.Start();e!=nil{log.Printf("Open %s in your browser.",url)}
}
func main(){
 config,e:=os.UserConfigDir();if e!=nil{log.Fatal(e)}
 dir:=flag.String("data",filepath.Join(config,"MemoryRoots"),"Directory for local data")
 port:=flag.Int("port",8791,"Local HTTP port, or 0 for automatic")
 noBrowser:=flag.Bool("no-browser",false,"Do not open browser")
 flag.Parse()
 s,e:=loadStore(*dir);if e!=nil{log.Fatal(e)}
 l,e:=net.Listen("tcp",net.JoinHostPort("127.0.0.1",strconv.Itoa(*port)));if e!=nil{log.Fatal(e)}
 actual:=strconv.Itoa(l.Addr().(*net.TCPAddr).Port);url:="http://127.0.0.1:"+actual
 fmt.Printf("MemoryRoots is ready at %s\nData: %s\nPress Ctrl+C to stop.\n",url,*dir)
 if !*noBrowser{go launch(url)}
 srv:=&http.Server{Handler:setup(s,actual),ReadHeaderTimeout:5*time.Second,ReadTimeout:30*time.Second,WriteTimeout:120*time.Second,IdleTimeout:60*time.Second}
 log.Fatal(srv.Serve(l))
}

