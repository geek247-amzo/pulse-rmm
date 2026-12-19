'use strict';
const trayPopup=new URLSearchParams(location.search).get('popup')==='1';
if(trayPopup){
  document.body.classList.add('supportWindow');
  document.title='Pulse support';
  document.querySelector('#login h1').textContent='Pulse support';
  document.querySelector('#login .muted').textContent='Sign in to chat or open a support ticket.';
}
window.addEventListener('hashchange',()=>{
  if(location.hash==='#chat' && $('helpLauncher') && !$('modal').open)showHelpdesk();
});
function mountHelpdesk(){
  if(me.role==='viewer'||$('helpLauncher'))return;
  const button=document.createElement('button');
  button.id='helpLauncher';
  button.className='primary';
  button.style.cssText='position:fixed;bottom:24px;right:154px;z-index:10;border-radius:28px;padding:13px 20px;box-shadow:0 8px 28px #152e6240';
  button.textContent='Chat & tickets';
  button.onclick=()=>showHelpdesk();
  $('workspace').append(button);
  if(location.hash==='#chat')showHelpdesk();
}
async function showHelpdesk(){
  const modal=$('modal'), panel=document.createElement('section');
  $('modalBody').replaceChildren(panel);
  panel.textContent='Opening support…';
  modal.classList.add('chatPopup');
  modal.setAttribute('aria-label','Pulse support');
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
  modal.addEventListener('close',()=>{panel.remove();image='';modal.classList.remove('chatPopup');modal.removeAttribute('aria-label');document.body.classList.remove('supportWindow')}, {once:true});
  try{
    const devices=await api('/api/v1/devices');
    if(!active())return;
    panel.innerHTML=`<div class="chatTop">
        <span class="chatMark" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"><path d="M21 11a9 9 0 0 1-12.7 8.2L3 21l1.6-5.1A9 9 0 1 1 21 11Z"/><path d="M6 11h3l2-4 2 8 2-4h3"/></svg></span>
        <h2 id="chatTitle">Pulse support<small>Help desk</small></h2>
        <button id="requests">My tickets</button><button id="chatClose" aria-label="Close chat">×</button>
      </div>
      <form id="chatForm">
        <div class="chatDevice">${select('device_id','Device',[['','General request'],...devices.map(x=>[x.device.device_id,x.device.hostname])])}</div>
        <div class="chatScroll">
          <div id="thread" aria-live="polite"><article class="message"><strong>Pulse support</strong><p>What can we help you with? Tell us what happened and what you’ve already tried.</p></article></div>
          <p class="chatPrivacy">Your first message opens a ticket visible to support staff. Leave out passwords and personal details.</p>
        </div>
        <fieldset>
          <details id="screenHelp"><summary>Add a screenshot for AI</summary>
          <div class="shotTools">
          <p>Hide private information. Choose a window, paste an image or select a file. Review it before sending it to AI.</p>
          <button type="button" id="captureShot">Choose window</button>
          <button type="button" id="chooseFile">Select image</button>
          <input hidden type="file" id="pickShot" accept="image/png,image/jpeg,image/webp" aria-label="Select screenshot">
          <div id="reviewShot" hidden><img alt="Screenshot preview"><button type="button" id="discardShot">Remove screenshot</button></div></div></details>
          <textarea aria-label="Message" name="body" maxlength="8000" rows="2" placeholder="Describe your issue…"></textarea>
          <div class="chatActions"><button class="primary" value="ask">Ask AI & log ticket</button><button value="save">Log ticket only</button></div>
        </fieldset>
        <output role="status"></output>
      </form>`;
    q('#chatClose').onclick=()=>{modal.close();if(trayPopup)window.close()};
    q('#requests').onclick=()=>{modal.close();render('tickets')};
    const form=q('form'), body=form.elements.body;
    body.oninput=()=>{if(/screenshot|screen shot|display|error|popup|blank screen/i.test(body.value))q('details').open=true};
    function draw(t){
      ticket=t;
      if(!active())return;
      form.elements.device_id.disabled=true;
      q('details').open=!!image;
      q('[value="ask"]').textContent='Ask AI';
      q('[value="save"]').textContent='Save update';
      const thread=q('#thread');
      thread.innerHTML=t.messages.filter(m=>!m.internal).map(m=>`<article class="message"><strong>${esc(m.author)}</strong> <small>${esc(new Date(m.at).toLocaleTimeString())}</small><p style="white-space:pre-wrap">${esc(m.body)}</p></article>`).join('');
      q('.chatPrivacy').hidden=true;
      q('#chatTitle small').textContent='Ticket · '+t.status.replaceAll('_',' ');
      body.placeholder='Add a follow-up…';
      for(const item of thread.children)if(item.querySelector('strong').textContent===t.messages[0].author)item.classList.add('fromUser');
      const scroll=q('.chatScroll');
      scroll.scrollTop=scroll.scrollHeight;
      if(t.messages.at(-1)?.author==='AI support' && /screenshot|screen shot/i.test(t.messages.at(-1)?.body||''))q('details').open=true;
    }
    function preview(source,w,h){
      if(!active()||busy||!w||!h)return;
      const canvas=document.createElement('canvas'),scale=Math.min(1,1800/Math.max(w,h));
      canvas.width=Math.max(1,Math.round(w*scale));canvas.height=Math.max(1,Math.round(h*scale));
      canvas.getContext('2d').drawImage(source,0,0,canvas.width,canvas.height);
      let jpeg=canvas.toDataURL('image/jpeg',.84);
      if(jpeg.length>900000)jpeg=canvas.toDataURL('image/jpeg',.55);
      if(jpeg.length>900000)throw Error('Choose a smaller image.');
      image=jpeg;q('img').src=image;q('#reviewShot').hidden=false;q('details').open=true;q('#reviewShot').scrollIntoView({block:'nearest'});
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
    q('#chooseFile').onclick=()=>q('#pickShot').click();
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
          clearImage();if(!/screenshot|screen shot/i.test(ticket.messages.at(-1)?.body||''))q('details').open=false;status('Advice saved. Tell us what you tried and what happened.');
        }
      }catch(err){status(err.message)}
      finally{busy=false;q('fieldset').disabled=false;if(active())body.focus()}
    };
    body.focus();
  }catch(e){panel.textContent=e.message;const close=document.createElement('button');close.textContent='Close';close.onclick=()=>modal.close();panel.append(close)}
}
