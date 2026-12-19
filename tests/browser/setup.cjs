// Run against a disposable empty workspace only.
const {chromium}=require('playwright');
const assert=require('node:assert/strict');
(async()=>{
  const url=process.env.PULSE_SETUP_FIXTURE;
  assert.match(url,/^http:\/\/127\.0\.0\.1:18081$/);
  const browser=await chromium.launch({channel:process.env.BROWSER_CHANNEL || undefined});
  try{
    const page=await browser.newPage();
    page.setDefaultTimeout(6000);
    page.on('pageerror',e=>console.error(e.message));
    await page.goto(url,{waitUntil:'domcontentloaded'});
    await page.fill('#username','owner');
    await page.fill('#password',process.env.ADMIN_PASSWORD);
    await page.press('#password','Enter');
    const wizard=page.locator('#firstSetup');
    await wizard.locator('[name=company]').fill('Example');
    await wizard.getByText('Continue').click();
    await wizard.getByText('+ Add site').click();
    for(let i=0;i<2;i++){
      const site=wizard.locator('fieldset').nth(i);
      for(const [key,value] of Object.entries({name:'Office '+i,address:'Cape Town',contact:'Alex',email:'alex@example.org'})){
        await site.locator('[name='+key+']').fill(value);
      }
    }
    await wizard.getByText('Continue').click();
    await Promise.all([page.waitForEvent('domcontentloaded'),wizard.getByText('Create workspace').click()]);
    const state=await page.request.get(url+'/api/v1/setup');
    assert.deepEqual(await state.json(),{required:false});
    // Appearance tests should not start a real Codex process in the temporary profile.
    await page.route('**/api/settings/codex/status',route=>route.fulfill({json:{configured:false}}));
    await page.waitForSelector('#shell:visible');
    await page.evaluate(()=>navigate('settings'));
    const expectTheme=theme=>page.waitForFunction(value=>document.documentElement.dataset.theme===value,theme);
    await page.emulateMedia({colorScheme:'dark'});
    await expectTheme('dark');
    await page.check('[name=appearance][value=light]');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.waitForSelector('#shell:visible');
    await expectTheme('light');
    await page.evaluate(()=>navigate('settings'));
    await page.check('[name=appearance][value=dark]');
    await page.emulateMedia({colorScheme:'light'});
    await expectTheme('dark');
    await page.check('[name=appearance][value=system]');
    await expectTheme('light');
    await page.emulateMedia({colorScheme:'dark'});
    await expectTheme('dark');
    await page.evaluate(()=>navigate('deploy'));
    assert.equal(await page.locator('#deployPage #diskPolicy').count(),0);
    await page.waitForSelector('#enrollLocation:enabled');
    await page.selectOption('#enrollLocation',{label:'Office 1'});
    await page.selectOption('#enrollContact',{label:'Alex'});
    await page.locator('[data-os^=windows]').first().click();
    if(process.env.PULSE_SCREENSHOT_DIR){
      const command=page.locator('#deployPage textarea:visible');
      await command.waitFor();
      await page.locator('#deployPage').screenshot({
        style:'#askPulse{visibility:hidden} #deployPage textarea{display:none!important}',
        path:require('path').join(process.env.PULSE_SCREENSHOT_DIR,'deploy-agent.png')
      });
    }
    const download=page.waitForEvent('download',{timeout:10000});
    await page.getByText('Download Windows installer (.exe)').click();
    const file=await download;
    assert.equal(file.suggestedFilename(),'PulseRMM-Setup-x64.exe');
    assert.equal(require('fs').readFileSync(await file.path()).subarray(0,2).toString(),'MZ');
    await file.delete();
    console.log('Setup, persistence and Windows download passed');
    const sample={
      device_id:'demo',hostname:'Demo laptop',os:'windows',status:'online',
      cpu_percent:23,ram_percent:55,disk_percent:39,uptime:5400,
      processes:[{name:'Demo process',pid:10}],services:[],network:[],
      assets:{collected_at:new Date().toISOString(),software:{status:'ok',items:[
        {name:'Editor',value:'1.0'},{name:'Browser',value:'2.0'}
      ]}}
    };
    await page.route('**/api/devices/demo**',r=>r.fulfill({json:r.request().url().includes('/logs')?[]:{
      device:sample,history:[{...sample,recorded_at:new Date().toISOString()}],jobs:[]
    }}));
    let profile={device_id:'demo',disk:'',optical:'',revision:0,kids_since:0};
    await page.route('**/api/v1/device-policy?*',r=>{
      if(r.request().method()==='PUT'){
        const change=r.request().postDataJSON();
        profile={...profile,...change,revision:profile.revision+1,kids_since:change.kids?1700000000:0};
      }
      return r.fulfill({json:profile});
    });
    await page.evaluate(()=>openDevice('demo'));
    await page.click('.deviceTabs [data-view=mdm]');
    await page.selectOption('#diskPolicy','block');
    await page.selectOption('#discPolicy','block');
    await page.click('#savePolicy');
    if(process.env.PULSE_SCREENSHOT_DIR)await page.locator('#view-mdm').screenshot({style:'#askPulse{visibility:hidden}',path:require('path').join(process.env.PULSE_SCREENSHOT_DIR,'device-policy.png')});
    const policyDownload=page.waitForEvent('download');
    await page.getByText('Export MDM settings (.csv)').click();
    const policy=await policyDownload;
    assert.ok(policy.suggestedFilename().includes('demo-media-policy.csv'));
    const csv=require('fs').readFileSync(await policy.path(),'utf8');
    assert.equal(csv.trim().split('\n').length,7);
    assert.ok(csv.includes('Storage/RemovableDiskDenyWriteAccess,Integer,1'));
    await policy.delete();
    await page.check('#kidsMode');
    assert.equal(await page.isDisabled('#savePolicy'),true);
    await page.check('#familyConsent');
    await page.click('#savePolicy');
    await page.waitForSelector('#openFamily:visible');
    await page.route('**/api/v1/patches?*',route=>route.fulfill({json:{jobs:[],blocked:'Administrator required'}}));
    await page.route('**/api/v1/assistant',route=>route.fulfill({json:[]}));
    await page.locator('.deviceTabs [data-view=updates]').click();
    await page.getByText('Administrator required',{exact:true}).waitFor();
    assert.equal(await page.getByText('Review update now',{exact:true}).isDisabled(),true);
    await page.click('#askPulse');
    await page.click('#reviewLinks button:last-child');
    await page.click('text=Request install or uninstall');
    await page.click('#changeReview button[type=button]');
    for(const width of [1440,390]){
      await page.setViewportSize({width,height:900});
      for(const name of ['overview','performance','inventory','network','security','activity','mdm','access']){
        await page.locator('.deviceTabs [data-view='+name+']').click();
        assert.equal(await page.locator('#view-'+name).isVisible(),true);
        assert.equal(await page.locator('.deviceView:visible').count(),1);
        assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),name+' overflow');
        if(name==='overview'){
          assert.deepEqual(await page.locator('.metric .usageMeter span').evaluateAll(items=>items.map(el=>el.style.width)),['23%','55%','39%']);
        }
      }
    }
    await page.locator('.deviceTabs [data-view=overview]').click();
    await page.locator('#deviceInsights [data-asset=software]').click();
    await page.fill('#assetFilter','editor');
    await page.evaluate(()=>refreshDetail());
    assert.equal(await page.locator('#assetContent .assetRow').count(),1);
    assert.equal(await page.locator('#assetContent b').textContent(),'Editor');
    console.log('Device navigation, meters, mobile layout and inventory filtering passed');
  }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
