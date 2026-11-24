// Which backend paths the lab's API proxy forwards, with their size and time
// limits. Anything not listed here is answered with 404 by the proxy.
const U="[a-fA-F0-9-]{36}";
const rx=(pattern:string)=>new RegExp("^(?:"+pattern.replaceAll("U",U)+")$");
export interface ProxyRule{methods:string[];limit:number;timeout:number}
const ANY=["GET","POST","PUT","DELETE"];
const json:Array<[RegExp,ProxyRule]>=[
 [rx("|records|records/U(/(state|versions|fixture|measure|integrity|trials|replay))?|relations|relations/U"),{methods:ANY,limit:60_000,timeout:25_000}],
 [rx("articles/U"),{methods:["GET","PUT"],limit:2_400_000,timeout:25_000}],
 [rx("manuscripts/render"),{methods:["POST"],limit:2_400_000,timeout:25_000}],
 [rx("articles/U/builds"),{methods:["GET","POST"],limit:4_000,timeout:115_000}],
 [rx("articles|articles/U/(state|revisions|revisions/[0-9]{1,6})"),{methods:["GET","POST"],limit:60_000,timeout:25_000}],
 [rx("files"),{methods:["GET"],limit:0,timeout:25_000}],
 [rx("files/U/(versions|state)"),{methods:["GET","POST"],limit:4_000,timeout:25_000}],
 [rx("bibliography/import"),{methods:["POST"],limit:4_800_000,timeout:25_000}],
 [rx("bibliography|bibliography/lookup|bibliography/U|bibliography/U/(state|verify)"),{methods:["GET","POST","PUT"],limit:60_000,timeout:25_000}],
];
const binary:Array<[RegExp,ProxyRule]>=[
 [rx("files"),{methods:["POST"],limit:25*1024*1024,timeout:120_000}],
 [rx("files/U/content|articles/U/export|articles/U/builds/U/pdf|bibliography/export"),{methods:["GET"],limit:0,timeout:120_000}],
];
const pick=(rules:Array<[RegExp,ProxyRule]>,method:string,path:string)=>rules.find(([pattern,rule])=>pattern.test(path)&&rule.methods.includes(method))?.[1]??null;
export const jsonRule=(method:string,path:string)=>pick(json,method,path);
export const binaryRule=(method:string,path:string)=>pick(binary,method,path);
/** Response headers a binary download may carry to the browser. */
export const BINARY_HEADERS=["content-type","content-disposition","content-security-policy","cache-control","x-content-sha256"];
