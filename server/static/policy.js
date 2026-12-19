(() => {
'use strict';
const get=id=>document.getElementById(id);
let policy,policyRequest=0,reportRequest=0,reportTarget='';
async function call(path,body){
 const response=await fetch('/api/v1/'+path,{method:body?'PUT':'GET',headers:{...auth(),'Content-Type':'application/json','X-Pulse-CSRF':'1'},body:body?JSON.stringify(body):undefined,cache:'no-store'});
 const value=await response.json().catch(()=>({}));
 if(!response.ok)throw Error(value.error||'Unable to load device settings.');
 return value;
}
function changed(){
 if(!policy)return;
 const enabling=get('kidsMode').checked&&!policy.kids_since;
 get('confirmFamily').hidden=!enabling;
 get('savePolicy').disabled=enabling&&!get('familyConsent').checked;
 get('exportPolicy').disabled=policy.disk!==get('diskPolicy').value||policy.optical!==get('discPolicy').value||(!policy.disk&&!policy.optical);
}
function applyPolicy(value){
 policy=value;
 get('policyFields').disabled=false;
 get('diskPolicy').value=value.disk;
 get('discPolicy').value=value.optical;
 get('kidsMode').checked=!!value.kids_since;
 get('familyConsent').checked=false;
 get('openFamily').hidden=!value.kids_since;
 get('policyStatus').textContent=value.changed_at?'Saved by '+value.changed_by+' · '+new Date(value.changed_at*1000).toLocaleString():'No saved settings for this device.';
 changed();
}
window.loadDevicePolicy=async()=>{
 const d=currentDevice;
 if(!d)return;
 const seq=++policyRequest;
 policy=null;
 get('policyTarget').textContent=d.hostname+' · '+d.device_id;
 get('policyFields').disabled=true;
 get('policyFields').hidden=true;
 get('mediaPolicy').hidden=d.os!=='windows';
 get('mediaUnavailable').hidden=d.os==='windows';
 get('policyStatus').textContent='Loading settings…';
 try{
 const result=await call('device-policy?device_id='+encodeURIComponent(d.device_id));
 if(seq!==policyRequest||currentDevice?.device_id!==d.device_id)return;
 get('policyFields').hidden=false;applyPolicy(result);
 }catch(e){if(seq===policyRequest)get('policyStatus').textContent=e.message}
};
get('policyFields').onchange=changed;
get('exportPolicy').onclick=()=>{
 if(policy?.device_id===currentDevice?.device_id&&currentDevice.os==='windows'&&!get('exportPolicy').disabled)exportMediaPolicy();
};
get('savePolicy').onclick=async()=>{
 if(!policy||currentDevice?.device_id!==policy.device_id)return;
 const seq=policyRequest;
 const kids=get('kidsMode').checked;
 if(!kids&&policy.kids_since&&!confirm('Turn off Kids mode and permanently clear the family report summaries for '+currentDevice.hostname+'? Ordinary fleet health data is unaffected.'))return;
 get('policyFields').disabled=true;
 try{
 const value=await call('device-policy?device_id='+encodeURIComponent(policy.device_id),{
 disk:get('diskPolicy').value,optical:get('discPolicy').value,kids,revision:policy.revision,consent:get('familyConsent').checked
 });
 if(seq!==policyRequest||value.device_id!==currentDevice?.device_id)return;
 applyPolicy(value);toast('Settings saved for '+currentDevice.hostname);
 }catch(e){if(seq===policyRequest)get('policyStatus').textContent=e.message}
 finally{if(seq===policyRequest)get('policyFields').disabled=false}
};
get('openFamily').onclick=()=>{reportTarget=policy.device_id;navigate('reports')};
function add(parent,tag,text,cls=''){
 const child=document.createElement(tag);child.textContent=text;child.className=cls;parent.append(child);return child;
}
function renderReport({selected,daily,apps}){
 const root=get('reportBody');
 const count=daily.reduce((sum,row)=>sum+row.count,0);
 const traffic=daily.reduce((sum,row)=>sum+row.received+row.sent,0);
 const avg=key=>(daily.reduce((sum,row)=>sum+row[key]*row.count,0)/count).toFixed(1)+'%';
 const pct=value=>value.toFixed(1)+'%';
 get('reportStatus').textContent=selected.status+' · Reporting since '+new Date(selected.since*1000).toLocaleString()+' · Last check-in '+new Date(selected.last).toLocaleString();
 if(!count){add(root,'p','No samples in this period. New summaries appear after the next device check-in.');return}
 const cards=add(root,'div','','familyCards');
 for(const [label,value] of [['Check-ins',count],['Average CPU',avg('cpu')],['Average memory',avg('ram')],['Network traffic',fmtBytes(traffic)]]){
 const card=add(cards,'div','');add(card,'span',label,'muted');add(card,'strong',value);
 }
 add(root,'h2','App activity');
 add(root,'p','Counts show check-ins where a recognized app was running, including background processes. The agent samples up to 50 processes. These counts do not measure screen time.','hint');
 if(!apps.length)add(root,'p','No recognized apps were observed in the samples.');
 for(const app of apps){
 const row=add(root,'div','','appObservation');
 add(row,'span',app.name);
 const bar=add(row,'progress','');bar.max=count;bar.value=app.count;bar.setAttribute('aria-label',app.name+' sightings');
 add(row,'strong',app.count+' / '+count);
 }
 add(root,'h2','Daily health');
 const scroll=add(root,'div','','familyTable');const table=add(scroll,'table','');
 const header=table.createTHead().insertRow();
 for(const name of ['Date (UTC)','Check-ins','Avg CPU','Avg memory','Last disk use','Received','Sent'])add(header,'th',name);
 const body=table.createTBody();
 for(const day of daily){
 const row=body.insertRow();
 for(const item of [day.day,day.count,pct(day.cpu),pct(day.ram),pct(day.disk),fmtBytes(day.received),fmtBytes(day.sent)])add(row,'td',item);
 }
 add(root,'p','Network totals include all measured interfaces and can include local and virtual network traffic. Reports cover up to 30 days.','hint');
 const btn=add(root,'button','Manage '+selected.name,'btn');
 btn.onclick=async()=>{await openDevice(encodeURIComponent(selected.id));if(currentDevice?.device_id===selected.id)switchDetail('mdm')};
}
window.loadFamilyReports=async()=>{
 const seq=++reportRequest;
 const select=get('reportDevice'),status=get('reportStatus');
 get('reportBody').replaceChildren();
 status.textContent='Loading reports…';select.disabled=true;
 try{
 const result=await call('family-reports?days='+get('reportDays').value+'&device_id='+encodeURIComponent(reportTarget));
 if(seq!==reportRequest||activePageId!=='reportsPage')return;
 select.replaceChildren(...result.devices.map(d=>new Option(d.name+' · '+d.id.slice(-6),d.id)));
 if(!result.selected){
 status.textContent='No Kids devices yet. Open a device, choose MDM and enable Kids device after you have permission.';
 const btn=add(get('reportBody'),'button','Choose a device','btn');btn.onclick=()=>navigate('devices');return;
 }
 select.value=result.selected.id;select.disabled=false;
 renderReport(result);
 }catch(e){if(seq===reportRequest){select.replaceChildren();status.textContent=e.message;reportTarget=''}}
};
get('reportDevice').onchange=()=>{reportTarget=get('reportDevice').value;loadFamilyReports()};
get('reportDays').onchange=get('reportReload').onclick=()=>loadFamilyReports();
window.clearFamilyView=()=>{
 ++policyRequest;++reportRequest;policy=null;reportTarget='';
 get('policyFields').hidden=true;get('reportBody').replaceChildren();get('reportDevice').replaceChildren();get('reportStatus').textContent='';
};
})();
