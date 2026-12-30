package main

import (
 "strings"
 "testing"
 "encoding/json"
)
func TestDefaults(t *testing.T) {
 if err := defaults().validate(); err != nil {t.Fatal(err)}
}
func TestValidation(t *testing.T) {
 o:=defaults();o.TitleColor="white"
 if o.validate()==nil {t.Fatal("expected invalid color")}
 o=defaults();o.Margin=200
 if o.validate()==nil {t.Fatal("expected invalid margin")}
}
func TestPlainText(t *testing.T) {
 text:=normalizeText("An example\r\n\r\nAbstract\r\nText here.\r\n1. First item\r\n[PAGE BREAK]")
 if !strings.Contains(text,"## Abstract")||!strings.Contains(text,"1. First item")||!strings.Contains(text,"[PAGE BREAK]"){t.Fatal(text)}
}
func TestMetadata(t *testing.T) {
 var n Node
 if err:=json.Unmarshal([]byte(`{"t":"MetaInlines","c":[{"t":"Str","c":"A"},{"t":"Space"},{"t":"Str","c":"Paper"}]}`),&n);err!=nil{t.Fatal(err)}
 if nodeText(n)!="A Paper"{t.Fatal(nodeText(n))}
}
