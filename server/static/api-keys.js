'use strict';
window.addEventListener('hashchange',()=>{
  if(location.hash==='#keys' && admin() && page!=='keys')render('keys');
});
async function keys(){
  const [rows,status,customers,spec]=await Promise.all([
    api('/api/v1/keys'),api('/api/v1/status'),api('/api/v1/customers'),api('/openapi-v1.json')
  ]);
  if(page!=='keys')return;
  const labels=spec['x-scopes'], profiles={
    'Fleet monitoring':['devices.read','patches.read'],
    'Support desk':['devices.read','support.read','support.write','messages.send'],
    'Update reporting':['patches.read'],
    'Audit and operations':['audit.read'],
    'Custom':[]
  };
  const names=new Map(customers.map(c=>[c.id,c.name]));
  const targets=customers.filter(c=>c.active);
  $('content').innerHTML=`<section class="card apiCard">
    <div class="row"><h2>Agent API keys</h2><a href="/api-reference.html" target="_blank" rel="noopener">Browse API reference ↗</a></div>
    <p>Issue one key per integration. Only the selected permissions apply. Update dispatch, Kids reports and remote sessions require a signed-in user.</p>
    <form id="keyForm">
      <div class="apiGrid">
        <label>Integration name<input name="name" required maxlength="80" placeholder="e.g. Help desk sync"></label>
        <label>Expires after (days)<input name="days" type="number" min="1" max="365" value="30" required></label>
        <label>Customer access<select name="customer" required><option value="">Choose a customer</option>${targets.map(c=>`<option value="${esc(c.id)}">${esc(c.name)}</option>`).join('')}<option value="*">All customers, including future customers</option></select></label>
        ${select('profile','Permission preset',Object.keys(profiles).map(k=>[k,k]))}
      </div>
      <fieldset><legend>Permissions</legend><div class="apiGrid">${status.known_scopes.map(scope=>`<label class="grant"><input type="checkbox" name="scope" value="${esc(scope)}"><span><b>${esc(scope)}</b><small>${esc(labels[scope]||'Review this permission in the API reference.')}</small></span></label>`).join('')}</div></fieldset>
      <p id="grantSummary" aria-live="polite"></p>
      <button type="submit" class="primary">Create scoped key</button>
    </form><section id="newKey" hidden aria-live="polite"></section>
    </section><section class="card apiCard"><h2>Issued keys</h2>
    <div style="overflow:auto"><table><thead><tr><th>Integration</th><th>Customers</th><th>Permissions</th><th>Expires</th><th>Status</th></tr></thead><tbody>
    ${rows.map(k=>{const state=k.revoked?'Revoked':k.expires*1000<=Date.now()?'Expired':'Active';return `<tr><td><b>${esc(k.name)}</b><br>${esc(k.prefix)}…</td><td>${k.customers?.length?k.customers.map(id=>esc(names.get(id)||id)).join(', '):'All customers'}</td><td>${esc(k.scopes.join(', '))}</td><td>${esc(new Date(k.expires*1000).toLocaleString())}</td><td>${state}${state==='Active'?` <button data-revoke="${esc(k.id)}">Revoke</button>`:''}</td></tr>`}).join('')}
    </tbody></table></div>${rows.length?'':'<p>No keys issued.</p>'}</section>`;
  const form=$('keyForm'),submit=form.querySelector('button'),profile=form.elements.profile;
  const checks=[...form.querySelectorAll('[name=scope]')];
  const chosen=()=>checks.filter(c=>c.checked).map(c=>c.value);
  function update(){
    const grants=chosen(),target=form.elements.customer.value;
    const missing=grants.includes('messages.send')&&!grants.includes('support.write');
    $('grantSummary').textContent=grants.length+' permissions · '+(target==='*'?'All customers':names.get(target)||'Choose a customer')+(missing?' · Replies also require support.write':'');
    submit.disabled=!grants.length||missing||!target;
  }
  function preset(){for(const c of checks)c.checked=profiles[profile.value].includes(c.value);update()}
  profile.onchange=preset;
  for(const c of checks)c.onchange=()=>{profile.value='Custom';update()};
  form.elements.customer.onchange=update;
  preset();
  form.onsubmit=async e=>{
    e.preventDefault();
    const data=new FormData(form),customer=data.get('customer');
    if(!customer||!chosen().length||submit.disabled)return;
    if(customer==='*'&&!confirm('Grant these permissions to every current and future customer?'))return;
    submit.disabled=true;
    try{
      const result=await api('/api/v1/keys','POST',{name:data.get('name').trim(),days:Number(data.get('days')),customers:customer==='*'?[]:[customer],scopes:chosen()});
      if(!form.isConnected)return;
      form.hidden=true;
      const panel=$('newKey');
      panel.hidden=false;
      panel.innerHTML='<h3>Store your key now</h3><p>The secret is shown once. Store it in your integration’s secret manager. Never share it in a ticket or chat.</p><pre id="issuedSecret" class="mono" tabindex="0"></pre><button id="copyKey">Copy key</button> <button id="clearKey" class="primary">I stored it securely</button>';
      $('issuedSecret').textContent=result.key;
      $('copyKey').onclick=async e=>{
        try{await navigator.clipboard.writeText($('issuedSecret').textContent);e.target.textContent='Copied'}
        catch{window.getSelection().selectAllChildren($('issuedSecret'));e.target.textContent='Selected · copy manually'}
      };
      $('clearKey').onclick=()=>{panel.replaceChildren();render('keys')};
      $('issuedSecret').focus();
    }catch(err){update();notice(err.message,true)}
  };
  $('content').querySelectorAll('[data-revoke]').forEach(b=>b.onclick=async()=>{
    if(!confirm('Immediately revoke access for this integration?'))return;
    try{await api('/api/v1/keys/'+encodeURIComponent(b.dataset.revoke),'DELETE');await render('keys')}catch(err){notice(err.message,true)}
  });
}
