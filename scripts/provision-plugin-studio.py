#!/usr/bin/env python3
"""Idempotently register the separate Agent Plugin Studio and six idea hypotheses."""
import importlib.util
import json
import os
from pathlib import Path
import subprocess
from urllib.request import Request, build_opener
ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location('project_config', ROOT/'scripts/configure-project-app.py')
configuration = importlib.util.module_from_spec(spec)
spec.loader.exec_module(configuration)

def main():
    values = dict(os.environ)
    for line in (ROOT/'.env').read_text().splitlines():
        if '=' in line and not line.lstrip().startswith('#'):
            name, value = line.split('=', 1)
            values.setdefault(name.strip(), value.strip().strip('\"\''))
    base = configuration.origin(values.get('JARVIS_API_URL', 'http://127.0.0.1:8080'))
    control = configuration.origin(values.get('JARVIS_CONTROL_URL', 'http://127.0.0.1:3000'))
    site = configuration.origin(values.get('PLUGIN_PUBLIC_URL', 'http://127.0.0.1:3800'))
    token = values.get('JARVIS_API_TOKEN', '')
    if not token:
        raise ValueError('Configure the owner identity')
    opener = build_opener(configuration.NoRedirect())
    def api(path, method='GET', body=None, key=None):
        headers = {'Authorization': 'Bearer '+token, 'Accept': 'application/json'}
        if body is not None: headers['Content-Type'] = 'application/json'
        if key: headers['Idempotency-Key'] = key
        request = Request(base+path, data=None if body is None else json.dumps(body).encode(), method=method, headers=headers)
        with opener.open(request, timeout=15) as response:
            return json.loads(response.read() or 'null')
    projects = api('/v1/projects?limit=100')
    matches = [row for row in projects if row['title']=='Agent Plugin Studio' and row['status']=='active']
    if len(matches)>1: raise ValueError('Resolve duplicate active plugin projects before provisioning')
    if matches:
        project = matches[0]
    else:
        brief = {'outcome':'Build a separate private idea-to-task studio for agent plugins.','context':'Ideas are hypotheses; task execution and deployment are distinct actions.','criteria':['Persist idea and deployment plans through Rori.','Freeze reviewed prompts into scoped tasks.','Keep publishing behind explicit authority.'],'constraints':'No secrets in browser, automatic purchases, deployment or acceptance.','deliverable':'Private Plugin Studio website with traceable work.','priority':'normal','sensitivity':'internal','uncertainty':'report_blockers'}
        work = api('/v1/work-items','POST',{'kind':'project','title':'Agent Plugin Studio','brief':brief},'agent-plugin-studio-provision-v1')
        project = api('/v1/projects/'+work['project_id'])
    app = ROOT/'web/plugin-studio'
    if not (app/'build/starters.mjs').exists():
        subprocess.run(['npm','run','build'],cwd=str(app),check=True)
    raw = subprocess.check_output(['node','--input-type=module','-e',"import {starterIdeas} from './build/starters.mjs'; process.stdout.write(JSON.stringify(starterIdeas));"],cwd=str(app),universal_newlines=True)
    ideas = json.loads(raw)
    saved = []
    for index, idea in enumerate(ideas):
        content = {'source':'agent-plugin-studio/idea/v1','content':json.dumps(idea['spec']),'priority':'normal','sensitivity':'internal'}
        item = api('/v1/work-items','POST',{'kind':'input','project_id':project['id'],'title':idea['title'],'brief':content},'agent-plugin-studio-starter-v1-'+str(index))
        saved.append({'id':item['id'],'ref':item['ref'],'title':item['title']})
    configuration.save_settings(app/'.env.local', {'PLUGIN_PROJECT_ID':project['id'],'JARVIS_API_URL':base,'JARVIS_CONTROL_URL':control,'PLUGIN_PUBLIC_URL':site})
    if not project.get('application_url'):
        api('/v1/projects/'+project['id'],'PATCH',{'application_url':site,'version':'0.1.0','development_status':'development','deployment_status':'not_deployed','description':'Private agent-plugin idea studio: implementation prompts, Rori tasks, anticipated value and staged deployment plans.'})
    print(json.dumps({'project_id':project['id'],'project_ref':project['ref'],'ideas':saved,'website':site,'deployment':'Link configured; start and verify the application before claiming it is online.'},indent=2))

if __name__=='__main__':
    try: main()
    except Exception:
        raise SystemExit('Provisioning failed. Check the authenticated API, project selection and built application. No credential values are printed.')
