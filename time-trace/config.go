package main

var appConfig=Config{
 Name: "TimeTrace",
 Slug: "timetrace",
 Kind: "timeline",
 Description: "A chronological organizer for personal milestones, projects and research timelines.",
 Port: 8790,
 Fields: []Field{
  {Key:"title", Label:"Event title", Type:"text", Placeholder:"", Required:true, Options:[]string{}},
  {Key:"start", Label:"Start date", Type:"partialdate", Placeholder:"", Required:true, Options:[]string{}},
  {Key:"end", Label:"End date (optional)", Type:"partialdate", Placeholder:"", Required:false, Options:[]string{}},
  {Key:"category", Label:"Category", Type:"select", Placeholder:"", Required:false, Options:[]string{"Personal","Career","Education","Learning","Travel","Faith","Family","Health","Research","Project","Other"}},
  {Key:"location", Label:"Location", Type:"text", Placeholder:"", Required:false, Options:[]string{}},
  {Key:"tags", Label:"Tags", Type:"text", Placeholder:"milestone, project, memory", Required:false, Options:[]string{}},
  {Key:"source", Label:"Source / reference", Type:"text", Placeholder:"", Required:false, Options:[]string{}},
  {Key:"notes", Label:"Event description / notes", Type:"textarea", Placeholder:"", Required:false, Options:[]string{}},
 },
}
