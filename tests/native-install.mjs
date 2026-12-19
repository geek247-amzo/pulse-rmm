import {spawn,spawnSync} from 'node:child_process';
import {mkdtempSync,readFileSync,writeFileSync,readdirSync,rmSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {resolve,join} from 'node:path';
import {once} from 'node:events';
import {setTimeout as delay} from 'node:timers/promises';
import {createServer} from 'node:net';
import assert from 'node:assert/strict';

const exe=resolve(process.argv[2]);
const temp=mkdtempSync(join(tmpdir(),'pulse-native-'));
const env={...process.env,APPDATA:temp,HOME:temp,XDG_CONFIG_HOME:temp};
const dir=join(temp,process.platform==='darwin'?'Library/Application Support':'','PulseRMM-Server');
const run=()=>spawnSync(exe,['install'],{env,encoding:'utf8'});
try{
 const first=run();
 assert.equal(first.status,0,first.stderr);
 const password=first.stdout.match(/password: ([0-9a-f]{32})/)[1];
 assert.equal(readdirSync(join(dir,'dist')).length,5);
 assert.notEqual(run().status,0);
 const config=join(dir,'server.json');
 const listener=createServer().listen(0,'127.0.0.1');
 await once(listener,'listening');
 const port=listener.address().port;
 listener.close();
 writeFileSync(config,JSON.stringify({...JSON.parse(readFileSync(config)),Port:String(port)}));
 const url='http://127.0.0.1:'+port;
 for(let i=0;i<2;i++){
  const child=spawn(join(dir,'pulsermm-server'+(process.platform==='win32'?'.exe':'')),['serve'],{env,stdio:['ignore','ignore','inherit']});
  const done=once(child,'exit');
  try{
   let index;
   for(let j=0;j<100 && child.exitCode===null;j++){
    try{index=await fetch(url);break}catch{await delay(100)}
   }
   assert.ok(index?.ok);
   assert.match(await index.text(),/PulseRMM/);
   const r=await fetch(url+'/api/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username:'owner',password})});
   assert.equal(r.status,200);
   const token=(await r.json()).token;
   assert.equal((await fetch(url+'/api/devices',{headers:{Authorization:'Bearer '+token}})).status,200);
  }finally{child.kill();await done}
 }
 console.log('Install, overwrite protection, login and restart passed.');
}finally{rmSync(temp,{recursive:true,force:true})}
