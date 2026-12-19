(() => {
'use strict';
const el=id=>document.getElementById(id);
const consolePage=!!el('shell');
const root=document.createElement('div');
root.id='pulseHelp';
root.innerHTML=`<button id="askPulse" aria-controls="pulseChat" aria-expanded="false">Ask Pulse</button>
<section id="pulseChat" hidden aria-label="Read-only assistant">
 <div class="chatBar"><strong>Pulse assistant</strong><button id="clearPulse">Clear</button><button id="closePulse" aria-label="Close assistant">Close</button></div>
 <small id="pageScope"></small>
 <div id="turns" role="log"></div>
 <div id="reviewLinks"></div>
 <form id="pulseForm"><textarea maxlength="3000" placeholder="Ask about this page or a device" required aria-label="Question"></textarea><button>Send</button></form>
 <small>Read only · Session history · Uses your configured AI provider</small>
</section>`;
document.body.append(root);
const chat=el('pulseChat'),ask=el('askPulse'),turns=el('turns'),form=el('pulseForm');
function node(tag,text,parent,cls=''){
 const x=document.createElement(tag);x.textContent=text;x.className=cls;parent.append(x);return x;
}
function action(text,parent,run){
 const btn=node('button',text,parent,'btn');btn.type='button';btn.onclick=run;return btn;
}
const request=async(path,method='GET',body,signal)=>{
 const res=await fetch('/api/v1/'+path,{method,cache:'no-store',signal,
 headers:{...(consolePage?auth():{}),'X-Pulse-CSRF':'1','Content-Type':'application/json'},
 body:body?JSON.stringify(body):undefined});
 const value=await res.json().catch(()=>({}));
 if(!res.ok)throw Error(value.error||'Request failed ('+res.status+')');
 return value;
};
function context(){
 if(!consolePage)return {page:typeof page==='string'?page:'workspace',device:''};
 if(activePageId!=='devicePage'||!currentDevice)return {page:activePageId.replace('Page',''),device:''};
 const tab=document.querySelector('.deviceTabs [aria-pressed=true]')?.dataset.view||'overview';
 return {page:['inventory','updates'].includes(tab)?inventoryKey:tab,device:currentDevice.device_id};
}
function scope(){
 const c=context();
 el('pageScope').textContent=(c.device?currentDevice.hostname+' / ':'')+c.page.replaceAll('_',' ');
 const links=el('reviewLinks');links.replaceChildren();
 if(c.device)for(const [text,key] of [['Review updates','available_package_updates'],['Review applications','software']]){
 action(text,links,()=>{close();switchDetail('inventory',key);el('assetTitle').scrollIntoView({block:'center'})});
 }
 return c;
}
function render(turn){
 node('p',turn.question,turns,'question');
 node('p',turn.answer,turns);
 reviewTargets(turn);
 turns.scrollTop=turns.scrollHeight;
}
// Use known fleet IDs only. Model text never becomes code, markup or a URL.
function reviewTargets(turn){
 if(!consolePage)return;
 const text=(turn.question+' '+turn.answer).toLowerCase();
 const targets=devicesCache.filter(d=>d.device_id===turn.device||d.hostname&&text.includes(d.hostname.toLowerCase()));
 const changes=[];
 if(/update|patch|upgrade/.test(text))changes.push(['updates','available_package_updates']);
 if(/software|install|application/.test(text))changes.push(['applications','software']);
 for(const d of targets.slice(0,6))for(const [label,key] of changes){
  action('Review '+d.hostname+' · '+label,turns,async()=>{
   close();
   await openDevice(encodeURIComponent(d.device_id));
   if(currentDevice?.device_id===d.device_id&&!el('deviceWorkspace').hidden)switchDetail('inventory',key);
  });
 }
}
let pending;
function close(){chat.hidden=true;ask.hidden=false;ask.setAttribute('aria-expanded','false')}
function visible(){
 const hidden=consolePage?el('shell').classList.contains('hidden'):!el('signout')||el('signout').classList.contains('hidden');
 root.hidden=hidden;
 if(hidden){pending?.abort();close();turns.replaceChildren();form.reset()}
}
new MutationObserver(visible).observe(consolePage?el('shell'):el('signout'),{attributes:true,attributeFilter:['class']});
visible();
ask.onclick=async()=>{
 ask.hidden=true;chat.hidden=false;ask.setAttribute('aria-expanded','true');scope();form.querySelector('textarea').focus();
 if(pending)return;
 const controller=pending=new AbortController();
 try{const list=await request('assistant','GET',null,controller.signal);turns.replaceChildren();list.forEach(render);
 if(!list.length)node('p','Ask about this page, compare devices by hostname, or look up recorded changes.',turns)}
 catch(e){if(!controller.signal.aborted)node('p',e.message,turns)}
 finally{if(pending===controller)pending=null}
};
el('closePulse').onclick=close;
el('clearPulse').onclick=async()=>{
 pending?.abort();pending=null;turns.replaceChildren();form.reset();
 try{await request('assistant','DELETE')}catch(e){node('p',e.message,turns)}
};
form.onsubmit=async e=>{
 e.preventDefault();if(pending)return;
 const field=form.querySelector('textarea'),question=field.value.trim();if(!question)return;
 const payload={...scope(),question};
 const controller=pending=new AbortController();
 field.value='';node('p',question,turns,'question');const reply=node('p','Checking available device data…',turns);
 turns.scrollTop=turns.scrollHeight;
 try{const result=await request('assistant','POST',payload,controller.signal);reply.textContent=result.answer;reviewTargets(result)}
 catch(err){reply.textContent=err.message}
 finally{if(pending===controller)pending=null;turns.scrollTop=turns.scrollHeight}
};
document.addEventListener('click',e=>{if(!chat.hidden&&!root.contains(e.target))setTimeout(scope,100)});
document.addEventListener('keydown',e=>{if(e.key==='Escape')close()});
if(!consolePage)return;
async function launchDesktop(protocol){
 const address=el('desktopAddress').value,device=currentDevice.device_id;
 if(!address||!confirm('Open '+protocol.toUpperCase()+' for '+currentDevice.hostname+' at '+address+'? Verify the host identity before signing in.'))return;
 try{
 const result=await request('desktop','POST',{device,address,protocol});
 if(currentDevice?.device_id!==device)return;
 if(protocol==='vnc'){
 el('desktopStatus').textContent='Use a compatible Screen Sharing or VNC client for '+address+'.';
 location.href=result.link;
 }else{
 const link=document.createElement('a');
 link.href=URL.createObjectURL(new Blob([result.profile],{type:'application/x-rdp'}));
 link.download='PulseRMM.rdp';link.click();setTimeout(()=>URL.revokeObjectURL(link.href),30000);
 el('desktopStatus').textContent='Open the downloaded file in Remote Desktop. A trusted server certificate is required.';
 }
 }catch(e){el('desktopStatus').textContent=e.message}
}
el('rdpLaunch').onclick=()=>launchDesktop('rdp');
el('vncLaunch').onclick=()=>launchDesktop('vnc');
const changeBox=document.createElement('div');
el('assetSource').after(changeBox);
function reviewSoftware(){
 const device=currentDevice;
 const review=document.createElement('dialog');
 review.id='changeReview';
 review.innerHTML='<form class="field"><h2>Review software request</h2><p></p><label>Action<select><option>Install</option><option>Uninstall</option></select></label><label>Application and version<input required maxlength="120"></label><label>Reason<textarea required maxlength="500"></textarea></label><small>This creates a support ticket for a technician. No software will be changed automatically.</small><div class="patchBar"><button class="btn primary">Submit for review</button><button type="button" class="btn">Cancel</button></div><p role="status"></p></form>';
 review.querySelector('p').textContent=device.hostname+' / '+device.os;
 review.querySelector('input').value=el('assetFilter').value.slice(0,120);
 review.querySelector('[type=button]').onclick=()=>review.close();
 review.onclose=()=>review.remove();
 review.querySelector('form').onsubmit=async event=>{
 event.preventDefault();
 const change=review.querySelector('select').value+' '+review.querySelector('input').value.trim();
 const submit=review.querySelector('.primary');submit.disabled=true;
 try{
 await request('tickets','POST',{subject:change,body:'Review requested for '+device.hostname+': '+change+'\n'+review.querySelector('textarea').value,device_id:device.device_id});
 review.close();toast('Software review ticket created');
 }catch(e){review.querySelector('[role=status]').textContent=e.message;submit.disabled=false}
 };
 document.body.append(review);review.showModal();
}
action('Request install or uninstall',changeBox,reviewSoftware);
const box=el('patchControls');
let timer,version=0;
window.showPatchControls=async key=>{
 changeBox.hidden=key!=="software";
 clearInterval(timer);const requestID=++version;
 box.hidden=key!=='available_package_updates';
 if(box.hidden)return;
 const device=currentDevice;
 const api='patches?device_id='+encodeURIComponent(device.device_id);
 box.replaceChildren();
 const note=node('p','Checking update support…',box,'hint');
 const bar=node('div','',box,'patchBar');
 const now=action('Review update now',bar,()=>submit(false));
 const when=document.createElement('input');when.type='datetime-local';when.setAttribute('aria-label','Local update date and time');bar.append(when);
 const later=action('Review schedule',bar,()=>submit(true));
 now.disabled=later.disabled=true;
 const log=node('div','',box);
 const valid=()=>requestID===version&&currentDevice?.device_id===device.device_id;
 async function reload(){
 try{
 const data=await request(api);if(!valid())return;
 const busy=data.jobs.some(j=>['scheduled','queued'].includes(j.status));
 now.disabled=later.disabled=!!data.blocked||busy;
 note.textContent=[device.patch_source,data.blocked||'Install eligible OS and package updates. Times use this browser’s time zone. No automatic reboot.'].filter(Boolean).join(' · ');
 log.replaceChildren();
 for(const job of data.jobs.sort((a,b)=>b.created_at.localeCompare(a.created_at)).slice(0,8)){
 const row=node('div','',log,'patchBar');
 node('span',new Date(job.patch.due).toLocaleString()+' · '+(job.status==='queued'?'Sent to agent':job.status),row);
 if(job.status==='scheduled')action('Cancel',row,async()=>{
 if(!valid()||!confirm('Cancel the scheduled update for '+device.hostname+'?'))return;
 try{await request(api,'POST',{cancel:job.id});await reload()}catch(e){note.textContent=e.message}
 });
 if(job.output||job.error){const details=node('details','',row);node('summary','View result',details);node('pre',[job.error,job.output].filter(Boolean).join('\n'),details)}
 }
 if(!busy)clearInterval(timer);
 }catch(e){if(valid())note.textContent=e.message}
 }
 async function submit(scheduled){
 if(!valid())return;
 const date=new Date(when.value);
 if(scheduled&&!(date.getTime()>Date.now())){note.textContent='Choose a future local date and time.';return}
 const timing=scheduled?date.toLocaleString():'now';
 if(!confirm('Approve OS and package updates on '+device.hostname+' ('+device.os+') '+timing+'?\n'+(device.patch_source||'')+'\nInstalls all eligible updates available at execution, including dependencies. Services may restart. Reboots require separate action. An offline schedule expires after 15 minutes.'))return;
 now.disabled=later.disabled=true;
 try{await request(api,'POST',{confirm:device.hostname,at:scheduled?date.toISOString():null});if(valid())window.showPatchControls(key)}
 catch(e){if(valid()){note.textContent=e.message;now.disabled=later.disabled=false}}
 }
 timer=setInterval(()=>{if(!valid()||!box.getClientRects().length)clearInterval(timer);else reload()},6000);
 await reload();
};
})();
