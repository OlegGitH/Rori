import http from 'k6/http';
import { check, sleep } from 'k6';
import exec from 'k6/execution';
export const options = {
  scenarios: {
    readers: { executor: 'constant-vus', vus: 200, duration: __ENV.SOAK === 'true' ? '24h' : '10m', exec: 'read' },
    submitters: { executor: 'constant-vus', vus: 50, duration: __ENV.SOAK === 'true' ? '24h' : '10m', exec: 'submit' },
  },
  thresholds: { http_req_failed: ['rate<0.01'], 'http_req_duration{operation:read}': ['p(95)<500'], 'http_req_duration{operation:submit}': ['p(95)<1000'] },
};
const base=__ENV.JARVIS_API_URL; const tokens=(__ENV.JARVIS_TEST_TOKENS||'').split(',').filter(Boolean);
function headers(){const token=tokens[exec.vu.idInTest%tokens.length];return {Authorization:`Bearer ${token}`,'Content-Type':'application/json'};}
export function read(){const response=http.get(`${base}/v1/projects?limit=20`,{headers:headers(),tags:{operation:'read'}});check(response,{read_ok:r=>r.status===200});sleep(1);}
export function submit(){const id=`load-${exec.vu.idInTest}-${exec.scenario.iterationInTest}`;const session=http.post(`${base}/v1/sessions`,JSON.stringify({title:id}),{headers:headers(),tags:{operation:'submit'}});if(session.status===201){const sessionID=session.json('id');const response=http.post(`${base}/v1/runs`,JSON.stringify({session_id:sessionID,message:'Return a deterministic load-test acknowledgement.'}),{headers:{...headers(),'Idempotency-Key':id},tags:{operation:'submit'}});check(response,{submitted:r=>r.status===202});}sleep(12);}
