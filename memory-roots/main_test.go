package main

import (
 "bytes"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "testing"
)

func TestDates(t *testing.T){
 for _,tc:=range []struct{m Memory;ok bool}{
  {Memory{Title:"A memory",Precision:"unknown"},true},
  {Memory{Title:"A memory",Precision:"season",Season:"Winter"},true},
  {Memory{Title:"A memory",Precision:"year",Year:2020},true},
  {Memory{Title:"A memory",Precision:"range",Year:2022,EndYear:2020},false},
  {Memory{Title:"A memory",Precision:"exact",Year:2024,Month:2,Day:29},true},
  {Memory{Title:"A memory",Precision:"exact",Year:2023,Month:2,Day:29},false},
  {Memory{Title:"",Precision:"unknown"},false},
 }{if e:=normalize(&tc.m);(e==nil)!=tc.ok{t.Errorf("%+v: %v",tc.m,e)}}
}

func TestJournal(t *testing.T){
 dir:=t.TempDir();s,e:=loadStore(dir);if e!=nil{t.Fatal(e)}
 h:=setup(s,"8791")
 call:=func(method,path string,body any)*httptest.ResponseRecorder{
  b,_:=json.Marshal(body);r:=httptest.NewRequest(method,"http://127.0.0.1:8791"+path,bytes.NewReader(b))
  r.Header.Set("Content-Type","application/json");w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 w:=call("POST","/api/memories",Memory{Title:"First",Precision:"season",Season:"Summer",Scripture:"Psalm 34:18"})
 if w.Code!=201{t.Fatalf("create: %d %s",w.Code,w.Body.String())}
 var m Memory;if e=json.Unmarshal(w.Body.Bytes(),&m);e!=nil{t.Fatal(e)};if !validID(m.ID){t.Fatal("missing ID")}
 m.Title="Updated";m.Lesson="Patience"
 w=call("PUT","/api/memories/"+m.ID,m);if w.Code!=200{t.Fatalf("update: %s",w.Body.String())}
 w=call("GET","/api/backup",nil);var a Archive;if e=json.Unmarshal(w.Body.Bytes(),&a);e!=nil||len(a.Memories)!=1{t.Fatalf("backup: %v",e)}
 w=call("POST","/api/import",a);if w.Code!=200{t.Fatalf("import: %s",w.Body.String())}
 var results map[string]int;_ = json.Unmarshal(w.Body.Bytes(),&results);if results["skipped"]!=1{t.Fatal(results)}
 other,e:=loadStore(dir);if e!=nil||len(other.records)!=1||other.records[0].Title!="Updated"{t.Fatalf("persistence failed: %v",e)}
 w=call("DELETE","/api/memories/"+m.ID,nil);if w.Code!=200{t.Fatal(w.Body.String())}
 other,e=loadStore(dir);if e!=nil||len(other.records)!=0{t.Fatalf("delete persistence failed: %v",e)}
}
func TestLocalOnly(t *testing.T){
 s,e:=loadStore(t.TempDir());if e!=nil{t.Fatal(e)}
 h:=setup(s,"8791")
 for _,url:=range []string{"http://bad.test:8791/api/memories","http://127.0.0.1:8792/api/memories"}{
   w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest(http.MethodGet,url,nil));if w.Code!=403{t.Fatal(w.Code)}
 }
 r:=httptest.NewRequest("GET","http://127.0.0.1:8791/api/memories",nil);r.Header.Set("Origin","http://bad.test");w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=403{t.Fatal(w.Code)}
}
