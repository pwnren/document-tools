'use strict';
const $=id=>document.getElementById(id);
const form=$('memoryForm');
const keys=['title','precision','year','endYear','month','day','season','dateNote','place','people','what','why','how','feltThen','feltNow','scripture','scriptureMeaning','lesson','cues','evidence','followup','confidence','tags','status'];
const nums=new Set(['year','endYear','month','day']);
const months=['','January','February','March','April','May','June','July','August','September','October','November','December'];
let memories=[],current=null,dirty=false,busy=false,noticeTimer;
const empty=()=>Object.fromEntries(keys.map(k=>[k,k==='precision'?'unknown':k==='confidence'?'unspecified':k==='status'?'remembering':nums.has(k)?0:'']));
function notice(msg,error=false){clearTimeout(noticeTimer);const n=$('notice');n.textContent=msg;n.hidden=false;n.classList.toggle('error',error);if(!error)noticeTimer=setTimeout(()=>n.hidden=true,5500);}
async function request(url,method='GET',body){
 const opts={method,headers:{Accept:'application/json'}};
 if(body!==undefined){opts.headers['Content-Type']='application/json';opts.body=JSON.stringify(body);}
 const res=await fetch(url,opts);let data;try{data=await res.json();}catch{throw new Error('The local server returned an unexpected response.');}
 if(!res.ok)throw new Error(data.error||'Request failed.');return data;
}
function dateLabel(m){
 const y=m.year||'';
 switch(m.precision){
  case 'range':return y+'–'+m.endYear;
  case 'season':return m.season+(y?' '+y:' · year unknown');
  case 'month':return months[m.month]+' '+y;
  case 'exact':return months[m.month]+' '+m.day+', '+y;
  case 'year':return 'Around '+y;
  default:return 'Date unknown';
 }
}
function readForm(){const m={};for(const k of keys){const v=form.elements[k].value;m[k]=nums.has(k)?Number(v)||0:v.trim();}return m;}
function dateControls(){
 const mode=form.elements.precision.value;
 $('dateFields').hidden=mode==='unknown';
 const visible={year:mode!=='unknown',endYear:mode==='range',season:mode==='season',month:mode==='month'||mode==='exact',day:mode==='exact'};
 for(const [k,show] of Object.entries(visible)){const ctrl=form.elements[k];$(k+'Wrap').hidden=!show;ctrl.disabled=!show;ctrl.required=show&&!(k==='year'&&mode==='season');}
}
function markDirty(){dirty=true;$('saveState').textContent='Unsaved changes';}
function mayLeave(){if(busy)return false;return !dirty||confirm('Leave this memory without saving your changes?');}
function setForm(m){
 for(const k of keys)form.elements[k].value=nums.has(k)?(m[k]||''):(m[k]??'');
 dateControls();
}
function openMemory(m){
 if(!mayLeave())return;
 current=m?m.id:null;setForm(m||empty());dirty=false;
 $('welcome').hidden=true;$('editor').hidden=false;
 $('editorKicker').textContent=m?'YOUR MEMORY':'NEW MEMORY';
 $('editorHeading').textContent=m?m.title:'Capture a memory';
 $('editorMeta').textContent=m?dateLabel(m)+' · '+(m.status==='ready'?'Ready to write':'Remembering'):"Only the title is required; skip what you don't remember.";
 $('delete').hidden=!m;$('exportOne').hidden=!m;
 $('saveState').textContent=m?'Saved on this device':'Not saved yet';
 for(const id of ['eventPrompt','feelingPrompt','faithPrompt'])$(id).hidden=true;
 renderTimeline();window.scrollTo({top:0,behavior:'instant'});if(!m)form.elements.title.focus({preventScroll:true});
}
function showWelcome(){current=null;dirty=false;$('editor').hidden=true;$('welcome').hidden=false;renderTimeline();}
function yearGroup(m){return m.year?String(m.year):'Year unknown';}
function sortKey(m){const season={Spring:3,Summer:6,Autumn:9,Winter:12};return (m.month||season[m.season]||0)*32+(m.day||0);}
function sortMem(list,mode=$('order').value){
 return [...list].sort((a,b)=>{
  if(mode==='edited')return (b.updated||'').localeCompare(a.updated||'');
  if(!a.year&&!b.year)return a.title.localeCompare(b.title);
  if(!a.year)return 1;if(!b.year)return -1;
  const diff=a.year-b.year||sortKey(a)-sortKey(b)||a.title.localeCompare(b.title);
  return mode==='newest'?-diff:diff;
 });
}
function make(tag,cls,str){const el=document.createElement(tag);if(cls)el.className=cls;if(str!==undefined)el.textContent=str;return el;}
function renderTimeline(){
 const timeline=$('timeline'),prev=$('yearFilter').value;
 const years=[...new Set(memories.map(m=>m.year).filter(Boolean))].sort((a,b)=>b-a);
 $('yearFilter').replaceChildren(new Option('All years',''),new Option('Year unknown','unknown'),...years.map(y=>new Option(String(y),String(y))));
 if([...$('yearFilter').options].some(o=>o.value===prev))$('yearFilter').value=prev;
 const search=$('search').value.toLocaleLowerCase().trim(),year=$('yearFilter').value,status=$('statusFilter').value,mode=$('order').value;
 const filtered=sortMem(memories.filter(m=>{
  const searchText=[...keys.map(k=>m[k]),dateLabel(m)].join(' ').toLocaleLowerCase();
  return (!search||search.split(/\s+/).every(term=>searchText.includes(term)))&&(!status||status===m.status)&&(!year||(year==='unknown'?!m.year:m.year===Number(year)||(m.precision==='range'&&Number(year)>=m.year&&Number(year)<=m.endYear)));
 }),mode);
 $('count').textContent=filtered.length===memories.length?String(memories.length):filtered.length+'/'+memories.length;
 timeline.replaceChildren();
 if(!filtered.length){timeline.append(make('p','empty',memories.length?'No memories match your filters.':'Your timeline is waiting for its first memory.'));return;}
 let group='';
 for(const m of filtered){
  const y=yearGroup(m);
  if(mode!=='edited'&&y!==group){timeline.append(make('div','year-heading',y));group=y;}
  const b=make('button','memory-item'+(m.id===current?' active':''));b.type='button';b.setAttribute('aria-pressed',String(m.id===current));
  b.append(make('span','item-date',dateLabel(m)+(m.status==='ready'?' · Ready':'')),make('span','item-title',m.title));
  const summary=m.what||m.lesson||m.people||m.tags||m.dateNote;
  if(summary)b.append(make('span','item-preview',summary.replace(/\s+/g,' ')));
  b.onclick=()=>openMemory(m);timeline.append(b);
 }
}
async function refresh(){memories=await request('/api/memories');renderTimeline();}
form.addEventListener('input',()=>{markDirty();if(document.activeElement===form.elements.title)$('editorHeading').textContent=form.elements.title.value.trim()||'Capture a memory';});
form.elements.precision.addEventListener('change',dateControls);
form.addEventListener('submit',async e=>{
 e.preventDefault();if(busy)return;
 busy=true;$('save').disabled=true;$('save').textContent='Saving…';
 try{
  const m=await request(current?'/api/memories/'+current:'/api/memories',current?'PUT':'POST',readForm());
  const i=memories.findIndex(x=>x.id===m.id);if(i<0)memories.push(m);else memories[i]=m;
  current=m.id;dirty=false;setForm(m);$('editorKicker').textContent='YOUR MEMORY';$('editorHeading').textContent=m.title;
  $('editorMeta').textContent=dateLabel(m)+' · '+(m.status==='ready'?'Ready to write':'Remembering');
  $('saveState').textContent='Saved on this device';$('delete').hidden=false;$('exportOne').hidden=false;
  renderTimeline();notice('Memory saved.');
 }catch(e){notice(e.message,true);$('saveState').textContent='Not saved — please try again';window.scrollTo({top:0,behavior:'smooth'});}
 finally{busy=false;$('save').disabled=false;$('save').textContent='Save memory';}
});
$('delete').onclick=async()=>{
 if(busy||!current||!confirm('Permanently delete this memory? Back it up first if you want to keep a copy.'))return;
 busy=true;try{await request('/api/memories/'+current,'DELETE');memories=memories.filter(m=>m.id!==current);showWelcome();notice('Memory deleted.');}catch(e){notice(e.message,true);}finally{busy=false;}
};
for(const id of ['newTop','newWelcome'])$(id).onclick=()=>openMemory(null);
for(const id of ['search','yearFilter','statusFilter','order'])$(id).addEventListener(id==='search'?'input':'change',renderTimeline);
document.querySelectorAll('[data-prompt]').forEach(b=>{b.setAttribute('aria-expanded','false');b.onclick=()=>{const prompt=$(b.dataset.prompt+'Prompt');prompt.hidden=!prompt.hidden;b.setAttribute('aria-expanded',String(!prompt.hidden));};});
function download(filename,content,type='text/markdown;charset=utf-8'){
 const blob=new Blob([content],{type}),url=URL.createObjectURL(blob),a=document.createElement('a');a.href=url;a.download=filename;document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
}
let exportID=null, exporting=false, officeAvailable=null;
const formatInfo={
 docx:'Editable Microsoft Word document. Also opens in LibreOffice Writer.',
 doc:'Legacy Microsoft Word 97–2003 binary document. Requires local LibreOffice Writer.',
 odt:'Editable OpenDocument Text file, the native LibreOffice Writer format.',
 pdf:'Fixed-layout document for reading, printing, or sharing. Requires local LibreOffice Writer.',
 md:'Markdown text for DocWeave, Obsidian, and Markdown editors.',
 txt:'Simple text compatible with nearly any editor.'
};
function showFormatHint(){
 const format=$('exportFormat').value;
 let hint=formatInfo[format];
 if((format==='doc'||format==='pdf')&&officeAvailable===false)hint+=' Writer was not detected. On Debian: sudo apt install libreoffice-writer';
 $('formatHint').textContent=hint;
}
function openExport(id=null){
 exportID=id;officeAvailable=null;
 $('exportTitle').textContent=id?'Export memory':'Export story';
 $('exportScope').textContent=id?'Export this saved memory.':'Export '+memories.length+' saved '+(memories.length===1?'memory':'memories')+' in chronological order.';
 $('exportError').hidden=true;showFormatHint();
 $('exportDialog').showModal();
 request('/api/export/formats').then(data=>{officeAvailable=data.office;showFormatHint();}).catch(()=>{});
}
function closeExport(){if(!exporting)$('exportDialog').close();}
$('exportFormat').onchange=()=>{$('exportError').hidden=true;showFormatHint();};
$('closeExport').onclick=closeExport;$('cancelExport').onclick=closeExport;
$('exportDialog').addEventListener('cancel',e=>{if(exporting)e.preventDefault();});
$('exportOne').onclick=()=>{
 if(dirty){notice('Save your edits first so the export includes them.',true);return;}
 if(current)openExport(current);
};
$('exportAll').onclick=()=>{
 if(!memories.length){notice('Save a memory before exporting your story.',true);return;}
 if(dirty&&!confirm('Export saved memories only? The current unsaved edits will not be included.'))return;
 openExport();
};
$('downloadExport').onclick=async()=>{
 if(exporting)return;
 exporting=true;const format=$('exportFormat').value;
 for(const id of ['downloadExport','cancelExport','closeExport','exportFormat'])$(id).disabled=true;
 $('downloadExport').textContent='Exporting…';$('exportError').hidden=true;
 try{
  const params=new URLSearchParams({format});if(exportID)params.set('id',exportID);
  const res=await fetch('/api/export?'+params.toString());
  if(!res.ok){let message='Export failed. Please try again.';try{const data=await res.json();message=data.error||message;}catch{}throw new Error(message);}
  const blob=await res.blob();
  download((exportID?'memory-'+exportID.slice(0,8):'memoryroots-story')+'.'+format,blob,blob.type);
  $('exportDialog').close();notice('Export downloaded.');
 }catch(e){$('exportError').textContent=e.message;$('exportError').hidden=false;}
 finally{exporting=false;for(const id of ['downloadExport','cancelExport','closeExport','exportFormat'])$(id).disabled=false;$('downloadExport').textContent='Export';}
};
$('backup').onclick=async()=>{try{const a=await request('/api/backup');download('memoryroots-backup-'+new Date().toISOString().slice(0,10)+'.json',JSON.stringify(a,null,2),'application/json');notice('Backup downloaded. Keep it somewhere private.');}catch(e){notice(e.message,true);}};
$('import').onclick=()=>{if(!busy)$('file').click();};
$('file').onchange=async e=>{
 const file=e.target.files[0];e.target.value='';if(!file||busy)return;
 if(dirty){notice('Save or discard your unsaved edits before importing.',true);return;}
 if(file.size>32*1024*1024){notice('Backup exceeds the 32 MB import limit.',true);return;}
 try{
  const a=JSON.parse(await file.text());if(a.version!==1||!Array.isArray(a.memories))throw new Error('This is not a MemoryRoots backup.');
  if(!confirm('Merge '+a.memories.length+' memories? Existing memory IDs will be skipped, not replaced.'))return;
  busy=true;const result=await request('/api/import','POST',a);await refresh();notice('Imported '+result.added+' memories; skipped '+result.skipped+' already present.');
 }catch(e){notice(e.message,true);}finally{busy=false;}
};
window.addEventListener('beforeunload',e=>{if(dirty){e.preventDefault();e.returnValue='';}});
refresh().catch(e=>notice('Cannot load memories: '+e.message,true));
