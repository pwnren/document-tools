package main

var appConfig=Config{
 Name: "ResearchVault",
 Slug: "researchvault",
 Kind: "research",
 Description: "A local research library for source documents, notes, reading progress and citation drafts.",
 Port: 8766,
 Fields: []Field{
  {Key:"title", Label:"Source title", Type:"text", Placeholder:"", Required:true, Options:[]string{}},
  {Key:"authors", Label:"Author(s)", Type:"text", Placeholder:"As listed on the source", Required:false, Options:[]string{}},
  {Key:"year", Label:"Publication year", Type:"year", Placeholder:"2027", Required:false, Options:[]string{}},
  {Key:"publisher", Label:"Journal / publisher", Type:"text", Placeholder:"", Required:false, Options:[]string{}},
  {Key:"doi", Label:"DOI", Type:"text", Placeholder:"10.…", Required:false, Options:[]string{}},
  {Key:"url", Label:"Source URL", Type:"text", Placeholder:"", Required:false, Options:[]string{}},
  {Key:"tags", Label:"Tags", Type:"text", Placeholder:"OT, security, theology", Required:false, Options:[]string{}},
  {Key:"status", Label:"Reading status", Type:"select", Placeholder:"", Required:false, Options:[]string{"To read","Reading","Read","Reference"}},
  {Key:"summary", Label:"Summary", Type:"textarea", Placeholder:"", Required:false, Options:[]string{}},
  {Key:"notes", Label:"Notes / quotations / page references", Type:"textarea", Placeholder:"", Required:false, Options:[]string{}},
 },
}
