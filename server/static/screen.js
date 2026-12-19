(() => {
const host=document.getElementById('pairDevice');
const support=location.pathname.endsWith('/support.html');
if(!host&&!support)return;
const modal=document.createElement('dialog');
modal.id='shareDialog';
modal.innerHTML='<h2>Attended screen sharing</h2><p role="status"></p><video autoplay playsinline muted hidden></video><button class="btn" id="stopSharing">End session</button>';
document.body.append(modal);
const video=modal.querySelector('video'),note=modal.querySelector('p');
let session;
async function signal(s,action,sdp=''){
 const response=await fetch('/api/v1/screen',{method:'POST',headers:{...(host?auth():{}),'Content-Type':'application/json','X-Pulse-CSRF':'1'},
 body:JSON.stringify({action,code:s.code,device:s.device,sdp}),signal:AbortSignal.timeout(12000)});
 const data=await response.json();
 if(!response.ok){
  if(response.status===404&&action==='poll'){s.member=false;throw Error('Screen sharing ended.')}
  throw Error(data.error||'Session unavailable');
 }
 return data;
}
function stop(){
 const s=session;session=null;
 if(s){
 clearTimeout(s.timer);
 s.peer?.close();s.stream?.getTracks().forEach(track=>track.stop());
 if(s.code&&s.member)signal(s,'stop').catch(()=>{});
 }
 video.srcObject=null;video.hidden=true;modal.close();
}
modal.oncancel=stop;document.getElementById('stopSharing').onclick=stop;
window.addEventListener('pagehide',stop);
function fail(s,error){if(session===s){stop();alert(error.message)}}
async function local(peer,description){
 await peer.setLocalDescription(description);
 if(peer.iceGatheringState!=='complete')await new Promise(resolve=>{
 const timer=setTimeout(resolve,4000);
 peer.onicegatheringstatechange=()=>{if(peer.iceGatheringState==='complete'){clearTimeout(timer);resolve()}};
 });
 return peer.localDescription.sdp;
}
async function poll(s){
 if(session!==s)return;
 try{
 const reply=await signal(s,'poll');if(session!==s)return;
 if(!s.peer.remoteDescription){
 if(host&&reply.offer){
 await s.peer.setRemoteDescription({type:'offer',sdp:reply.offer});
 await signal(s,'answer',await local(s.peer,await s.peer.createAnswer()));
 }else if(support&&reply.answer)await s.peer.setRemoteDescription({type:'answer',sdp:reply.answer});
 }
 if(session===s)s.timer=setTimeout(()=>poll(s),2000);
 }catch(e){fail(s,e)}
}
async function begin(){
 if(session)return;
 if(!window.isSecureContext||!window.RTCPeerConnection){alert('Use HTTPS or localhost for screen sharing.');return}
 const s=session={};
 try{
 s.peer=new RTCPeerConnection({iceServers:[]});
 s.peer.onconnectionstatechange=()=>{if(session===s&&['failed','disconnected'].includes(s.peer.connectionState))fail(s,Error('Screen sharing disconnected.'))};
 if(host){
 s.device=currentDevice.device_id;
 const result=await signal(s,'create');
 s.code=result.code;s.member=true;
 note.textContent='Give this code only to the person at the device. Open Support → Share screen within five minutes. Code: '+s.code;
 s.peer.ontrack=e=>{if(session===s){video.hidden=false;video.srcObject=e.streams[0];note.textContent='Viewing the screen chosen by the participant. View only.'}};
 }else{
 s.code=prompt('Enter the code from your support operator')?.trim();
 if(!s.code){stop();return}
 const preview=await signal(s,'preview');
 if(!confirm('Share a screen with '+preview.viewer+' for '+preview.device+'? Close private content first. You can stop at any time.')){stop();return}
 s.stream=await navigator.mediaDevices.getDisplayMedia({video:true,audio:false});
 const track=s.stream.getVideoTracks()[0];track.onended=stop;s.peer.addTrack(track,s.stream);
 note.textContent='Sharing with '+preview.viewer+'. No keyboard or mouse access.';
 const offer=await local(s.peer,await s.peer.createOffer());
 await signal(s,'offer',offer);s.member=true;
 }
 if(session===s){modal.showModal();poll(s)}
 }catch(e){fail(s,e)}
}
if(host)host.onclick=begin;
else{
 const btn=document.createElement('button');btn.textContent='Share screen';btn.onclick=begin;
 const out=document.getElementById('signout');out.before(btn);
 const render=()=>{btn.hidden=out.classList.contains('hidden');if(btn.hidden)stop()};
 new MutationObserver(render).observe(out,{attributes:true});render();
}
})();
