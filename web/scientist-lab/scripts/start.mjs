// Start the verified standalone build; keep the local listener private by default.
import {cpSync,existsSync,readFileSync} from 'node:fs';
import path from 'node:path';
import {spawn} from 'node:child_process';
const root=process.cwd();const dist=process.env.SCIENCE_BUILD_DIR??(process.env.SCIENCE_BUILD==='1'?'.next-build':'.next');const app=path.join(root,dist,'standalone/scientist-lab');
if(!existsSync(path.join(app,'server.js')))throw new Error('Build Citizen Scientist Lab first: npm run build');
cpSync(path.join(root,dist,'static'),path.join(app,dist,'static'),{recursive:true});
cpSync(path.join(root,'public'),path.join(app,'public'),{recursive:true});
const env={...process.env};
if(existsSync(path.join(root,'.env.local')))for(const line of readFileSync(path.join(root,'.env.local'),'utf8').split('\n')){const i=line.indexOf('=');if(i<0)continue;const key=line.slice(0,i).trim();if(['JARVIS_API_URL','JARVIS_CONTROL_URL','SCIENCE_PROJECT_ID','JARVIS_ENV'].includes(key)&&env[key]===undefined)env[key]=line.slice(i+1).trim()}
env.HOSTNAME=process.env.HOSTNAME??'127.0.0.1';env.PORT=process.env.PORT??'3600';
const server=spawn(process.execPath,[path.join(app,'server.js')],{cwd:app,env,stdio:'inherit'});
for(const signal of ['SIGINT','SIGTERM'])process.on(signal,()=>server.kill(signal));
server.on('exit',code=>process.exit(code??0));
