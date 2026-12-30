package main

import (
 "bytes"
 "crypto/rand"
 "embed"
 "encoding/hex"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "io"
 "log"
 "mime"
 "net"
 "net/http"
 "os"
 "os/exec"
 "path/filepath"
 "runtime"
 "strconv"
 "strings"
 "time"
)

//go:embed web/*
var web embed.FS

type Config struct {
 Name string `json:"name"`
 Slug string `json:"slug"`
 Kind string `json:"kind"`
 Port int `json:"port"`
 Description string `json:"description"`
 DataDir string `json:"dataDir,omitempty"`
 Fields []Field `json:"fields,omitempty"`
}
type Field struct {
 Key string `json:"key"`
 Label string `json:"label"`
 Type string `json:"type"`
 Placeholder string `json:"placeholder,omitempty"`
 Required bool `json:"required,omitempty"`
 Options []string `json:"options,omitempty"`
}

func newID() (string,error) {
 var b [16]byte
 if _,err:=rand.Read(b[:]);err!=nil{return "",err}
 return hex.EncodeToString(b[:]),nil
}
func validID(s string) bool { if len(s)!=32{return false};_,err:=hex.DecodeString(s);return err==nil }
func writeJSON(w http.ResponseWriter,status int,value any) {
 w.Header().Set("Content-Type","application/json; charset=utf-8")
 w.WriteHeader(status)
 if err:=json.NewEncoder(w).Encode(value);err!=nil{log.Printf("write response: %v",err)}
}
func problem(w http.ResponseWriter,status int,message string) {writeJSON(w,status,map[string]string{"error":message})}
func decodeJSON(w http.ResponseWriter,r *http.Request,target any,limit int64) error {
 r.Body=http.MaxBytesReader(w,r.Body,limit)
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if err:=d.Decode(target);err!=nil{return err}
 if err:=d.Decode(new(any));err!=io.EOF{return errors.New("unexpected trailing JSON")}
 return nil
}
func method(w http.ResponseWriter,r *http.Request,allowed string) bool {
 if r.Method!=allowed{w.Header().Set("Allow",allowed);problem(w,405,"Method not allowed.");return false}
 return true
}
func pythonExecutable() string {
 if p:=os.Getenv("TIMETRACE_PYTHON");p!=""{return p}
 if exe,err:=os.Executable();err==nil{
  path:=filepath.Join(filepath.Dir(exe),".venv","bin","python")
  if runtime.GOOS=="windows"{path=filepath.Join(filepath.Dir(exe),".venv","Scripts","python.exe")}
  if _,err:=os.Stat(path);err==nil{return path}
 }
 if runtime.GOOS=="windows"{return "python"}
 return "python3"
}
func checkPython() bool {
 return exec.Command(pythonExecutable(),"-I","-c","import pypdf").Run()==nil
}
func safeName(s string) string {
 s=filepath.Base(strings.ReplaceAll(s,"\\","/"))
 s=strings.Map(func(r rune) rune {if r<32||r==127{return -1};return r},s)
 if s==""||s=="."||s==".."||s=="/"{return "file"}
 if len([]rune(s))>180{s=string([]rune(s)[:180])}
 return s
}
func attachmentHeader(name string) string {
 return mime.FormatMediaType("attachment",map[string]string{"filename":safeName(name)})
}

func main(){
 port:=flag.Int("port",appConfig.Port,"Loopback HTTP port")
 data:=flag.String("data","","Custom local data directory")
 flag.Parse()
 if *port<1024||*port>65535{log.Fatal("port must be between 1024 and 65535")}
 cfg:=appConfig;cfg.Port=*port
 if cfg.Kind!="pdf"{
  if *data==""{d,err:=os.UserConfigDir();if err!=nil{log.Fatal(err)};*data=filepath.Join(d,cfg.Name)}
  abs,err:=filepath.Abs(*data);if err!=nil{log.Fatal(err)};cfg.DataDir=abs
 }
 token,err:=newID();if err!=nil{log.Fatal(err)}
 mux:=http.NewServeMux()
 mux.HandleFunc("/",func(w http.ResponseWriter,r *http.Request){
  if r.Method!="GET"&&r.Method!="HEAD"{problem(w,405,"Method not allowed.");return}
  switch r.URL.Path{
  case "/":
   raw,err:=web.ReadFile("web/index.html");if err!=nil{http.Error(w,"Interface unavailable.",500);return}
   w.Header().Set("Content-Type","text/html; charset=utf-8")
   w.Header().Set("Cache-Control","no-store")
   html:=bytes.ReplaceAll(raw,[]byte("__TOKEN__"),[]byte(token))
   _,_=w.Write(html)
  case "/app.js","/style.css":
   raw,err:=web.ReadFile("web"+r.URL.Path);if err!=nil{http.NotFound(w,r);return}
   if r.URL.Path=="/app.js"{w.Header().Set("Content-Type","application/javascript; charset=utf-8")}else{w.Header().Set("Content-Type","text/css; charset=utf-8")}
   w.Header().Set("Cache-Control","no-cache");_,_=w.Write(raw)
  default:http.NotFound(w,r)
  }
 })
 mux.HandleFunc("/healthz",func(w http.ResponseWriter,r *http.Request){
  if !method(w,r,"GET"){return};w.Header().Set("Content-Type","text/plain");_,_=io.WriteString(w,cfg.Slug+"-ready")
 })
 mux.HandleFunc("/api/config",func(w http.ResponseWriter,r *http.Request){if method(w,r,"GET"){writeJSON(w,200,cfg)}})
 if err:=registerApp(mux,cfg);err!=nil{log.Fatal(err)}
 host:=net.JoinHostPort("127.0.0.1",strconv.Itoa(*port))
 localhost:=net.JoinHostPort("localhost",strconv.Itoa(*port))
 handler:=http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Host!=host&&r.Host!=localhost{http.Error(w,"Loopback access only.",403);return}
  w.Header().Set("X-Content-Type-Options","nosniff")
  w.Header().Set("X-Frame-Options","DENY")
  w.Header().Set("Referrer-Policy","no-referrer")
  w.Header().Set("Content-Security-Policy","default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; frame-src blob:")
  if strings.HasPrefix(r.URL.Path,"/api/"){
   w.Header().Set("Cache-Control","no-store")
   if r.Header.Get("X-TimeTrace-Token")!=token{problem(w,403,"Invalid session. Refresh the page.");return}
   if origin:=r.Header.Get("Origin");origin!=""&&origin!="http://"+r.Host{problem(w,403,"Cross-origin request blocked.");return}
  }
  mux.ServeHTTP(w,r)
 })
 listener,err:=net.Listen("tcp4",host);if err!=nil{log.Fatalf("Cannot listen on http://%s: %v",host,err)}
 defer listener.Close()
 fmt.Printf("%s is ready at http://%s\n",cfg.Name,host)
 if cfg.DataDir!=""{fmt.Printf("Data: %s\n",cfg.DataDir)}
 fmt.Println("Press Ctrl+C to stop.")
 server:=&http.Server{Handler:handler,ReadHeaderTimeout:10*time.Second,ReadTimeout:5*time.Minute,WriteTimeout:8*time.Minute,IdleTimeout:30*time.Second,MaxHeaderBytes:32<<10}
 log.Fatal(server.Serve(listener))
}
