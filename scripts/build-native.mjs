import {spawnSync} from 'node:child_process';
import {mkdirSync,readFileSync,writeFileSync} from 'node:fs';
import {createHash} from 'node:crypto';
import {fileURLToPath} from 'node:url';
process.chdir(fileURLToPath(new URL('../server/',import.meta.url)));
const out='../release-dist/native';
mkdirSync(out,{recursive:true});
mkdirSync('dist',{recursive:true});
const targets=['windows-amd64','linux-amd64','linux-arm64','darwin-amd64','darwin-arm64'];
const sums=[];
for(const name of ['agent','server']){
 for(const target of targets){
  const [GOOS,GOARCH]=target.split('-');
  const path=(name==='agent'?'dist/rmm-agent-':out+'/pulsermm-server-')+target+(GOOS==='windows'?'.exe':'');
  console.log('Building',path);
  const result=spawnSync('go',['build','-trimpath','-ldflags=-s -w',...(name==='server'?['-tags=nativebundle']:[]),'-o',path,'./cmd/'+name],{stdio:'inherit',env:{...process.env,GOOS,GOARCH,CGO_ENABLED:'0'}});
  if(result.error)throw result.error;
  if(result.status!==0)process.exit(1);
  if(name==='server')sums.push(createHash('sha256').update(readFileSync(path)).digest('hex')+'  '+path.split('/').pop());
 }
 if(name==='agent'){
  // Pin administrator migration downloads to this build before embedding the scripts.
  for(const [script,binary,pattern] of [
   ['windows-admin.ps1','windows-amd64.exe',/\$expectedHash = '[a-f0-9]{64}'/],
   ['linux-admin.py','linux-amd64',/BASE_SHA256 = "[a-f0-9]{64}"/]
  ]){
   const file='static/install/'+script;
   const code=readFileSync(file,'utf8');
   if(!pattern.test(code))throw Error('Missing agent hash in '+file);
   const pin=createHash('sha256').update(readFileSync('dist/rmm-agent-'+binary)).digest('hex');
   writeFileSync(file,code.replace(pattern,line=>line.replace(/[a-f0-9]{64}/,pin)));
  }
 }
 if(process.argv.includes('--agents-only'))break;
}
if(sums.length)writeFileSync(out+'/SHA256SUMS',sums.join('\n')+'\n');
