'use strict';

const deviceCategories = {
  software:'Applications', available_package_updates:'Available updates',
  sessions:'Signed-in users', volumes:'Volumes', disks:'Physical disks'
};
let inventoryKey='software';
let shownAssets;
const deviceIcons={
  cpu:'M6 6h12v12H6z M9 9h6v6H9z M9 3v3m6-3v3M9 18v3m6-3v3M3 9h3m-3 6h3M18 9h3m-3 6h3',
  ram:'M3 6h18v11H3z M7 10v3m5-3v3m5-3v3M7 17v2m5-2v2m5-2v2',
  disk:'M3 14l3-9h12l3 9v5H3z M3 14h18 M7 16.5h1m3 0h1',
  time:'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 7v5l3 2',
  software:'M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z',
  sessions:'M16 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0M4 21a8 7 0 0 1 16 0',
  security:'M12 3l8 3v5q0 7-8 10-8-3-8-10V6zM9 12l2 2 4-5',
  available_package_updates:'M4 10a8 8 0 0 1 14-3l2 3m0-6v6h-6M20 14a8 8 0 0 1-14 3l-2-3m0 6v-6h6',
  logs:'M3 12h5l3-8 4 16 3-8h3',
  monitor:'M3 4h18v13H3zM8 21h8m-4-4v4'
};
function deviceIcon(key){
  return `<svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round" stroke-linecap="round"><path d="${deviceIcons[key]||deviceIcons.disk}"/></svg>`;
}

function switchDetail(view,category){
  if(view==='mdm')loadDevicePolicy();
  if(view==="updates"){view="inventory";category="available_package_updates"}
  if(view==="inventory"&&!category&&inventoryKey==="available_package_updates")category="software";
  document.querySelectorAll('#deviceWorkspace .deviceView').forEach(p=>p.hidden=p.id!=='view-'+view);
  for(const button of document.querySelectorAll('.deviceTabs button')){
    const active=button.dataset.view===(view==="inventory" && category==="available_package_updates"?"updates":view);
    button.setAttribute('aria-pressed',String(active));
    if(active && button.parentElement.scrollWidth>button.parentElement.clientWidth)
      button.parentElement.scrollLeft=button.offsetLeft-16;
  }
  if(category) selectInventory(category);
}
document.getElementById('deviceWorkspace').addEventListener('click',event=>{
  const link=event.target.closest('[data-view]');
  if(link){
    switchDetail(link.dataset.view,link.dataset.asset);
    if(!link.closest('.deviceTabs')){
      const active=document.querySelector('.deviceTabs [aria-pressed=true]');
      active.focus({preventScroll:true});
      active.parentElement.scrollIntoView({block:'nearest'});
    }
  }
});
function prepareDetail(){
  byId('deviceWorkspace').hidden=true;
  byId('detailLoading').hidden=false;
  byId('detailLoading').textContent='Loading device…';
  byId('threatAnalysis').replaceChildren();
  document.querySelectorAll('.activitySearch').forEach(el=>el.value='');
  byId('assetFilter').value='';
  inventoryKey='software';
  shownAssets=null;
  currentLogs=[];
  currentHistory=[];
  switchDetail('overview');
}
function detailError(message){
  byId('detailLoading').textContent=message+' · Use Refresh to try again.';
  byId('detailLoading').hidden=false;
}
function filterActivity(input){
  const list=byId(input.dataset.list);
  const query=input.value.trim().toLocaleLowerCase();
  let count=0;
  for(const row of list.children){
    row.hidden=!!query&&!row.textContent.toLocaleLowerCase().includes(query);
    if(!row.hidden)count++;
  }
  input.nextElementSibling.hidden=!query||count>0;
}
for(const [id,label] of [['processList','processes'],['serviceList','services'],['deviceLogs','logs']]){
  const list=document.getElementById(id);
  const input=document.createElement('input');
  input.type='search';
  input.className='activitySearch';
  input.dataset.list=id;
  input.placeholder='Filter '+label;
  input.setAttribute('aria-label',input.placeholder);
  input.oninput=()=>filterActivity(input);
  const note=document.createElement('p');
  note.hidden=true;
  note.className='muted';
  note.textContent='No matching '+label+'.';
  list.before(input,note);
}
function finishDetail(){
  document.querySelectorAll('.activitySearch').forEach(filterActivity);
  byId('detailLoading').hidden=true;
  byId('deviceWorkspace').hidden=false;
}
async function refreshDetail(){
  const button=byId('refreshDevice');
  button.disabled=true;
  button.textContent='Refreshing…';
  try {await loadDevice(currentDevice.device_id,false)}
  finally {button.disabled=false;button.textContent='↻ Refresh'}
}
function displayUptime(seconds){
  if(seconds==null)return '—';
  const d=Math.floor(seconds/86400),h=Math.floor(seconds%86400/3600),m=Math.floor(seconds%3600/60);
  return d ? d+'d '+h+'h' : h ? h+'h '+m+'m' : m ? m+'m' : '< 1m';
}
const meterValue=v=>Math.min(100,Math.max(0,Math.round(v)));
function usageMeter(value){
  return `<span class="usageMeter"><span style="width:${meterValue(value)}%"></span></span>`;
}
function volumeInfo(volume){
  if(!volume.total_bytes)return 'Capacity unavailable';
  const used=meterValue(100*(1-(volume.free_bytes||0)/volume.total_bytes));
  return `<span>${fmtBytes(volume.free_bytes||0)} free of ${fmtBytes(volume.total_bytes)}</span>${usageMeter(used)}<strong>${used}% used</strong>`;
}
function inventoryCount(key){
  const cat=currentDevice.assets?.[key];
  if(!['ok','partial'].includes(cat?.status))return 'Unavailable';
  return String(cat.items?.length||0)+(cat.status==='partial'?' +':'');
}
function renderSummary({device:d,logsAvailable}){
  const metrics=[
    ['cpu','CPU usage',d.cpu_percent,d.cpu_count?d.cpu_count+' logical processors':'Processor load','#93afff'],
    ['ram','Memory',d.ram_percent,d.total_ram?fmtBytes(d.used_ram)+' of '+fmtBytes(d.total_ram):'Capacity unavailable','#61d6e5'],
    ['disk','Storage',d.disk_percent,d.total_disk?fmtBytes(d.used_disk)+' of '+fmtBytes(d.total_disk):'Capacity unavailable','#63d9ac'],
    ['time','Uptime',null,'Since last restart','#c2acff']
  ];
  byId('pulseMetrics').innerHTML=metrics.map(([key,label,value,note,color])=>`
    <div class="metric" style="--accent:${color}">
      <div>${deviceIcon(key)}${label}</div>
      <strong>${key==='time'?esc(displayUptime(d.uptime)):value==null?'—':meterValue(value)+'<small>%</small>'}</strong>
      <span>${esc(note)}</span>${value!=null?usageMeter(value):''}
    </div>`).join('');
  const facts=[
    ['Operating system',d.platform||d.os],['Processor',d.cpu_model],
    ['IP address',(d.ip_addresses||[]).join(', ')],['Agent mode',[d.agent_mode,d.agent_access||d.assets?.privilege].filter(Boolean).join(' · ')],
    ['Device ID',d.device_id]
  ];
  byId('detailFacts').innerHTML=facts.map(([name,value])=>`<div><dt>${name}</dt><dd>${esc(value||'Not reported')}</dd></div>`).join('');
  const checks=d.security_checks||[];
  const assessed=checks.filter(c=>['pass','fail'].includes(c.status));
  const failures=assessed.filter(c=>c.status==='fail').length;
  const security=failures?failures+' failed':assessed.length?assessed.length+' of '+checks.length+' passed':'Not assessed';
  const rows=[
    ['software','Applications',inventoryCount('software'),'inventory'],
    ['sessions',d.os==='windows'?'Console users':'Signed-in users',inventoryCount('sessions'),'inventory'],
    ['available_package_updates','Available updates',inventoryCount('available_package_updates'),'inventory'],
    ['security','Security checks',security,'security'],
    ['logs','Warnings & errors · 24h',!logsAvailable?'Unavailable':currentLogs.length===100?'100+':currentLogs.length,'activity']
  ];
  byId('deviceInsights').innerHTML=rows.map(([icon,label,value,view])=>`
    <button data-view="${view}" ${view==='inventory'?'data-asset="'+icon+'"':''}>
      ${deviceIcon(icon)}<span>${label}</span><strong class="${(icon==='security'&&failures)||(icon==='logs'&&Number(value)>0)?'attention':''}">${esc(value)}</strong><span aria-hidden="true">›</span>
    </button>`).join('');
  const volumes=d.assets?.volumes?.items||[];
  byId('volumeRows').innerHTML=volumes.length?volumes.slice(0,3).map(v=>
    `<div>${deviceIcon('disk')}<b>${esc(v.name)}</b>${volumeInfo(v)}</div>`).join(''):'<span class="muted">No mounted volumes reported yet.</span>';
  const stamp=d.assets?.collected_at;
  byId('assetStamp').textContent=stamp?'Collected '+new Date(stamp).toLocaleString()+(Date.now()-Date.parse(stamp)>7200000?' · Stale':''):'Waiting for inventory';
  if(shownAssets!==stamp){
    shownAssets=stamp;
    byId('assetMenu').innerHTML=Object.entries(deviceCategories).map(([key,label])=>
      `<button data-key="${key}">${deviceIcon(key)}<span>${label}</span><strong>${inventoryCount(key)==='Unavailable'?'—':inventoryCount(key)}</strong></button>`).join('');
    selectInventory(inventoryKey);
  }
}
document.getElementById('assetMenu').onclick=event=>{
  const button=event.target.closest('[data-key]');
  if(button)selectInventory(button.dataset.key);
};
document.getElementById('assetFilter').oninput=renderInventoryRows;
function selectInventory(key){
  if(key!==inventoryKey)byId('assetFilter').value='';
  inventoryKey=key;
  if(!byId("view-inventory").hidden)for(const b of document.querySelectorAll('.deviceTabs [data-view="inventory"],.deviceTabs [data-view="updates"]'))b.setAttribute("aria-pressed",String(!!b.dataset.asset===(key==="available_package_updates")));
  window.showPatchControls?.(key);
  byId('assetTitle').textContent=deviceCategories[key];
  for(const button of byId('assetMenu').children)button.setAttribute('aria-pressed',String(button.dataset.key===key));
  renderInventoryRows();
}
function renderInventoryRows(){
  const category=currentDevice.assets?.[inventoryKey];
  const filter=byId('assetFilter').value.trim().toLocaleLowerCase();
  const rows=(category?.items||[]).filter(x=>[x.name,x.value].join(' ').toLocaleLowerCase().includes(filter));
  const status=category?.status;
  byId('assetSource').textContent=[category?.source,status&&status!=='ok'?status.replaceAll('_',' '):'',rows.length+' shown'].filter(Boolean).join(' · ');
  if(inventoryKey==='software')rows.sort((a,b)=>a.name.localeCompare(b.name));
  const list=byId('assetContent');
  list.scrollTop=0;
  list.innerHTML=rows.map(v=>`<div class="assetRow"><b>${esc(v.name)}</b><span>${esc(v.value)}</span>${inventoryKey==='volumes'?volumeInfo(v):''}</div>`).join('');
  if(!rows.length)list.textContent=filter?'No matching items.':status==='ok'?'No items reported.':'Inventory unavailable for this category.';
}

function addTrendStats(configs){
  const grid=byId('chartGrid');
  grid.hidden=!currentHistory.length;
  if(grid.hidden)return;
  configs.forEach(([,key],index)=>{
    const values=currentHistory.map(row=>Number(row[key])).filter(Number.isFinite);
    if(!values.length)return;
    const mean=values.reduce((a,b)=>a+b,0)/values.length;
    const stats=document.createElement('div');
    stats.className='trendStats';
    stats.textContent='Average '+Math.round(mean)+'%  ·  Peak '+Math.round(Math.max(...values))+'%';
    grid.children[index].append(stats);
  });
}
