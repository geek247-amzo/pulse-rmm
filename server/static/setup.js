async function checkSetup(headers = {}) {
  const url = '/api/v1/setup';
  const response = await fetch(url, {headers, cache:'no-store'});
  if (!response.ok) throw Error('Could not check workspace setup');
  if (!(await response.json()).required || document.querySelector('#firstSetup')) return;
  const dialog = document.createElement('dialog');
  dialog.id = 'firstSetup';
  dialog.innerHTML = `<style>
    #firstSetup{background:#102038;color:#edf5ff;border:1px solid #355473;border-radius:20px;width:min(550px,94vw);padding:26px;max-height:90vh;overflow:auto}
    #firstSetup::backdrop{background:#030c1cec}
    #firstSetup label{display:block;margin:12px 0;color:#c6d9ed}
    #firstSetup input{display:block;width:100%;padding:10px;border-radius:8px;background:#08162a;color:white;border:1px solid #496381;margin-top:4px}
    #firstSetup fieldset{border:1px solid #355473;border-radius:12px;margin:16px 0;padding:12px}
    #firstSetup button{background:#99e7da;color:#092233;border:none;border-radius:9px;padding:10px 16px;cursor:pointer}
    #firstSetup button[type=button]{color:#def;background:#28405d}
    #firstSetup footer{display:flex;justify-content:space-between;margin-top:20px}
    #firstSetup [hidden]{display:none}
  </style><form>
    <small></small><h2></h2>
    <section><p>Create your first managed customer. You can edit it later in Workspace.</p>
    <label>Company name<input required maxlength="160" name="company" autocomplete="organization"></label>
    <label>Time zone<input required name="timezone"></label></section>
    <section hidden><div></div><button type="button">+ Add site</button></section>
    <section hidden><p style="white-space:pre-wrap"></p></section>
    <p role="alert" style="color:#ffb9b9"></p>
    <footer><button type="button">Back</button><button type="submit">Continue</button></footer>
  </form>`;
  const form = dialog.querySelector('form');
  const panels = [...form.querySelectorAll('section')];
  const [back,next] = form.querySelectorAll('footer button');
  const error = form.querySelector('[role=alert]');
  form.elements.timezone.value = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  const sites = panels[1].querySelector('div');
  function addSite() {
    if (sites.children.length >= 25) return;
    const box = document.createElement('fieldset');
    box.innerHTML = `<legend>Site and primary contact</legend>
      <label>Site name<input required name="name" maxlength="160"></label>
      <label>Street address and city<input required name="address" maxlength="400"></label>
      <label>Contact name<input required name="contact" maxlength="160"></label>
      <label>Email<input required type="email" name="email" maxlength="254"></label>
      <label>Phone (optional)<input type="tel" name="phone" maxlength="50"></label>`;
    if (sites.children.length) {
      const remove = document.createElement('button');
      remove.type = 'button';
      remove.textContent = 'Remove site';
      remove.onclick = () => box.remove();
      box.append(remove);
    }
    sites.append(box);
    box.querySelector('input').focus();
  }
  panels[1].querySelector('button').onclick = addSite;
  addSite();
  let step = 0, payload;
  function show(n) {
    step = n;
    error.textContent = '';
    panels.forEach((p,i) => {
      p.hidden = i !== n;
      p.querySelectorAll('input').forEach(input => input.disabled = p.hidden);
    });
    form.querySelector('small').textContent = 'WORKSPACE SETUP  /  '+(n+1)+' OF 3';
    form.querySelector('h2').textContent = ['Your company','Sites and contacts','Review setup'][n];
    back.hidden = n === 0;
    next.textContent = n === 2 ? 'Create workspace' : 'Continue';
    dialog.scrollTop = 0;
    panels[n].querySelector('input')?.focus();
  }
  back.onclick = () => show(step-1);
  form.onsubmit = async event => {
    event.preventDefault();
    if (step === 0) return show(1);
    if (step === 1) {
      payload = {company:form.elements.company.value.trim(), timezone:form.elements.timezone.value.trim(),
        sites:[...sites.children].map(box => Object.fromEntries([...box.querySelectorAll('input')].map(i=>[i.name,i.value.trim()])))};
      panels[2].querySelector('p').textContent = [payload.company,payload.timezone,...payload.sites.map(s=>'\n'+[s.name,s.address,s.contact,s.email,s.phone].filter(Boolean).join('\n'))].join('\n');
      return show(2);
    }
    next.disabled = back.disabled = true;
    try {
      const result = await fetch(url,{method:'POST',headers:{...headers,'Content-Type':'application/json','X-Pulse-CSRF':'1'},body:JSON.stringify(payload)});
      if (result.status === 409) return location.reload();
      if (!result.ok) throw Error((await result.json()).error || 'Setup failed');
      dialog.close();
      dialog.remove();
      location.reload();
    } catch(e) { error.textContent = e.message; }
    finally { next.disabled = back.disabled = false; }
  };
  dialog.oncancel = event => event.preventDefault();
  document.body.append(dialog);
  dialog.showModal();
  show(0);
}
