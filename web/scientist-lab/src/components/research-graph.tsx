"use client";
import {useMemo,useState} from "react";
import {Background,Controls,MarkerType,ReactFlow,type Node,type Edge} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import type {Board,ResearchRecord} from "../types";
import {label} from "../types";
export default function ResearchGraph({board,program,onOpen}:{board:Board;program?:boolean;onOpen:(record:ResearchRecord)=>void}){
 const [filter,setFilter]=useState("");
 const {nodes,edges}=useMemo(()=>{
  const kinds=program?["program","track","idea"]:["idea","paper","gap","question","hypothesis","experiment","experiment_run","dataset","observation","result","evidence","claim","contradiction"];
  const records=board.records.filter(r=>kinds.includes(r.kind)&&(!filter||r.kind===filter));const columns:Record<string,number>=program?{program:0,track:1,idea:2}:{idea:0,paper:0,gap:1,question:1,hypothesis:2,experiment:3,experiment_run:3,dataset:4,observation:4,result:5,evidence:5,claim:6,contradiction:6};
  const occupied:Record<number,number>={};const nodes:Node[]=records.map(r=>{const column=columns[r.kind];const row=occupied[column]??0;occupied[column]=row+1;return {id:r.id,position:{x:column*250,y:row*110+(column===0&&program?200:0)},data:{label:<div className="graph-node"><span>{label(r)} · {r.kind.replaceAll("_"," ")}</span><strong>{r.title}</strong><small>{r.origin==="fixture"?"SYNTHETIC FIXTURE":r.origin==="seed"?"STARTER DRAFT":r.status.replaceAll("_"," ")}</small></div>},style:{width:215,background:"#151f32",color:"#dbe5f4",border:`1px solid ${r.kind==="contradiction"?"#9a4f62":r.kind==="hypothesis"?"#705fa2":"#34475f"}`,borderRadius:10,padding:0}}});
  const ids=new Set(records.map(r=>r.id));const edges:Edge[]=board.relations.filter(e=>ids.has(e.source_id)&&ids.has(e.target_id)).map(e=>({id:e.id,source:e.source_id,target:e.target_id,label:e.relation.replaceAll("_"," "),markerEnd:{type:MarkerType.ArrowClosed},style:{stroke:e.relation==="contradicts"?"#d56c7d":e.relation==="supports"?"#68b89d":"#627fa4"},labelStyle:{fill:"#9fb3ce",fontSize:10},labelBgStyle:{fill:"#10192a"}}));
  const known=new Set(edges.map(e=>`${e.source}:${e.target}`));
  for(const r of records)for(const f of board.schema[r.kind].fields.filter(f=>f.type==="reference"||f.type==="references")){
   const raw=r.data[f.key];for(const target of Array.isArray(raw)?raw:[raw])if(typeof target==="string"&&ids.has(target)&&!known.has(`${target}:${r.id}`)){edges.push({id:`ref-${target}-${r.id}`,source:target,target:r.id,label:"referenced by",style:{stroke:"#45617e"},markerEnd:{type:MarkerType.ArrowClosed},labelStyle:{fill:"#8294ad",fontSize:9},labelBgStyle:{fill:"#10192a"}});known.add(`${target}:${r.id}`)}
  }
  for(const paper of records.filter(r=>r.kind==="paper"))for(const idea of records.filter(r=>r.kind==="idea")){
   const tags=Array.isArray(paper.data.tags)?paper.data.tags:[];const overlap=Array.isArray(idea.data.tags)&&idea.data.tags.some(tag=>tags.includes(tag));if(overlap&&!known.has(`${paper.id}:${idea.id}`))edges.push({id:`topic-${paper.id}-${idea.id}`,source:paper.id,target:idea.id,label:"shared topic · suggested",style:{stroke:"#75668d",strokeDasharray:"5 5"},labelStyle:{fill:"#9a87b2",fontSize:9},labelBgStyle:{fill:"#10192a"}});
  }
  return {nodes,edges};
 },[board,program,filter]);
 return <><label className="graph-filter">Filter graph nodes<select value={filter} onChange={e=>setFilter(e.target.value)}><option value="">All research types</option>{Object.entries(board.schema).filter(([kind])=>board.records.some(r=>r.kind===kind)).map(([kind,def])=><option key={kind} value={kind}>{def.label}</option>)}</select></label><div className="research-graph"><ReactFlow nodes={nodes} edges={edges} fitView minZoom={.15} maxZoom={1.8} colorMode="dark" nodesDraggable onNodeClick={(_,node)=>{const record=board.records.find(r=>r.id===node.id);if(record)onOpen(record)}}><Background color="#26334a" gap={24}/><Controls showInteractive={false}/></ReactFlow></div></>
}
