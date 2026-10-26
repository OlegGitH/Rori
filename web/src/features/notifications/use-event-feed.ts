"use client";
import {useEffect,useState} from "react";
import {notificationService,type EventFeed,type FeedFilter} from "@/services/notifications";
export function useEventFeed(filter:FeedFilter){
 const [result,setResult]=useState<{key:string;feed:EventFeed}>();const [error,setError]=useState("");const [loading,setLoading]=useState(true);const [revision,setRevision]=useState(0);const key=JSON.stringify(filter);
 useEffect(()=>{let active=true;let pending=false;const update=async()=>{if(pending)return;pending=true;try{const next=await notificationService.feed(JSON.parse(key));if(active){setResult({key,feed:next});setError("")}}catch(e){if(active)setError(e instanceof Error?e.message:"Event feed unavailable")}finally{pending=false;if(active)setLoading(false)}};void update();const timer=window.setInterval(()=>{if(!JSON.parse(key).before)void update()},15_000);const onChange=()=>void update();window.addEventListener("rori:notifications-updated",onChange);return()=>{active=false;window.clearInterval(timer);window.removeEventListener("rori:notifications-updated",onChange)}},[key,revision]);
 const data=result?.key===key?result.feed:undefined;
 return {data,error,loading:loading||!data&&!error,refresh:()=>setRevision(value=>value+1)};
}
export function notificationsUpdated(){window.dispatchEvent(new Event("rori:notifications-updated"))}
