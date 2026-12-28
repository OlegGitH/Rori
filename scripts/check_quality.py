#!/usr/bin/env python3
"""Fail closed on fresh CI coverage. This does not certify behavior or security."""
import argparse,json
from pathlib import Path

def go_coverage(text):
    buckets={}
    for line in text.splitlines():
        if not line or line.startswith('mode:'):continue
        location,statements,count=line.rsplit(' ',2)
        file=location.rsplit('.go:',1)[0]+'.go'
        package=file.rsplit('/',1)[0]
        if '/web/node_modules/' in package:continue
        old=buckets.setdefault(package,[0,0]);old[0]+=int(statements);old[1]+=int(statements) if int(count)>0 else 0
    return buckets

def check_go(text):
    buckets=go_coverage(text);errors=[]
    if not buckets:return ['Go coverage profile is empty']
    total=sum(v[0] for v in buckets.values());covered=sum(v[1] for v in buckets.values())
    if total==0 or 100*covered/total<65:errors.append('Overall Go coverage below65%')
    gates={'cmd/rorid':60,'internal/durable':65,'internal/identity':80,'internal/egress':80,'internal/ratelimit':80,'internal/providercontrol':80,'internal/redisconfig':80,'internal/databaseconfig':80}
    for package,minimum in gates.items():
        values=[v for p,v in buckets.items() if p.endswith('/'+package)]
        if not values or sum(v[0] for v in values)==0 or 100*sum(v[1] for v in values)/sum(v[0] for v in values)<minimum:errors.append(package+' coverage missing or below'+str(minimum)+'%')
    return errors

def check_web(summary):
    errors=[]
    for name,minimum in {'statements':75,'branches':75,'functions':70}.items():
        metric=summary.get('total',{}).get(name,{})
        if not isinstance(metric.get('pct'),(int,float)) or metric['pct']<minimum:errors.append('Web '+name+' coverage missing or below'+str(minimum)+'%')
    for area in ['services','features','hooks','components','lib']:
        if not any('/src/'+area+'/' in str(p).replace('\\','/') for p in summary if p!='total'):errors.append('Representative web coverage scope missing: '+area)
    return errors

def main():
    p=argparse.ArgumentParser();p.add_argument('--go-profile',default='coverage.out');p.add_argument('--web-summary',default='web/coverage/coverage-summary.json');args=p.parse_args()
    try:errors=check_go(Path(args.go_profile).read_text())+check_web(json.loads(Path(args.web_summary).read_text()))
    except (OSError,ValueError,TypeError) as error:p.exit(1,'Missing/invalid fresh coverage artifacts: '+str(error)+'\n')
    for message in errors:print(message)
    if errors:p.exit(1,'Coverage gate failed; do not label this revision certified.\n')
    print('Coverage thresholds and representative scope passed; behavioral/recovery/security gates remain separate.')
if __name__=='__main__':main()
