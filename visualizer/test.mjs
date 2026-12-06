import assert from 'node:assert/strict';
import {mkdtemp,readFile,writeFile,mkdir,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {resolve,dirname,join} from 'node:path';
import {fileURLToPath} from 'node:url';
import {spawn,spawnSync} from 'node:child_process';
import {createServer} from 'node:net';
import {chromium} from 'playwright';

const here=dirname(fileURLToPath(import.meta.url)),root=resolve(here,'..'),output=join(here,'test-output');
const temporary=await mkdtemp(join(tmpdir(),'beaverkv-ui-')),cluster=join(temporary,'cluster');
const children=[],logs=[];let browser;
const run=(binary,args)=>{const result=spawnSync(join(root,'bin',binary),args,{encoding:'utf8',timeout:30000});assert.equal(result.status,0,result.stderr);return result.stdout;};
const waitExit=(child)=>child.exitCode!==null||child.signalCode!==null?Promise.resolve():new Promise(resolve=>child.once('exit',resolve));
async function kill(child){if(child.exitCode===null&&child.signalCode===null)child.kill('SIGKILL');await waitExit(child);}
try {
 await mkdir(output,{recursive:true});
 const paths=JSON.parse(run('beaverkv-operator',['init','-out',cluster,'-cluster-id','visualizer-test']));
 const reserved=[];for(let i=0;i<6;i++){const server=createServer();await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));reserved.push(server);}
 const configs=await Promise.all(paths.map(async path=>JSON.parse(await readFile(path,'utf8'))));
 const members=configs[0].members.map((member,i)=>({...member,client_address:`https://127.0.0.1:${reserved[i*2].address().port}`,address:`https://127.0.0.1:${reserved[i*2+1].address().port}`}));
 for(let i=0;i<3;i++){Object.assign(configs[i],{members,listen:`127.0.0.1:${reserved[i*2].address().port}`,peer_listen:`127.0.0.1:${reserved[i*2+1].address().port}`,snapshot_threshold:8});await writeFile(paths[i],JSON.stringify(configs[i]));}
 await Promise.all(reserved.map(server=>new Promise(resolve=>server.close(resolve))));
 for(const path of paths){const child=spawn(join(root,'bin/beaverkv-server'),['-config',path]);let log='';child.stdout.on('data',chunk=>log+=chunk);child.stderr.on('data',chunk=>log+=chunk);children.push(child);logs.push(()=>log);}
 browser=await chromium.launch({headless:true});const context=await browser.newContext({ignoreHTTPSErrors:true,viewport:{width:1280,height:960}});const page=await context.newPage();const errors=[];page.on('pageerror',error=>errors.push(error.message));
 const url=members[0].client_address;
 for(let attempt=0;attempt<60;attempt++){try{const response=await context.request.get(url+'/healthz');if(response.ok())break;}catch{}if(attempt===59)throw new Error('server did not start');await new Promise(resolve=>setTimeout(resolve,100));}
 const args=['-endpoints',members.map(m=>m.client_address).join(','),'-ca',join(cluster,'ca.crt'),'-token-file',join(cluster,'client.token'),'-timeout','15s'];
 for(let i=1;i<=12;i++)run('beaverkv-client',[...args,'-client-id','ui-seed','-request-id',String(i),'put','config/quality',i%2?'1080p':'720p']);
 await page.goto(url+'/ui/');assert.equal(await page.locator('h1').textContent(),'Cluster overview');
 await page.locator('#token').fill('incorrect-token');await page.locator('#connect').click();await page.waitForFunction(()=>document.getElementById('notice').textContent.includes('Authentication failed'));
 assert.equal(await page.locator('#connect-form').isVisible(),true);
 const token=(await readFile(join(cluster,'client.token'),'utf8')).trim();await page.locator('#token').fill(token);await page.locator('#connect').click();
 await page.waitForFunction(()=>document.querySelectorAll('#members tr').length===3&&document.getElementById('leader').textContent.includes('reports ready'));
 assert.equal(await page.locator('#token').inputValue(),'');assert.deepEqual(await page.evaluate(()=>[localStorage.length,sessionStorage.length]),[0,0]);
 await page.screenshot({path:join(output,'desktop.png'),fullPage:true});
 await page.setViewportSize({width:390,height:844});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false);await page.screenshot({path:join(output,'mobile.png'),fullPage:true});
 const downloadPromise=page.waitForEvent('download');await page.locator('#export').click();const download=await downloadPromise;assert.equal(download.suggestedFilename(),'beaverkv-status.json');
 await kill(children[2]);await page.locator('#refresh').click();await page.waitForFunction(()=>document.querySelector('#members tr:last-child').textContent.includes('Unreachable'));await page.screenshot({path:join(output,'peer-failure.png'),fullPage:true});
 await page.route('**/v1/cluster',route=>route.fulfill({status:503,contentType:'application/json',body:'{}'}));await page.locator('#refresh').click();await page.waitForFunction(()=>document.getElementById('sample-time').textContent.startsWith('Stale'));await page.locator('#auto-refresh').uncheck();assert.equal(await page.locator('#cluster').evaluate(node=>node.classList.contains('stale')),true);await page.screenshot({path:join(output,'stale.png'),fullPage:true});await page.unroute('**/v1/cluster');
 await page.route('**/v1/cluster',route=>route.fulfill({status:401,contentType:'application/json',body:'{}'}));await page.locator('#refresh').click();await page.waitForFunction(()=>document.getElementById('notice').textContent.includes('Authentication failed'));await page.locator('#auto-refresh').check();assert.equal(await page.locator('#connect-form').isVisible(),true);assert.equal(await page.locator('#cluster').evaluate(node=>node.classList.contains('stale')),true);await page.unroute('**/v1/cluster');
 await page.locator('#token').focus();await page.keyboard.type(token);await page.keyboard.press('Tab');assert.equal(await page.locator('#connect').evaluate(node=>node===document.activeElement),true);await page.keyboard.press('Enter');await page.waitForFunction(()=>document.body.classList.contains('connected')&&!document.getElementById('cluster').classList.contains('stale'));
 await page.locator('.table-wrap').focus();await page.keyboard.press('ArrowRight');await page.waitForFunction(()=>document.querySelector('.table-wrap').scrollLeft>0);
 await page.locator('#disconnect').click();assert.equal(await page.locator('#connect-form').isVisible(),true);assert.equal(await page.locator('#cluster').isVisible(),false);assert.equal(await page.locator('#export').isDisabled(),true);assert.deepEqual(errors,[]);
 await writeFile(join(output,'verification.json'),JSON.stringify({desktop:[1280,960],mobile:[390,844],authRecovery:true,authLossRecovery:true,keyboard:true,staleSurvivesPollingToggle:true,credentialsPersisted:false,peerFailure:true,staleState:true,download:true,pageErrors:errors},null,2));
 console.log('Visualizer verified against three real TLS processes: desktop/mobile, auth recovery, memory-only token, peer failure, stale data, download, disconnect.');
} catch(error){for(const log of logs)console.error(log());throw error;}
finally{if(browser)await browser.close();await Promise.all(children.map(kill));await rm(temporary,{recursive:true,force:true});}
