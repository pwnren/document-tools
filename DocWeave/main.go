package main

import (
 "bytes"
 "context"
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "os"
 "os/exec"
 "path/filepath"
 "regexp"
 "strings"
 "time"
 _ "embed"
)

//go:embed renderer.py
var renderer []byte
//go:embed ui.html
var ui string

const maxInput = 40 << 20

type Options struct {
 Title string `json:"title"`
 Subtitle string `json:"subtitle"`
 Author string `json:"author"`
 Date string `json:"date"`
 Series string `json:"series"`
 Paper string `json:"paper"`
 Font string `json:"font"`
 TitleColor string `json:"title_color"`
 HeadingColor string `json:"heading_color"`
 BodyColor string `json:"body_color"`
 AccentColor string `json:"accent_color"`
 Margin float64 `json:"margin"`
 BodySize float64 `json:"body_size"`
 TitleSize float64 `json:"title_size"`
 HeadingSize float64 `json:"heading_size"`
 Spacing float64 `json:"spacing"`
 Align string `json:"align"`
 Header string `json:"header"`
 Footer string `json:"footer"`
 PageNumbers bool `json:"page_numbers"`
 SectionPages bool `json:"section_pages"`
 Cover bool `json:"cover"`
 StartPage int `json:"start_page"`
}
type Node struct { Type string `json:"t"`; Content json.RawMessage `json:"c,omitempty"` }
type Pandoc struct { Meta map[string]Node `json:"meta"`; Blocks []Node `json:"blocks"`; Version []int `json:"pandoc-api-version"` }
type Document struct { Options; Blocks []Node `json:"blocks"` }

func defaults() Options { return Options{Date:time.Now().Format("January 2006"), Series:"CHRISTIAN RESEARCH COLLECTION",Paper:"letter", Font:"serif",TitleColor:"#172E3A",HeadingColor:"#276F66",BodyColor:"#263238",AccentColor:"#A88448",Margin:54,BodySize:11.2,TitleSize:25,HeadingSize:11.3,Spacing:1.46,Align:"left",Footer:"{series}  |  {date}",PageNumbers:true,StartPage:1} }
var colorPattern=regexp.MustCompile("^#[0-9a-fA-F]{6}$")
func (o Options) validate() error {
 for _,c:=range []string{o.TitleColor,o.HeadingColor,o.BodyColor,o.AccentColor} {if !colorPattern.MatchString(c) {return errors.New("Colors must be six-digit hex colors.")}}
 if o.Paper!="letter" && o.Paper!="a4" && o.Paper!="legal" {return errors.New("Unknown page size.")}
 if o.Font!="serif" && o.Font!="sans" && o.Font!="mono" {return errors.New("Unknown font.")}
 if o.Align!="left" && o.Align!="justify" && o.Align!="center" {return errors.New("Unknown alignment.")}
 if !(o.Margin>=36 && o.Margin<=100 && o.BodySize>=9 && o.BodySize<=18 && o.TitleSize>=18 && o.TitleSize<=42 && o.HeadingSize>=10 && o.HeadingSize<=22 && o.Spacing>=1.1 && o.Spacing<=2.2 && o.StartPage>=1 && o.StartPage<=99999) {return errors.New("One or more layout values are outside their supported range.")}
 for _,s:=range []string{o.Title,o.Subtitle,o.Author,o.Date,o.Series,o.Header,o.Footer} {if len(s)>2000 {return errors.New("Title or metadata is too long.")}}
 return nil
}
func run(ctx context.Context,dir,name string,args ...string)([]byte,error){
 cmd:=exec.CommandContext(ctx,name,args...); cmd.Dir=dir
 var errbuf bytes.Buffer; cmd.Stderr=&errbuf
 out,err:=cmd.Output(); if err!=nil {return nil,fmt.Errorf("%s: %w: %s",name,err,strings.TrimSpace(errbuf.String()))}; return out,nil
}
func plain(v any) string {
 switch x:=v.(type){
 case []any: var b strings.Builder; for _,n:=range x {b.WriteString(plain(n))}; return b.String()
 case string: return x
 case map[string]any:
  t,_:=x["t"].(string)
  switch t {case "Str","MetaString": s,_:=x["c"].(string); return s; case "Space","SoftBreak","LineBreak":return " "; case "Link","Image": if a,ok:=x["c"].([]any);ok&&len(a)>1{return plain(a[1])};case "Code","Math":if a,ok:=x["c"].([]any);ok&&len(a)>1{return plain(a[1])}}
  return plain(x["c"])
 };return ""
}
func nodeText(n Node) string {var x any; _=json.Unmarshal(n.Content,&x); if n.Type=="Header" {if a,ok:=x.([]any);ok&&len(a)>2{return plain(a[2])}};return strings.TrimSpace(plain(x))}
var headingWords=regexp.MustCompile(`(?i)^(abstract|introduction|background|methodology|methods|results|discussion|conclusion|references|bibliography|research question|scriptural (and theological foundations|foundation)|biblical foundation|primary scripture|research references|application|reflection|Christian ethical application|contemporary evidence and its limits|reflection and practical discernment|acknowledgements|appendix)(:)?$`)
func normalizeText(s string) string {
 s=strings.ReplaceAll(strings.ReplaceAll(s,"\r\n","\n"),"\r","\n")
 lines:=strings.Split(s,"\n"); var out []string
 for _,line:=range lines {
  t:=strings.TrimSpace(line)
  if t=="[PAGE BREAK]" || t=="[PAGEBREAK]" {out=append(out,"","[PAGE BREAK]","");continue}
  if len(t)>0 && len(t)<=100 && !strings.HasPrefix(t,"#") && (headingWords.MatchString(t)||(len(t)>4&&strings.ToUpper(t)==t&&strings.ToLower(t)!=t&&!strings.ContainsAny(t,".!?"))) {out=append(out,"","## "+strings.TrimSuffix(t,":"),""); continue}
  out=append(out,line)
 }
 return strings.Join(out,"\n")
}
func importDoc(ctx context.Context, dir, input string, o Options)(Document,error){
 if err:=o.validate();err!=nil{return Document{},err}
 ext:=strings.ToLower(filepath.Ext(input)); formats:=map[string]string{".txt":"markdown-raw_html-raw_tex",".md":"markdown-raw_html-raw_tex",".markdown":"markdown-raw_html-raw_tex",".docx":"docx",".odt":"odt",".rtf":"rtf",".html":"html",".htm":"html",".rst":"rst",".org":"org",".epub":"epub"}
 info,err:=os.Stat(input);if err!=nil{return Document{},err};if !info.Mode().IsRegular()||info.Size()>maxInput{return Document{},errors.New("Input must be a regular file under 40 MiB.")}
 b,err:=os.ReadFile(input);if err!=nil{return Document{},err}
 local:="input"+ext
 if ext==".txt"{b=[]byte(normalizeText(string(b)))}
 if err=os.WriteFile(filepath.Join(dir,local),b,0600);err!=nil{return Document{},err}
 if ext==".doc" {
  profile:=(&url.URL{Scheme:"file",Path:filepath.Join(dir,"lo-profile")}).String()
  _,err=run(ctx,dir,"libreoffice", "-env:UserInstallation="+profile,"--headless","--convert-to","docx","--outdir",dir,local);if err!=nil{return Document{},fmt.Errorf("Legacy .doc import requires LibreOffice Writer: %w",err)}
  ext=".docx";local="input.docx"
 }
 format,ok:=formats[ext];if !ok{return Document{},fmt.Errorf("Unsupported format %s. Use TXT, Markdown, DOCX, ODT, RTF, HTML, RST, ORG, EPUB or DOC.",ext)}
 args:=[]string{"--from="+format,"--to=json"};if ext==".docx"||ext==".odt"||ext==".epub"{args=append(args,"--extract-media=media")};args=append(args,local)
 raw,err:=run(ctx,dir,"pandoc",args...);if err!=nil{return Document{},err}
 var p Pandoc;if err=json.Unmarshal(raw,&p);err!=nil{return Document{},err}
 for key,dest:=range map[string]*string{"title":&o.Title,"subtitle":&o.Subtitle,"author":&o.Author,"date":&o.Date}{if *dest==""{if n,ok:=p.Meta[key];ok{*dest=nodeText(n)}}}
 if o.Title!="" && len(p.Blocks)>0 && p.Blocks[0].Type=="Header" && nodeText(p.Meta["title"])=="" {
  var parts []json.RawMessage;_ = json.Unmarshal(p.Blocks[0].Content,&parts);var level int;if len(parts)>0{_ = json.Unmarshal(parts[0],&level)};if level==1&&!headingWords.MatchString(nodeText(p.Blocks[0])){p.Blocks=p.Blocks[1:]}
 }
 if o.Title=="" && len(p.Blocks)>0 {
  n:=p.Blocks[0]; t:=nodeText(n)
  if (n.Type=="Header" || ((ext==".txt"||ext==".md"||ext==".markdown")&&(n.Type=="Para"||n.Type=="Plain"))) && len(t)>0 && len(t)<140 && !strings.HasSuffix(t,".") && !strings.HasSuffix(t,"?") && !headingWords.MatchString(t) {
   o.Title=t;p.Blocks=p.Blocks[1:]
  }
 }
 if o.Title==""{o.Title=strings.ReplaceAll(strings.TrimSuffix(filepath.Base(input),filepath.Ext(input)),"_"," ")}
 if len(p.Blocks)>0 && strings.EqualFold(nodeText(p.Blocks[0]),o.Title) && p.Blocks[0].Type=="Header"{p.Blocks=p.Blocks[1:]}
 return Document{o,p.Blocks},nil
}
func convert(ctx context.Context,input,output string,o Options) error {
 dir,err:=os.MkdirTemp("","docweave-");if err!=nil{return err};defer os.RemoveAll(dir)
 doc,err:=importDoc(ctx,dir,input,o);if err!=nil{return err}
 payload,err:=json.Marshal(doc);if err!=nil{return err}
 if err=os.WriteFile(filepath.Join(dir,"document.json"),payload,0600);err!=nil{return err}
 if err=os.WriteFile(filepath.Join(dir,"renderer.py"),renderer,0600);err!=nil{return err}
 if _,err=run(ctx,dir,"python3","-I","renderer.py","document.json","result.pdf");err!=nil{return err}
 result,err:=os.ReadFile(filepath.Join(dir,"result.pdf"));if err!=nil{return err}
 // Commit only after successful rendering; do not destroy an existing file.
 if _,err=os.Stat(output);err==nil{return fmt.Errorf("Output already exists: %s",output)}else if !os.IsNotExist(err){return err}
 f,err:=os.OpenFile(output,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0644);if err!=nil{return err}
 _,err=f.Write(result);closeErr:=f.Close();if err!=nil||closeErr!=nil{_ = os.Remove(output);if err!=nil{return err};return closeErr};return nil
}
func serve() error {
 token:=make([]byte,24);if _,err:=rand.Read(token);err!=nil{return err};secret:=hex.EncodeToString(token)
 mux:=http.NewServeMux()
 mux.HandleFunc("/",func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/"||r.Method!="GET"{http.NotFound(w,r);return}
  w.Header().Set("Content-Type","text/html; charset=utf-8");w.Header().Set("Cache-Control","no-store");fmt.Fprint(w,strings.ReplaceAll(ui,"__TOKEN__",secret))
 })
 mux.HandleFunc("/convert",func(w http.ResponseWriter,r *http.Request){
  if r.Method!="POST"||r.Header.Get("X-DocWeave-Token")!=secret{http.Error(w,"Invalid request",403);return}
  r.Body=http.MaxBytesReader(w,r.Body,maxInput+(1<<20))
  if err:=r.ParseMultipartForm(4<<20);err!=nil{http.Error(w,"Invalid upload or exceeds 40 MiB",400);return};defer r.MultipartForm.RemoveAll()
  o:=defaults(); if err:=json.Unmarshal([]byte(r.FormValue("options")),&o);err!=nil{http.Error(w,"Invalid settings",400);return}
  dir,err:=os.MkdirTemp("","docweave-upload-");if err!=nil{http.Error(w,"Temporary directory unavailable",500);return};defer os.RemoveAll(dir)
  f,h,err:=r.FormFile("file"); var input string
  if r.FormValue("useText")=="1" {
   if err==nil {f.Close()};input=filepath.Join(dir,"document.md");err=os.WriteFile(input,[]byte(r.FormValue("text")),0600)
  } else if err==nil {
   defer f.Close();input=filepath.Join(dir,filepath.Base(h.Filename));dest,e:=os.OpenFile(input,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e!=nil{err=e}else{_,err=io.Copy(dest,f);e=dest.Close();if err==nil{err=e}}
  }
  if err!=nil{http.Error(w,"Choose a supported file or paste text.",400);return}
  output:=filepath.Join(dir,"preview.pdf");ctx,cancel:=context.WithTimeout(r.Context(),3*time.Minute);defer cancel()
  if err=convert(ctx,input,output,o);err!=nil{http.Error(w,err.Error(),422);return}
  w.Header().Set("Content-Type","application/pdf");w.Header().Set("Cache-Control","no-store");http.ServeFile(w,r,output)
 })
 handler:=http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Host!="127.0.0.1:8765"&&r.Host!="localhost:8765"{http.Error(w,"Use the local address.",403);return};w.Header().Set("X-Content-Type-Options","nosniff");mux.ServeHTTP(w,r)
 })
 fmt.Println("DocWeave is ready: http://127.0.0.1:8765 (Ctrl+C to stop)")
 return (&http.Server{Addr:"127.0.0.1:8765",Handler:handler,ReadHeaderTimeout:10*time.Second,ReadTimeout:60*time.Second,WriteTimeout:4*time.Minute,IdleTimeout:30*time.Second}).ListenAndServe()
}
func main(){
 o:=defaults()
 input:=flag.String("input","","Source file");output:=flag.String("output","","Destination PDF (must not exist)");web:=flag.Bool("serve",false,"Launch local browser interface");config:=flag.String("config","","JSON settings exported from the interface")
 flag.StringVar(&o.Title,"title","","Paper title (automatic if empty)");flag.StringVar(&o.Subtitle,"subtitle","","Subtitle");flag.StringVar(&o.Author,"author","","Author");flag.StringVar(&o.Date,"date",o.Date,"Date label");flag.StringVar(&o.Series,"series",o.Series,"Collection label");flag.StringVar(&o.Paper,"paper",o.Paper,"letter, a4, legal");flag.StringVar(&o.Font,"font",o.Font,"serif, sans, mono");flag.StringVar(&o.TitleColor,"title-color",o.TitleColor,"Hex color");flag.StringVar(&o.HeadingColor,"heading-color",o.HeadingColor,"Hex color");flag.StringVar(&o.BodyColor,"body-color",o.BodyColor,"Hex color");flag.StringVar(&o.AccentColor,"accent-color",o.AccentColor,"Hex color");flag.Float64Var(&o.Margin,"margin",o.Margin,"Margin in points");flag.Float64Var(&o.BodySize,"body-size",o.BodySize,"Body font points");flag.Float64Var(&o.TitleSize,"title-size",o.TitleSize,"Title font points");flag.Float64Var(&o.HeadingSize,"heading-size",o.HeadingSize,"Heading font points");flag.Float64Var(&o.Spacing,"spacing",o.Spacing,"Line-height multiplier");flag.StringVar(&o.Align,"align",o.Align,"left, justify, center");flag.StringVar(&o.Header,"header","","Header text");flag.StringVar(&o.Footer,"footer",o.Footer,"Footer text; {series}, {date}, {title} supported");flag.BoolVar(&o.PageNumbers,"page-numbers",o.PageNumbers,"Print page numbers");flag.BoolVar(&o.SectionPages,"section-pages",false,"Start H1/H2 sections on separate pages");flag.BoolVar(&o.Cover,"cover",false,"Separate title page");flag.IntVar(&o.StartPage,"start-page",1,"First page number")
 flag.Parse()
 if *web||len(os.Args)==1{if err:=serve();err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)};return}
 if *input==""{flag.Usage();os.Exit(2)}
 if *config!=""{b,err:=os.ReadFile(*config);if err!=nil{fatal(err)};if err=json.Unmarshal(b,&o);err!=nil{fatal(err)}}
 if *output==""{*output=strings.TrimSuffix(*input,filepath.Ext(*input))+"_formatted.pdf"}
 if strings.ToLower(filepath.Ext(*output))!=".pdf"{fatal(errors.New("Output must have .pdf extension."))}
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Minute);defer cancel()
 if err:=convert(ctx,*input,*output,o);err!=nil{fatal(err)}
 fmt.Println("Created "+*output)
}
func fatal(err error){fmt.Fprintln(os.Stderr,"DocWeave:",err);os.Exit(1)}
