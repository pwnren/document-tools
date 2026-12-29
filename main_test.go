package main
import (
 "testing"
 "strings"
)
func TestID(t *testing.T){ id,err:=newID();if err!=nil||!validID(id){t.Fatal(id,err)};if validID("../x"){t.Fatal("accepted invalid ID")} }
func TestSafeName(t *testing.T){if got:=safeName("folder/test.pdf");got!="test.pdf"{t.Fatal(got)};if strings.Contains(safeName("folder\\test.pdf"),"folder"){t.Fatal("unsafe file name")}}
func TestJobs(t *testing.T){
 if err:=validateJob(Job{Operation:"merge"},2);err!=nil{t.Fatal(err)}
 if err:=validateJob(Job{Operation:"extract",Range:"1-2"},1);err!=nil{t.Fatal(err)}
 if err:=validateJob(Job{Operation:"extract"},1);err==nil{t.Fatal("empty selection")}
 if err:=validateJob(Job{Operation:"rotate",Rotation:45},1);err==nil{t.Fatal("invalid rotation")}
 if err:=validateJob(Job{Operation:"split",Group:0},1);err==nil{t.Fatal("invalid split")}
}
