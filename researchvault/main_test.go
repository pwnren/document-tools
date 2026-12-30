package main
import (
 "testing"
 "strings"
 "bytes"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "archive/zip"
 "mime/multipart"
)
func TestID(t *testing.T){ id,err:=newID();if err!=nil||!validID(id){t.Fatal(id,err)};if validID("../x"){t.Fatal("accepted invalid ID")} }
func TestSafeName(t *testing.T){if got:=safeName("folder/test.pdf");got!="test.pdf"{t.Fatal(got)};if strings.Contains(safeName("folder\\test.pdf"),"folder"){t.Fatal("unsafe file name")}}
func TestRecordStorage(t *testing.T){
 cfg:=appConfig;cfg.DataDir=t.TempDir()
 s,err:=openStore(cfg);if err!=nil{t.Fatal(err)}
 fields:=map[string]string{"title":"Test record"}
 if cfg.Kind=="timeline"{fields["start"]="2026-02"}
 r,err:=s.newRecord(fields);if err!=nil{t.Fatal(err)}
 if err:=s.persist([]Record{r});err!=nil{t.Fatal(err)}
 reopened,err:=openStore(cfg);if err!=nil{t.Fatal(err)}
 if len(reopened.state.Records)!=1||reopened.state.Records[0].Fields["title"]!="Test record"{t.Fatal("record not retained")}
 if _,err:=validateFields(cfg,map[string]string{"title":""});err==nil{t.Fatal("accepted blank title")}
}
func TestPartialDates(t *testing.T){if _,_,err:=dateBounds("2026-02-30");err==nil{t.Fatal("invalid date")};_,end,err:=dateBounds("2024-02");if err!=nil||end.Day()!=29{t.Fatal(end,err)}}


func TestRecordAPI(t *testing.T) {
 cfg:=appConfig;cfg.DataDir=t.TempDir()
 mux:=http.NewServeMux()
 if err:=registerApp(mux,cfg);err!=nil{t.Fatal(err)}
 fields:=map[string]string{"title":"Searchable fixture","notes":"test notes"}
 if cfg.Kind=="timeline"{fields["start"]="2026-05-12"}
 request,_:=json.Marshal(map[string]any{"id":"","fields":fields})
 res:=httptest.NewRecorder();mux.ServeHTTP(res,httptest.NewRequest("POST","/api/records",bytes.NewReader(request)))
 if res.Code!=200{t.Fatalf("create record: %d %s",res.Code,res.Body.String())}
 var rec Record
 if err:=json.Unmarshal(res.Body.Bytes(),&rec);err!=nil||!validID(rec.ID){t.Fatal(err,rec.ID)}
 var upload bytes.Buffer
 form:=multipart.NewWriter(&upload)
 f,err:=form.CreateFormFile("file","example.txt");if err!=nil{t.Fatal(err)}
 if _,err:=f.Write([]byte("local indexed attachment"));err!=nil{t.Fatal(err)}
 if err:=form.Close();err!=nil{t.Fatal(err)}
 req:=httptest.NewRequest("POST","/api/attachments?record="+rec.ID,&upload)
 req.Header.Set("Content-Type",form.FormDataContentType())
 res=httptest.NewRecorder();mux.ServeHTTP(res,req)
 if res.Code!=200{t.Fatalf("attach: %d %s",res.Code,res.Body.String())}
 res=httptest.NewRecorder();mux.ServeHTTP(res,httptest.NewRequest("GET","/api/records?q=searchable",nil))
 if res.Code!=200{t.Fatal(res.Code)}
 var found []Record
 if err:=json.Unmarshal(res.Body.Bytes(),&found);err!=nil||len(found)!=1||len(found[0].Attachments)!=1{t.Fatal("search or attachment failed",err)}
 if cfg.Kind=="research"{
  res=httptest.NewRecorder();mux.ServeHTTP(res,httptest.NewRequest("GET","/api/records?q=indexed",nil))
  if err:=json.Unmarshal(res.Body.Bytes(),&found);err!=nil||len(found)!=1{t.Fatal("attachment text search failed",err)}
 }
 res=httptest.NewRecorder();mux.ServeHTTP(res,httptest.NewRequest("GET","/api/backup",nil))
 if res.Code!=200{t.Fatal(res.Code)}
 z,err:=zip.NewReader(bytes.NewReader(res.Body.Bytes()),int64(res.Body.Len()));if err!=nil||len(z.File)<3{t.Fatal("backup ZIP invalid",err)}
 res=httptest.NewRecorder();mux.ServeHTTP(res,httptest.NewRequest("DELETE","/api/records/"+rec.ID,nil))
 if res.Code!=200{t.Fatal(res.Code)}
}
