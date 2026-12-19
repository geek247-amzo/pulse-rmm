'use strict';
window.addEventListener('hashchange',()=>{
  if(location.hash==='#chat' && $('helpLauncher') && !$('modal').open)showHelpdesk();
});
function mountHelpdesk(){
  if(me.role==='viewer'||$('helpLauncher'))return;
  const button=document.createElement('button');
  button.id='helpLauncher';
  button.className='primary';
  button.style.cssText='position:fixed;bottom:22px;right:18px;z-index:10;border-radius:28px;padding:13px 20px;box-shadow:0 8px 28px #152e6240';
  button.textContent='Chat & tickets';
  button.onclick=()=>showHelpdesk();
  $('workspace').append(button);
  if(location.hash==='#chat')showHelpdesk();
}
async function showHelpdesk(){
  const modal=$('modal'), panel=document.createElement('section');
  $('modalBody').replaceChildren(panel);
  panel.textContent='Opening support…';
  modal.showModal();
  let ticket=null, image='', busy=false;
  const active=()=>panel.isConnected && modal.open;
  const q=selector=>panel.querySelector(selector);
  const status=text=>q('output').textContent=text;
  const clearImage=()=>{
    image='';
    q('img').removeAttribute('src');
    q('#reviewShot').hidden=true;
    q('#pickShot').value='';
  };
  modal.addEventListener('close',()=>{panel.remove();image=''}, {once:true});
  try{
    const devices=await api('/api/v1/devices');
    if(!active())return;
    panel.innerHTML=`<div class="row"><h2>Pulse support</h2><button id="requests">My tickets</button></div>
      <p class="muted">Your first message opens a ticket. Support staff can read the conversation. Leave out passwords and personal details.</p>
      <div id="thread" class="messages" aria-live="polite" style="max-height:32vh;overflow:auto;overflow-wrap:anywhere"></div>
      <form id="chatForm"><fieldset style="border:0;padding:0;margin:0;min-width:0">
      ${select('device_id','Device',[['','General request'],...devices.map(x=>[x.device.device_id,x.device.hostname])])}
      <label>What happened?<textarea name="body" maxlength="8000" rows="3" placeholder="Describe the problem or what you tried"></textarea></label>
      <details id="screenHelp"><summary>Add a screenshot for AI</summary>
      <p>Choose one window or paste an image here. Hide private information first. Only the reviewed image goes to the configured AI provider when you send. The ticket keeps the advice.</p>
      <button type="button" id="captureShot">Choose window</button>
      <input type="file" id="pickShot" accept="image/png,image/jpeg,image/webp">
      <div id="reviewShot" hidden><img alt="Screenshot preview" style="display:block;max-width:100%;max-height:220px"><button type="button" id="discardShot">Remove screenshot</button></div></details>
      <div class="row"><button class="primary" value="ask">Ask AI & log ticket</button><button value="save">Log ticket only</button></div>
      </fieldset></form><output role="status" style="display:block;padding:10px 0"></output>`;
    q('#requests').onclick=()=>{modal.close();render('tickets')};
    const form=q('form'), body=form.elements.body;
    body.oninput=()=>{if(/screenshot|screen shot|display|error|popup|blank screen/i.test(body.value))q('details').open=true};
    function draw(t){
      ticket=t;
      if(!active())return;
      form.elements.device_id.disabled=true;
      q('[value="ask"]').textContent='Ask AI';
      q('[value="save"]').textContent='Save update';
      const thread=q('#thread');
      thread.innerHTML=t.messages.filter(m=>!m.internal).map(m=>`<article class="message"><strong>${esc(m.author)}</strong> <small>${esc(new Date(m.at).toLocaleTimeString())}</small><p style="white-space:pre-wrap">${esc(m.body)}</p></article>`).join('');
      thread.scrollTop=thread.scrollHeight;
      if(/screenshot|screen shot|display|error|popup|blank screen/i.test(t.messages.at(-1)?.body||''))q('details').open=true;
    }
    function preview(source,w,h){
      if(!active()||busy||!w||!h)return;
      const canvas=document.createElement('canvas'),scale=Math.min(1,1800/Math.max(w,h));
      canvas.width=Math.max(1,Math.round(w*scale));canvas.height=Math.max(1,Math.round(h*scale));
      canvas.getContext('2d').drawImage(source,0,0,canvas.width,canvas.height);
      let jpeg=canvas.toDataURL('image/jpeg',.84);
      if(jpeg.length>900000)jpeg=canvas.toDataURL('image/jpeg',.55);
      if(jpeg.length>900000)throw Error('Choose a smaller image.');
      image=jpeg;q('img').src=image;q('#reviewShot').hidden=false;q('details').open=true;
      status('Check the preview before sending.');
    }
    async function pick(file){
      if(!file||busy)return;
      clearImage();
      try{
        if(file.size>12*1024*1024||!['image/png','image/jpeg','image/webp'].includes(file.type))throw Error('Select a PNG, JPEG or WebP under 12 MiB.');
        const bitmap=await createImageBitmap(file);
        try{preview(bitmap,bitmap.width,bitmap.height)}finally{bitmap.close()}
      }catch(e){status(e.message)}
    }
    q('#pickShot').onchange=e=>pick(e.target.files[0]);
    panel.onpaste=e=>{if(e.clipboardData.files.length){e.preventDefault();pick(e.clipboardData.files[0])}};
    q('#discardShot').onclick=()=>{clearImage();status('Screenshot removed.')};
    const capture=q('#captureShot');
    if(!navigator.mediaDevices?.getDisplayMedia){
      capture.disabled=true;capture.textContent='Live capture requires HTTPS or localhost. Paste or choose an image.';
    }
    capture.onclick=async()=>{
      clearImage();
      let stream;
      try{
        stream=await navigator.mediaDevices.getDisplayMedia({video:true,audio:false});
        if(!active())return;
        const video=document.createElement('video');video.muted=true;video.srcObject=stream;
        await Promise.race([video.play(),new Promise((_,reject)=>setTimeout(reject,5000))]);
        preview(video,video.videoWidth,video.videoHeight);
      }catch{status('Capture cancelled or unavailable. Paste or choose an image.')}
      finally{stream?.getTracks().forEach(t=>t.stop())}
    };
    form.onsubmit=async e=>{
      e.preventDefault();
      if(busy)return;
      const ask=e.submitter?.value==='ask',text=body.value.trim(),shot=image;
      if(!ticket&&text.length<3)return status('Describe your issue first.');
      if(!ask&&!text)return status('Enter an update to save.');
      if(!ask&&shot)return status('Remove the preview to save a text-only note.');
      const health=!!form.elements.device_id.value;
      if(ask&&!confirm('Save this conversation in support tickets and send recent visible messages'+(health?', selected device OS, last check-in, status, CPU, RAM and disk usage':'')+(shot?' and the previewed screenshot':'')+' to the configured AI provider?'))return;
      busy=true;q('fieldset').disabled=true;
      try{
        const base='/api/v1/tickets';
        status('Saving…');
        if(!ticket)draw(await api(base,'POST',{subject:Array.from(text).slice(0,48).join(''),body:text,device_id:form.elements.device_id.value}));
        else if(text)draw(await api(base+'/'+ticket.id+'/messages','POST',{body:text,internal:false}));
        if(!active())return;
        body.value='';
        status('Saved in Support requests.');
        if(ask){
          status('Ticket saved. Checking the issue…');
          draw(await api(base+'/'+ticket.id+'/assist','POST',{consent:true,screenshot:shot,share_image:!!shot,share_health:health}));
          clearImage();status('Advice saved. Tell us what you tried and what happened.');
        }
      }catch(err){status(err.message)}
      finally{busy=false;q('fieldset').disabled=false;if(active())body.focus()}
    };
    body.focus();
  }catch(e){panel.textContent=e.message}
}
