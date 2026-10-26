import {build} from '../node_modules/rolldown/dist/index.mjs';
import {mkdir,cp} from 'node:fs/promises';
await mkdir('build/public',{recursive:true});
await build({input:'src/server.ts',platform:'node',external:id=>id==='zod'||id.startsWith('node:'),output:{file:'build/server.mjs',format:'es'}});
await build({input:'src/main.tsx',platform:'browser',transform:{jsx:'react-jsx',define:{'process.env.NODE_ENV':'"production"'}},output:{file:'build/public/app.js',format:'es',minify:true}});
await build({input:'src/starters.ts',platform:'node',output:{file:'build/starters.mjs',format:'es'}});
await cp('public','build/public',{recursive:true});
console.log('Built lightweight React client and Node server with the installed pinned Rolldown toolchain. No credentials are bundled.');
