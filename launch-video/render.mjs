// CUT=landscape|vertical|short|short-vertical|first|first-vertical node render.mjs -> build/<prefix>picture.mp4 (2 workers)
// node render.mjs 1.5 9 ...  -> build/still-<t>.jpg
import {chromium} from 'playwright-core';import http from 'node:http';import fs from 'node:fs';import {spawn,execFileSync} from 'node:child_process';import path from 'node:path';import {fileURLToPath} from 'node:url';
const root=path.dirname(fileURLToPath(import.meta.url));process.chdir(root);const CUT={landscape:{page:'garage.html?',pre:'f-',sec:71.5},vertical:{page:'garage.html?vertical&',pre:'fv-',sec:71.5},short:{page:'garage.html?short&',pre:'g-',sec:39},'short-vertical':{page:'garage.html?short&vertical&',pre:'gv-',sec:39},first:{page:'index.html?',pre:'',sec:33},'first-vertical':{page:'vertical.html?',pre:'v-',sec:33}}[process.env.CUT||'landscape'];fs.mkdirSync('build',{recursive:true});
const types={'.html':'text/html','.js':'text/javascript','.png':'image/png','.woff2':'font/woff2'};
const srv=http.createServer((q,s)=>{const p=path.join(root,path.normalize(new URL(q.url,'http://x').pathname));if(!p.startsWith(root+path.sep)||!fs.existsSync(p)){s.writeHead(404);return s.end()}s.writeHead(200,{'content-type':types[path.extname(p)]||'application/octet-stream'});fs.createReadStream(p).pipe(s)}).listen(0,'127.0.0.1');
await new Promise(r=>srv.once('listening',r));
// Set CHROME to a Chromium or Chrome binary, or run: npx playwright-core install chromium-headless-shell
const br=await chromium.launch({executablePath:process.env.CHROME||undefined});
const open=async()=>{const p=await br.newPage({viewport:{width:960,height:540}});p.on('pageerror',e=>{console.error(e);process.exit(1)});await p.goto(`http://127.0.0.1:${srv.address().port}/${CUT.page}render`);await p.evaluate(()=>film.ready);return p};
const grab=(p,f,n,type,q)=>p.evaluate(async([f,n,type,q])=>{film.draw(f,n);const b=await new Promise(r=>document.getElementById('c').toBlob(r,type,q));return await new Promise(r=>{const d=new FileReader();d.onload=()=>r(d.result.split(',')[1]);d.readAsDataURL(b)})},[f,n,type,q]).then(s=>Buffer.from(s,'base64'));
const ts=process.argv.slice(2).map(Number);
if(ts.length){const p=await open();for(const t of ts)fs.writeFileSync(`build/${CUT.pre}still-${t.toFixed(2).padStart(5,'0')}.jpg`,await grab(p,Math.round(t*60),4,'image/jpeg',.9))}
else{const N=CUT.sec*60,K=2,t0=Date.now();await Promise.all([...Array(K).keys()].map(async k=>{const p=await open(),a=N*k/K,b=N*(k+1)/K;
  const ff=spawn('ffmpeg',['-y','-loglevel','error','-f','image2pipe','-framerate','60','-c:v','mjpeg','-i','-','-vf','scale=in_range=full:out_range=tv:in_color_matrix=bt601:out_color_matrix=bt709,format=yuv420p','-c:v','libx264','-preset','medium','-crf','15','-threads','3','-g','60','-colorspace','bt709','-color_primaries','bt709','-color_trc','bt709','-color_range','tv',`build/${CUT.pre}seg${k}.mp4`],{stdio:['pipe','inherit','inherit']});
  const done=new Promise((r,j)=>ff.on('close',c=>c?j(Error('ffmpeg '+c)):r()));
  for(let f=a;f<b;f++){const d=await grab(p,f,4,'image/jpeg',1);if(!ff.stdin.write(d))await new Promise(r=>ff.stdin.once('drain',r));if((f-a)%300===0)console.log(k,f-a,((Date.now()-t0)/1000|0)+'s')}
  ff.stdin.end();await done}));
  fs.writeFileSync(`build/${CUT.pre}list.txt`,[...Array(K).keys()].map(k=>`file ${CUT.pre}seg${k}.mp4`).join('\n'));
  execFileSync('ffmpeg',['-y','-loglevel','error','-f','concat','-i',`build/${CUT.pre}list.txt`,'-c','copy',`build/${CUT.pre}picture.mp4`])}
await br.close();srv.close();
