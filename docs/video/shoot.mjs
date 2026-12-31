// node shoot.mjs <port> <fps> <from> <to> <step> <offset> <outdir>
import {spawn} from 'child_process';import fs from 'fs'
const [port,fps,from,to,step,off,out]=process.argv.slice(2).map((v,i)=>i<6?Number(v):v);fs.mkdirSync(out,{recursive:true})
const prof=fs.mkdtempSync(process.env.VIDEO_DIR+'/prof-')
const c=spawn('google-chrome-stable',['--headless=new','--hide-scrollbars','--no-first-run','--force-device-scale-factor=1','--window-size=1920,1080',`--remote-debugging-port=${port}`,`--user-data-dir=${prof}`,'about:blank'],{stdio:'ignore'})
const w=ms=>new Promise(f=>setTimeout(f,ms));let l;for(let i=0;i<60&&!l;i++){await w(200);l=await fetch(`http://127.0.0.1:${port}/json`).then(r=>r.json()).catch(()=>0);if(l&&!l.find(x=>x.type==='page'))l=0}
const ws=new WebSocket(l.find(x=>x.type==='page').webSocketDebuggerUrl);await new Promise(f=>ws.onopen=f);let id=0;const P={};ws.onmessage=m=>{const d=JSON.parse(m.data);if(d.id){P[d.id](d);delete P[d.id]}else if(d.method==='Runtime.exceptionThrown')console.log('ERR',d.params.exceptionDetails.exception?.description??d.params.exceptionDetails.text)}
const S=(method,params={})=>new Promise(f=>{P[++id]=f;ws.send(JSON.stringify({id,method,params}))}),E=x=>S('Runtime.evaluate',{expression:x,awaitPromise:true,returnByValue:true}).then(r=>{if(r.result?.exceptionDetails)console.log('EVAL',r.result.exceptionDetails.exception?.description);return r.result?.result?.value})
await S('Runtime.enable');await S('Page.enable');await S('Emulation.setDeviceMetricsOverride',{width:1920,height:1080,deviceScaleFactor:1,mobile:false});await S('Page.navigate',{url:'http://127.0.0.1:8799/stage'});await w(1800);await E('ready()')
const t0=Date.now();let n=0
for(let i=Math.round(from*fps)+off;i<to*fps;i+=step){await E(`render(${i/fps})`);const r=await S('Page.captureScreenshot',{format:'jpeg',quality:96});fs.writeFileSync(`${out}/${String(i).padStart(5,'0')}.jpg`,Buffer.from(r.result.data,'base64'));n++}
console.log(port,n,'frames',Date.now()-t0,'ms');ws.close();c.on('exit',()=>fs.rmSync(prof,{recursive:true,force:true,maxRetries:5,retryDelay:200}));c.kill()
