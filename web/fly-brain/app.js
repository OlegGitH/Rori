import {createWorkspace,validCollection} from "/workspace.mjs";
(() => {
  "use strict";
  const baseIdeas = Array.isArray(window.ALIEN_BRAIN_IDEAS) ? window.ALIEN_BRAIN_IDEAS : [];
  let ideas = [];
  let workspace;
  let activeFilter = "All ideas";
  let query = "";
  let selected = "";
  let view = "map";

  const statusColors = {"Researching":"#33d6c4","Prototype":"#e5a34a","In progress":"#63d391","Implemented":"#63d391","Experimental":"#a68cf2","Concept":"#718c86","Research idea":"#a68cf2","Not started":"#65716e"};
  const phases = ["Learn","Remember","Play","Communicate","Evolve","Speciate","Impact"];
  const filters = ["All ideas","Active","High impact","High feasibility","Public-facing","Scientific","Evolution","Game / Demo","Connectome / Genetics","Communication"];
  const $ = (selector) => document.querySelector(selector);
  const escapeHTML = (value) => String(value ?? "").replace(/[&<>'"]/g,(character)=>({"&":"&amp;","<":"&lt;",">":"&gt;","'":"&#39;",'"':"&quot;"})[character]);
  const clamp = (value,min,max) => Math.min(max,Math.max(min,Number(value)||0));

  function visibleIdeas(){
    const term=query.trim().toLowerCase();
    return ideas.filter((idea)=>{
      const text=[idea.title,idea.category,idea.shortDescription,...(idea.tags||[])].join(" ").toLowerCase();
      if(term&&!text.includes(term))return false;
      if(activeFilter==="All ideas")return true;
      if(activeFilter==="Active")return ["Researching","Prototype","In progress","Experimental"].includes(idea.status);
      if(activeFilter==="High impact")return idea.impactScore>=90;
      if(activeFilter==="High feasibility")return idea.feasibilityScore>=70;
      return idea.category===activeFilter;
    });
  }

  function renderFilters(){
    const container=$("#filters");container.textContent="";
    filters.forEach((name)=>{const button=document.createElement("button");button.type="button";button.className=`filter-chip${activeFilter===name?" active":""}`;button.textContent=name;button.addEventListener("click",()=>{activeFilter=name;render()});container.append(button)});
  }
  function renderLegend(){
    const statuses=["Researching","Prototype","Concept","Research idea","Not started"];
    const container=$("#status-legend");container.textContent="";
    statuses.forEach((status)=>{const button=document.createElement("button");button.type="button";const dot=document.createElement("i");dot.className="legend-dot";dot.style.background=statusColors[status];button.append(dot,document.createTextNode(status));button.addEventListener("click",()=>{query=status.toLowerCase();$("#search").value=query;render()});container.append(button)});
  }
  function renderMap(list){
    const container=$("#nodes"),lines=$("#line-layer");container.textContent="";lines.textContent="";
    list.forEach((idea,index)=>{
      const node=document.createElement("button");node.type="button";node.className=`idea-node${selected===idea.id?" selected":""}`;node.style.left=`${clamp(idea.x??15+(index%5)*17,5,95)}%`;node.style.top=`${clamp(idea.y??15+Math.floor(index/5)*32,5,95)}%`;node.dataset.id=idea.id;
      node.innerHTML=`<span class="node-top"><i class="status-dot" style="background:${statusColors[idea.status]||"#718c86"}"></i><span class="node-status">${escapeHTML(idea.status)}</span><span class="node-score">${clamp(idea.impactScore,0,100)}</span></span><b>${escapeHTML(idea.title)}</b><small>${escapeHTML(idea.shortDescription)}</small>`;
      node.addEventListener("click",()=>openIdea(idea.id));container.append(node);
      const x=(clamp(idea.x??50,0,100)/100)*1000,y=(clamp(idea.y??50,0,100)/100)*700;
      const line=document.createElementNS("http://www.w3.org/2000/svg","path");const midX=(500+x)/2,midY=(350+y)/2-24;line.setAttribute("d",`M 500 350 Q ${midX} ${midY} ${x} ${y}`);line.setAttribute("class",`edge${selected===idea.id?" active":""}`);line.dataset.id=idea.id;lines.append(line);
    });
  }
  function renderRoadmap(list){
    const roadmap=$("#roadmap");roadmap.textContent="";const grid=document.createElement("div");grid.className="roadmap-grid";
    phases.forEach((phase)=>{const column=document.createElement("section");column.className="roadmap-column";const title=document.createElement("h3");title.textContent=phase;column.append(title);const phaseIdeas=list.filter((idea)=>(idea.phase||"Impact")===phase);phaseIdeas.forEach((idea)=>{const card=document.createElement("button");card.type="button";card.className="roadmap-card";card.innerHTML=`<b>${escapeHTML(idea.title)}</b><span>${escapeHTML(idea.status)} · ${escapeHTML(idea.category)}</span><div class="progress"><i style="width:${clamp(idea.progress,0,100)}%"></i></div>`;card.addEventListener("click",()=>openIdea(idea.id));column.append(card)});if(!phaseIdeas.length){const empty=document.createElement("p");empty.textContent="No visible branches";empty.style.cssText="font-size:9px;color:#526d67";column.append(empty)}grid.append(column)});roadmap.append(grid);
  }
  function renderMetrics(){
    const active=ideas.filter((idea)=>["Researching","Prototype","In progress","Experimental"].includes(idea.status)).length;
    const avg=ideas.length?Math.round(ideas.reduce((sum,idea)=>sum+clamp(idea.impactScore,0,100),0)/ideas.length):0;
    $("#idea-count").textContent=ideas.length;$("#active-count").textContent=active;$("#impact-average").textContent=ideas.length?avg:"—";
  }
  function render(){
    renderFilters();const list=visibleIdeas();renderMap(list);renderRoadmap(list);renderMetrics();
    $("#network").hidden=view!=="map";$("#roadmap").hidden=view!=="roadmap";
    $("#visible-count").textContent=`${list.length} ${list.length===1?"idea":"ideas"}`;$("#result-count").textContent=`${list.length} / ${ideas.length} visible`;
    document.querySelectorAll("[data-view]").forEach((button)=>button.classList.toggle("active",button.dataset.view===view));
  }
  function openIdea(id){
    const idea=ideas.find((item)=>item.id===id);if(!idea)return;selected=id;
    $("#drawer-category").textContent=`${idea.category} · ${idea.phase||"Research"}`;$("#drawer-title").textContent=idea.title;
    $("#drawer-content").innerHTML=`<div class="detail-status"><span class="detail-pill"><i class="status-dot" style="display:inline-block;margin-right:6px;background:${statusColors[idea.status]||"#718c86"}"></i>${escapeHTML(idea.status)}</span><span class="detail-pill">${escapeHTML(idea.difficulty)} difficulty</span><span class="detail-pill">Priority ${clamp(idea.priority,0,100)}</span></div><div class="score-grid"><div class="score"><strong>${clamp(idea.impactScore,0,100)}</strong><span>World impact</span></div><div class="score"><strong>${clamp(idea.feasibilityScore,0,100)}</strong><span>Feasibility</span></div><div class="score"><strong>${clamp(idea.progress,0,100)}%</strong><span>Progress</span></div></div>${detail("Idea summary",idea.fullDescription||idea.shortDescription)}${detail("What we can achieve",idea.achievements)}${detail("Why it matters",idea.impact)}${detail("Scientific value",idea.scientificValue)}${detail("Public attention / viral potential",idea.publicAttention)}<section class="detail-section"><h3>Dependencies</h3><ul>${(idea.dependencies||[]).map((item)=>`<li>${escapeHTML(item)}</li>`).join("")||"<li>None recorded</li>"}</ul></section><section class="detail-section"><h3>Next step</h3><div class="next-step">${escapeHTML(idea.nextStep||"Define the first falsifiable experiment.")}</div></section>${detail("Research notes",idea.notes)}`;
    $("#selected-label").textContent=idea.title;$("#selected-summary").textContent=idea.shortDescription;$("#drawer").classList.add("open");$("#drawer").setAttribute("aria-hidden","false");$("#backdrop").hidden=false;document.body.style.overflow="hidden";renderMap(visibleIdeas());$("#close-drawer").focus();
  }
  function detail(title,value){return `<section class="detail-section"><h3>${escapeHTML(title)}</h3><p>${escapeHTML(value||"Not yet documented.")}</p></section>`}
  function closeDrawer(){selected="";$("#drawer").classList.remove("open");$("#drawer").setAttribute("aria-hidden","true");$("#backdrop").hidden=true;document.body.style.overflow="";renderMap(visibleIdeas())}
  function exportIdeas(){const blob=new Blob([JSON.stringify(ideas,null,2)],{type:"application/json"}),url=URL.createObjectURL(blob),link=document.createElement("a");link.href=url;link.download=`alienbrain-ideas-${new Date().toISOString().slice(0,10)}.json`;link.click();URL.revokeObjectURL(url)}
  async function importIdeas(file){try{if(file.size>256*1024)throw new Error("File exceeds the 256 KiB workspace size limit");const value=JSON.parse(await file.text());if(!validCollection(value))throw new Error("Expected up to 1,000 ideas with unique IDs, titles, descriptions and string-array tags/dependencies");const imported=value.map((idea,index)=>({...idea,x:clamp(idea.x??10+(index%5)*20,5,95),y:clamp(idea.y??12+Math.floor(index/5)*32,5,95)}));if(!workspace.edit(imported))throw new Error("Open a writable private workspace first.")}catch(error){window.alert(`Import failed: ${error.message}`)}}
  function addIdea(form){const data=new FormData(form),id=`idea-${crypto.randomUUID()}`,index=ideas.length;const idea={id,title:String(data.get("title")),status:String(data.get("status")),category:String(data.get("category")),phase:"Impact",x:12+(index%5)*19,y:14+(Math.floor(index/5)%3)*34,shortDescription:String(data.get("shortDescription")),fullDescription:String(data.get("shortDescription")),achievements:"Define a measurable outcome during research planning.",impact:"Impact hypothesis pending evidence.",scientificValue:"To be assessed.",publicAttention:"To be assessed.",difficulty:String(data.get("difficulty")),dependencies:[],nextStep:"Write a falsifiable first experiment and acceptance criteria.",notes:"Added from the private project idea editor.",priority:60,impactScore:clamp(data.get("impactScore"),1,100),feasibilityScore:clamp(data.get("feasibilityScore"),1,100),progress:0,tags:["custom"]};if(!workspace.edit([...ideas,idea]))return;form.reset();openIdea(id)}

  $("#search").addEventListener("input",(event)=>{query=event.target.value;render()});
  document.querySelectorAll("[data-view]").forEach((button)=>button.addEventListener("click",()=>{view=button.dataset.view;render()}));
  $("#close-drawer").addEventListener("click",closeDrawer);$("#backdrop").addEventListener("click",closeDrawer);document.addEventListener("keydown",(event)=>{if(event.key==="Escape")closeDrawer()});
  $("#export").addEventListener("click",exportIdeas);$("#import").addEventListener("change",(event)=>{if(event.target.files?.[0])void importIdeas(event.target.files[0]);event.target.value=""});
  $("#add-idea").addEventListener("click",()=>$("#idea-dialog").showModal());$("#idea-form").addEventListener("submit",(event)=>{if(event.submitter?.value==="cancel")return;event.preventDefault();addIdea(event.currentTarget);$("#idea-dialog").close()});
  $("#core-node").addEventListener("click",()=>{$("#selected-label").textContent="Core Fly Connectome";$("#selected-summary").textContent="The biological origin from which every experiment branches.";selected="";renderMap(visibleIdeas())});
  function renderWorkspace(state){
    ideas=state.ideas;render();
    $("#workspace-status").textContent=state.message;
    $("#workspace-badge").textContent=state.mode==="public"?"BUNDLED DEMO":state.mode==="private"?(state.canWrite?"PRIVATE · SERVER SYNC":"PRIVATE · READ ONLY"):"PRIVATE · LOADING";
    const writable=state.mode==="private"&&state.canWrite&&state.status!=="loading"&&state.status!=="unavailable";
    $("#add-idea").disabled=!writable;$("#import").disabled=!writable;
    $("#retry-save").hidden=!(state.dirty&&!state.conflict&&state.status==="error");
    $("#reload-workspace").hidden=state.mode==="public";$("#reload-workspace").disabled=workspace?.busy||state.status==="loading";
    $("#migrate-legacy").hidden=!writable||!state.legacy;
    $("#copy-examples").hidden=!writable||state.ideas.length>0;
    $("#workspace-empty").hidden=state.ideas.length>0;
    $("#workspace-empty").textContent=state.mode==="public"?"No bundled examples.":state.status==="unavailable"?"Load the server workspace to see private ideas.":"Your private workspace is empty. Add an idea, import JSON, or explicitly copy the bundled examples.";
  }
  workspace=createWorkspace({examples:baseIdeas,storage:{getItem:key=>window.sessionStorage.getItem(key),setItem:(key,value)=>window.sessionStorage.setItem(key,value),removeItem:key=>window.sessionStorage.removeItem(key)},onChange:renderWorkspace});
  $("#retry-save").addEventListener("click",()=>void workspace.retry());
  $("#reload-workspace").addEventListener("click",()=>{if(workspace.snapshot.dirty&&!window.confirm("Discard this unsaved draft and load the latest server version? Export first to keep a copy."))return;void workspace.reload()});
  $("#copy-examples").addEventListener("click",()=>workspace.edit(baseIdeas));
  $("#migrate-legacy").addEventListener("click",()=>{const state=workspace.snapshot;if(!window.confirm("Replace the server collection with the legacy ideas saved in this browser? Export the current collection first if you need it."))return;workspace.edit(state.legacy)});
  window.addEventListener("beforeunload",event=>{if(workspace.snapshot.dirty){event.preventDefault();event.returnValue=""}});
  setInterval(()=>{$("#clock").textContent=`UTC ${new Date().toISOString().slice(11,19)}`},1000);renderLegend();render();
  if(document.body.dataset.workspaceMode==="public")workspace.demo();else void workspace.load().then(ok=>{if(ok&&workspace.snapshot.canWrite)workspace.detectLegacy({getItem:key=>window.localStorage.getItem(key)})});
})();
