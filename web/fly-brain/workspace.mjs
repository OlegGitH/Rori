// Server snapshots are authoritative. Browser drafts are read only after project authorization.
const fields=new Set(["id","title","status","category","phase","x","y","shortDescription","fullDescription","achievements","impact","scientificValue","publicAttention","difficulty","dependencies","nextStep","notes","priority","impactScore","feasibilityScore","progress","tags"]);
export function validIdea(item){return item&&typeof item==="object"&&!Array.isArray(item)&&Object.keys(item).every(key=>fields.has(key))&&typeof item.id==="string"&&item.id.trim()!==""&&typeof item.title==="string"&&item.title.trim()!==""&&typeof item.shortDescription==="string"&&["tags","dependencies"].every(key=>item[key]===undefined||(Array.isArray(item[key])&&item[key].every(value=>typeof value==="string")))}
export function validCollection(value){return Array.isArray(value)&&value.length<=1000&&value.every(validIdea)&&new Set(value.map(idea=>idea.id)).size===value.length}
const copy=value=>JSON.parse(JSON.stringify(value));
export function legacyIdeas(storage,examples){try{const raw=storage.getItem("alienbrain.ideas.v2");if(raw!==null){const value=JSON.parse(raw);return validCollection(value)?value:null}const old=storage.getItem("alienbrain.customIdeas");if(old===null)return null;const custom=JSON.parse(old);if(!validCollection(custom))return null;return [...examples,...custom.filter(idea=>!examples.some(base=>base.id===idea.id))]}catch{return null}}
export function createWorkspace({request=fetch,storage=null,key=()=>crypto.randomUUID(),onChange=()=>{},examples=[]}={}){
 let state={mode:"loading",status:"loading",ideas:[],version:0,canWrite:false,dirty:false,conflict:false,message:"Loading private server workspace…",legacy:null};
 let revision=0,pending=null,saving=false,draftKey="";
 const emit=()=>onChange({...state,ideas:copy(state.ideas)});
 function retain(){if(!draftKey||!storage)return;try{if(state.dirty||pending)storage.setItem(draftKey,JSON.stringify({ideas:state.ideas,version:state.version,revision,pending}));else storage.removeItem(draftKey)}catch{state.message+=" Browser draft recovery is unavailable; export before closing."}}
 async function get(){const response=await request("/api/workspace",{cache:"no-store",credentials:"same-origin",redirect:"error"});if(!response.ok)throw Error(response.status===401||response.status===403?"Sign in to access this private workspace.":"Server workspace unavailable. Retry loading.");const value=await response.json();if(!validCollection(value.ideas)||!Number.isSafeInteger(value.version)||typeof value.project_id!=="string"||typeof value.can_write!=="boolean")throw Error("Invalid server workspace.");return value}
 async function load({restore=true}={}){
  state.status="loading";state.message="Loading private server workspace…";emit();
  try{const value=await get();state={...state,mode:"private",status:"saved",ideas:copy(value.ideas),version:value.version,canWrite:value.can_write,dirty:false,conflict:false,message:`Private server workspace · version ${value.version}`};draftKey=typeof value.draft_scope==="string"&&/^[a-f0-9]{64}$/.test(value.draft_scope)?`flybrain.draft.v1:${value.draft_scope}`:"";revision=0;pending=null;
   if(restore&&draftKey&&storage&&value.can_write){try{const draft=JSON.parse(storage.getItem(draftKey)||"null");if(draft&&validCollection(draft.ideas)&&Number.isSafeInteger(draft.version)&&draft.version>=0&&Number.isSafeInteger(draft.revision)&&(!draft.pending||(typeof draft.pending.body==="string"&&validPending(draft.pending)))){state.ideas=draft.ideas;state.version=draft.version;state.dirty=true;state.status="error";state.message="Recovered an unsaved private draft. Retry save or export it before reloading.";revision=draft.revision;pending=draft.pending}}catch{}}
   emit();return true;
  }catch(error){state.status="unavailable";state.message=error.message;emit();return false}
 }
 function validPending(value){try{const body=JSON.parse(value.body);return Number.isSafeInteger(value.revision)&&value.revision>=0&&Number.isSafeInteger(body.base_version)&&body.base_version>=0&&typeof body.operation_key==="string"&&body.operation_key.length<=128&&validCollection(body.ideas)&&new TextEncoder().encode(value.body).length<=256*1024}catch{return false}}
 async function save(){
  if(saving||state.conflict||!state.canWrite||!state.dirty)return;
  if(!pending){const body=JSON.stringify({base_version:state.version,operation_key:key(),ideas:state.ideas});if(new TextEncoder().encode(body).length>256*1024){state.status="error";state.message="Draft exceeds 256 KiB. Export and reduce the collection before saving.";retain();emit();return}pending={body,revision}}
  saving=true;state.status="saving";state.message="Saving private project workspace…";retain();emit();let advance=false;
  try{const response=await request("/api/workspace",{method:"PUT",credentials:"same-origin",redirect:"error",headers:{"Content-Type":"application/json"},body:pending.body});
   if(response.status===409){state.conflict=true;state.status="conflict";state.message="Another browser changed the workspace. Your draft is preserved. Export it before loading the latest server version.";return}
   if([400,413,422].includes(response.status)){pending=null;throw Error("The server rejected this draft. Export it and correct its fields or size, then retry saving.")}
   if(!response.ok)throw Error(response.status===401||response.status===403?"Save access expired. Your draft is preserved; export before signing in again.":"Save was not confirmed. Your draft is preserved; retry uses the same operation key.");
   const value=await response.json();if(!Number.isSafeInteger(value.version)||!validCollection(value.ideas))throw Error("Invalid save response. Retry the same operation.");state.version=value.version;state.dirty=revision!==pending.revision;pending=null;state.status=state.dirty?"saving":"saved";state.message=`Private server workspace · saved version ${value.version}`;advance=state.dirty;
  }catch(error){state.status="error";state.message=error.message||"Save was not confirmed. Retry the same operation."}
  finally{saving=false;retain();emit();if(advance)void save()}
 }
 function edit(value){if(!state.canWrite||state.mode!=="private"||!validCollection(value))return false;state.ideas=copy(value);state.dirty=true;revision++;retain();emit();if(state.status!=="error"&&!state.conflict)void save();return true}
 return {get snapshot(){return {...state,ideas:copy(state.ideas)}},load,edit,retry:save,
  demo(){state={...state,mode:"public",status:"demo",ideas:copy(examples),message:"Public bundled demonstration · private workspace requires sign-in",canWrite:false};emit()},
  detectLegacy(local){if(state.mode!=="private")return;state.legacy=legacyIdeas(local,examples);emit()},
  async reload(){if(saving)return false;const loaded=await load({restore:false});if(loaded)retain();return loaded},
  get busy(){return saving}
 };
}
