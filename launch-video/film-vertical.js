// Vertical 9:16 cut of the launch film. Same clock and score as film.js. Everything is a pure function of time in seconds.
const W=1080,H=1920,FPS=60,DUR=33;
const cv=document.getElementById('c'),main=cv.getContext('2d');
const buf=new OffscreenCanvas(W,H);let g=buf.getContext('2d');
const C={navy:'#0A1426',panel:'#060D1A',card:'#1F2734',line:'#33415A',ink:'#E8ECF1',soft:'#C9D1DC',mute:'#8896AA',sig:'#4D9BFF',amber:'#F2B233'};
const clamp=(x,a=0,b=1)=>Math.min(b,Math.max(a,x)),lerp=(a,b,p)=>a+(b-a)*p;
const P=(t,a,b)=>clamp((t-a)/(b-a));
const out=x=>1-Math.pow(1-x,4),inn=x=>x*x*x,io=x=>x<.5?8*x**4:1-Math.pow(-2*x+2,4)/2;
const font=(w,s,f)=>`${w} ${s}px ${f}`;
const rnd=i=>{const x=Math.sin(i*127.1+11.7)*43758.5453;return x-Math.floor(x)};
const mix=(A,B,p)=>A.map((v,i)=>lerp(v,B[i],p));
let logo;

function A(a,fn){if(a<=.002)return;g.save();g.globalAlpha*=a;fn();g.restore()}
function rr(x,y,w,h,r){g.beginPath();g.roundRect(x,y,w,h,Math.min(r,w/2,h/2))}
function txt(s,x,y,f,c,al='left',ls=0){g.font=f;g.letterSpacing=(ls||.01)+'px';/* nonzero spacing keeps != unligated */g.fillStyle=c;g.textAlign=al;g.textBaseline='alphabetic';g.fillText(s,x,y);g.letterSpacing='0px'}
function check(x,y,s,p,c){if(p<=0)return;g.save();g.strokeStyle=c;g.lineWidth=s*.2;g.lineCap='round';g.lineJoin='round';
  const a=[x-s*.45,y],b=[x-s*.1,y+s*.35],d=[x+s*.5,y-s*.4],q=clamp(p*2.6),r=clamp((p-.385)*1.63);
  g.beginPath();g.moveTo(...a);g.lineTo(lerp(a[0],b[0],q),lerp(a[1],b[1],q));if(r>0)g.lineTo(lerp(b[0],d[0],r),lerp(b[1],d[1],r));g.stroke();g.restore()}


// Centred headline over one or more lines, revealed word by word, leaving upward.
// Phone app controls cover roughly the top 220 px and bottom 380 px: keep reads between.
function head(t,lines,y,size,a,b,{hi=[],w=600}={}){
  if(t<a||t>b+.35)return;const f=font(w,size,'Archivo'),ls=-size*.022;let k=0;
  lines.forEach((s,j)=>{const Y=y+j*size*1.1;g.font=f;g.letterSpacing=ls+'px';const x0=W/2-g.measureText(s).width/2;let pre='';
    g.save();g.beginPath();g.rect(0,Y-size*.85,W,size*1.1);g.clip();
    s.split(' ').forEach(q=>{const i=k++;g.font=f;g.letterSpacing=ls+'px';const x=x0+g.measureText(pre).width;pre+=q+' ';
      const e=out(P(t,a+i*.055,a+i*.055+.42)),l=inn(P(t,b+i*.018,b+i*.018+.2));
      txt(q,x,Y+(1-e)*size*1.2-l*size*1.2,f,hi.includes(i)?C.sig:hi.includes(-i)&&i?C.amber:C.ink,'left',ls)});
    g.restore()});
}
const grid=new OffscreenCanvas(W,H);{const d=grid.getContext('2d');d.fillStyle=C.navy;d.fillRect(0,0,W,H);d.fillStyle='#18243A';for(let y=20;y<H;y+=40)for(let x=20;x<W;x+=40){d.beginPath();d.arc(x,y,1.5,0,7);d.fill()}}


// ---- the code collapses into a list of five steps, which then folds into the progress rail
const SW=178.4,SX=i=>70+i*(SW+12),RY=1470,NAMES=['Discover','Assess readiness','Implement','Inspect','Ship'],ST=[8,10.5,13,15.5,19.5],EN=[10.5,13,15.5,19.5,21];
const LX=190,LY=i=>980+i*100;
function rail(t){
  if(t<5.6||t>22.4)return;const m=io(P(t,7.6,8.25)),gone=1-P(t,21.95,22.25);
  A(gone,()=>{for(let i=0;i<5;i++){const born=out(P(t,5.95+i*.09,6.3+i*.09));if(!born)continue;const x=lerp(LX,SX(i),m),y=lerp(LY(i),RY,m);
    A(born,()=>{g.fillStyle='#2A3A55';rr(x,y,SW,12,6);g.fill()});
    const p=clamp((t-ST[i])/(EN[i]-ST[i]));if(p>0){g.save();rr(x,y,SW,12,6);g.clip();g.fillStyle=C.sig;g.fillRect(x,y,SW*p,12);g.restore()}
    const la=out(P(t,6.3+i*.12,6.6+i*.12));A(la*(1-P(t,7.55,7.75)),()=>txt(NAMES[i],LX+SW+44+(1-la)*24,LY(i)+24,font(500,54,'Inter'),C.ink,'left',-1));
    const nx=ST[i+1]||99,on=P(t,ST[i]+.12,ST[i]+.3)*(1-P(t,nx-.08,nx+.05));
    A(on,()=>{g.font=font(600,38,'JBM');const w=g.measureText(NAMES[i]).width;txt(NAMES[i],Math.min(SX(i),1010-w),RY+66,font(600,38,'JBM'),C.sig,'left',-.5)});
  }
  const fl=P(t,21,21.08)*(1-P(t,21.08,21.6));A(fl*.8,()=>{g.fillStyle='#fff';for(let i=0;i<5;i++){rr(SX(i),RY,SW,12,6);g.fill()}})});
}
// ---- opening flood, two columns of real source
const SHORT=FLOOD.map(s=>s.replace(/^ +/,m=>m.slice(0,2)).replace(/ {3,}/g,'  ')).filter(s=>s.length<=29);
const ROWS=[];{let k=0;for(let r=0;r<48;r++)for(let c=0;c<2;c++){const y=40+r*40;if(y>765&&y<1165)continue;ROWS.push({x:30+c*530,y,s:'+ '+SHORT[k++%SHORT.length],o:rnd(k+3)})}
  [...ROWS].sort((a,b)=>a.o-b.o).forEach((r,i,a)=>{r.t=.05+2.6*Math.pow(i/a.length,.72);r.seg=i%5;r.j=rnd(i*3.3)})}
function flood(t){
  if(t>6.6)return;const f=font(400,27,'JBM'),cw=16.2,dim=lerp(1,.34,P(t,3,3.12));
  for(const r of ROWS){if(t<r.t)continue;const n=Math.floor((t-r.t)*80)+2,e=io(P(t,5.35+r.j*.3,5.95+r.j*.3));
    if(e<=0)A(dim*.62,()=>{txt(r.s.slice(0,n),r.x,r.y,f,'#6FA9F5');if(t<3&&n<r.s.length){g.fillStyle=C.ink;g.fillRect(r.x+n*cw,r.y-22,14,27)}});
    else if(e<1){const w=lerp(r.s.length*cw,SW,e);A(lerp(.3,1,e),()=>{g.fillStyle=e>.6?'#3568AB':'#2F5E9C';rr(lerp(r.x,LX,e),lerp(r.y-14,LY(r.seg),e),w,lerp(14,12,e),6);g.fill()});
      A(dim*.62*(1-P(e,0,.12)),()=>txt(r.s,r.x,r.y,f,'#6FA9F5'))}}
}
// ---- step 1
const NH=100,NODES=[['session',380,900,320],['login',80,700,270],['store',730,700,270],['api',405,1140,270],['billing',70,1030,250],['email',760,1030,250],['search',420,570,240],['audit',90,1270,230]];
const LIT=[1,2,3],QR=i=>[70,570+i*280,940,250];
function discover(t){
  if(t<8||t>11.4)return;const m=io(P(t,10.42,10.95)),gone=1-P(t,10.4,10.6),c=i=>[NODES[i][1]+NODES[i][3]/2,NODES[i][2]+NH/2];
  A(gone,()=>{[[0,1],[0,2],[0,3],[1,4],[2,5],[2,6],[3,7]].forEach(([a,b],k)=>{const lit=a===0,p=lit?out(P(t,8.75+k*.25,9.15+k*.25)):1,A0=c(a),B=c(b);
    A(P(t,8.15,8.4)*(lit?1:.45)*(lit?1:1-.4*P(t,9.5,9.8)),()=>{g.strokeStyle='#33415A';g.lineWidth=4;g.beginPath();g.moveTo(...A0);g.lineTo(...B);g.stroke()});
    if(lit&&p>0){g.strokeStyle=C.sig;g.lineWidth=6;g.beginPath();g.moveTo(...A0);g.lineTo(lerp(A0[0],B[0],p),lerp(A0[1],B[1],p));g.stroke()}})});
  NODES.forEach((n,i)=>{const e=out(P(t,8.05+i*.04,8.4+i*.04));if(!e)return;const li=LIT.indexOf(i),lit=i===0?P(t,8.4,8.5):li>=0?P(t,9.02+li*.25,9.12+li*.25):0;
    let R=[n[1],n[2]+(1-e)*30,n[3],NH];if(li>=0)R=mix(R,QR(li),m);else if(gone<=0)return;if(li>=0&&m>=1)return;
    A(e*(li>=0?1:gone)*(li>=0||i===0?1:1-.6*P(t,9.5,9.9)),()=>{rr(...R,18);g.fillStyle=i===0&&lit?C.sig:C.panel;g.fill();g.strokeStyle=lit?C.sig:C.line;g.lineWidth=4;g.stroke();
      A(li>=0?1-P(m,0,.25):1,()=>txt(n[0],R[0]+R[2]/2,R[1]+64,font(i===0?600:400,42,'JBM'),i===0&&lit?C.navy:C.ink,'center'))})});
}
// ---- step 2: answers land under their questions
const QS=[['When does a session expire?','30 min idle'],['Who owns that rule?','session store'],['What stays out of scope?','billing, email']],QT=[11.5,12,12.5];
const CP=[70,590,940,600],CARD=[90,610,900,700],BTN=[140,1120,800,140],TERM=[50,560,980,870];
function ready(t){
  if(t<10.95||t>13.6)return;const m=io(P(t,12.95,13.4));if(m>=1)return;
  QS.forEach((q,i)=>{const R=mix(QR(i),CP,m),a=P(t,10.95+i*.07,11.2+i*.07)*(1-P(m,0,.25)),s=P(t,QT[i],QT[i]+.3),e=out(s);
    rr(...R,20);g.fillStyle=C.panel;g.fill();g.strokeStyle=s>0?C.sig:C.line;g.lineWidth=4;g.stroke();
    A(a,()=>{txt(q[0],R[0]+50,R[1]+96,font(500,55,'Inter'),C.ink,'left',-1.2);g.save();g.beginPath();g.rect(R[0]+20,R[1]+124,R[2]-40,96);g.clip();
      txt('?',R[0]+50,R[1]+196-e*110,font(600,68,'Archivo'),C.amber);txt(q[1],R[0]+50,R[1]+190+(1-e)*110,font(600,48,'JBM'),C.sig);g.restore()})});
}
// ---- steps 3 and 4: panel stays put, the verdict arrives beneath it
const CODE=['func (s *Sessions) Refresh(id string) error {','  sess, err := s.store.Get(id)','  if err != nil {','    return err','  }','  sess.ExpiresAt = now().Add(ttl)','  return s.store.Save(sess)','}'],FIX=['  if sess.Expired() {','    return ErrExpired','  }'],LH=50;
function code(t){
  if(t<13.4||t>20.15)return;const z=io(P(t,19.45,19.95));if(z>=1)return;const R=mix(CP,CARD,z),fade=1-P(z,0,.25),so=inn(P(t,14.55,15.05)),F=font(400,31,'JBM');
  if(t<15.1)for(let i=0;i<8;i++){const a=P(t,13.5+i*.07,13.6+i*.07);A(a*.65*(1-so),()=>txt('+ '+SHORT[30+i].trim().slice(0,26),80+(i%2)*490,1275+(i>>1)*46+so*(50+90*rnd(i)),font(400,27,'JBM'),C.mute))}
  rr(...R,20);g.fillStyle=C.panel;g.fill();g.strokeStyle=C.sig;g.lineWidth=4;g.stroke();
  g.save();rr(...R,20);g.clip();A(fade,()=>{
    const open=io(P(t,17.2,17.45)),x=R[0]+46,y0=R[1]+72,bad=P(t,16.75,16.85)*(1-P(t,17.75,17.95));let n=Math.floor(P(t,13.5,14.55)*CODE.join('').length);
    CODE.forEach((l,i)=>{const y=y0+i*LH+(i>=5?open*3*LH:0);if(i===5)A(bad,()=>{g.fillStyle='rgba(242,178,51,.2)';g.fillRect(R[0],y-36,R[2],LH);g.fillStyle=C.amber;g.fillRect(R[0],y-36,10,LH)});
      txt(l.slice(0,Math.max(0,n)),x,y,F,i===5&&bad>.5?C.amber:C.ink);n-=l.length});
    let k=Math.floor(P(t,17.4,17.85)*FIX.join('').length);
    FIX.forEach((l,i)=>{const y=y0+(5+i)*LH;A(P(t,17.35,17.45),()=>{g.fillStyle='rgba(77,155,255,.17)';g.fillRect(R[0],y-36,R[2],LH*P(t,17.35,17.5))});txt(l.slice(0,Math.max(0,k)),x,y,F,'#9CC7FF');k-=l.length});
    const y1=y0+5*LH+14,s1=P(t,16.05,16.75),s2=P(t,17.95,18.3),v=s2>0?lerp(R[1],R[1]+R[3],s2):lerp(R[1],y1,out(s1)),vis=s2>0?1-P(t,18.25,18.32):P(t,16,16.05)*(1-P(t,17.1,17.2));
    A(vis,()=>{const gr=g.createLinearGradient(0,v-150,0,v);gr.addColorStop(0,'rgba(77,155,255,0)');gr.addColorStop(1,'rgba(77,155,255,.28)');g.fillStyle=gr;const top=Math.max(R[1],v-150);g.fillRect(R[0],top,R[2],v-top);g.fillStyle=C.sig;g.fillRect(R[0],v-2,R[2],5)});
  });g.restore();
  A(fade*P(t,15.7,15.9),()=>{
    const s0=t<17.2?15.7:t<17.95?17.2:17.95,who=t<17.2?['Agent #2','independent review']:t<17.95?['Agent #1','correction']:['Agent #2','re-review'],sw=out(P(t,s0,s0+.22));
    A(sw,()=>{txt(who[0],74,556+(1-sw)*14,font(600,54,'Archivo'),C.ink,'left',-1);txt(who[1],1006,554+(1-sw)*14,font(400,36,'JBM'),who[0]==='Agent #1'?C.soft:C.sig,'right',-.5)});
    A(P(t,16.75,16.9)*(1-P(t,17.75,17.95)),()=>txt('Revives expired sessions',W/2,1345,font(600,56,'Inter'),C.amber,'center',-1.2));
    ['Meets the criteria','Breaks nothing new','Works as intended'].forEach((s,i)=>{const p=P(t,18.25+i*.25,18.5+i*.25);A(P(p,0,.3),()=>{check(270,1250+i*66,44,out(p),C.sig);txt(s,325+(1-out(p))*24,1267+i*66,font(500,52,'Inter'),C.ink,'left',-1)})});
  });
}
// ---- step 5
function ship(t){
  if(t<19.95||t>22.5)return;const m=io(P(t,21.95,22.4));if(m>=1)return;const R=mix(CARD,TERM,m),hit=t>=21,pr=P(t,20.94,21)*(1-P(t,21.04,21.2));
  rr(...R,20);g.fillStyle=C.panel;g.fill();g.strokeStyle=m>0?C.line:C.sig;g.lineWidth=4;g.stroke();
  A(out(P(t,19.95,20.2))*(1-P(m,0,.2)),()=>{
    ['Keep active users','signed in'].forEach((s,i)=>txt(s,140,730+i*78,font(600,72,'Archivo'),C.ink,'left',-1.5));
    [['Independent review: approved',910],['Scope: as agreed',990]].forEach(([s,y])=>{check(164,y,42,1,C.sig);txt(s,212,y+16,font(500,49,'Inter'),C.soft,'left',-1.1)});
    const s=1-pr*.035,cx=BTN[0]+BTN[2]/2,cy=BTN[1]+BTN[3]/2;g.save();g.translate(cx,cy);g.scale(s,s);g.translate(-cx,-cy);rr(...BTN,20);g.fillStyle=hit?C.ink:C.sig;g.fill();
    if(hit){check(cx-122,cy,52,out(P(t,21,21.25)),C.navy);txt('Merged',cx+30,cy+21,font(600,62,'Archivo'),C.navy,'center',-1)}else txt('Merge',cx,cy+21,font(600,62,'Archivo'),C.navy,'center',-1);g.restore();
    if(hit){const q=P(t,21,21.5),d=out(q)*50;A((1-q)*.8,()=>{g.strokeStyle=C.sig;g.lineWidth=5;rr(BTN[0]-d,BTN[1]-d,BTN[2]+2*d,BTN[3]+2*d,20+d);g.stroke()})}
    const c=io(P(t,20.2,20.85)),x=lerp(960,800,c),y=lerp(1440,1195,c)+pr*6;
    A(P(t,20.2,20.3),()=>{g.save();g.translate(x,y);g.scale(3.2,3.2);g.beginPath();[[0,0],[0,25],[6,19.5],[10,29],[14.5,27],[10.5,18],[18.5,18]].forEach((p,i)=>i?g.lineTo(...p):g.moveTo(...p));g.closePath();g.fillStyle='#fff';g.strokeStyle=C.navy;g.lineWidth=2;g.lineJoin='round';g.fill();g.stroke();g.restore()});
  });
}
// ---- setup: real commands, trimmed real output
const SK=['application-implementation-workflow','engineering-discovery-workflow','implementation-knowledge-workflow','implementation-readiness-workflow','independent-implementation-review','integration-pr-review','issue-authoring-workflow','project-spec-workflow','prompt-authoring-workflow'];
function term(t){
  if(t<22.4||t>26.3)return;const R=TERM;
  A(1-inn(P(t,25.72,26)),()=>{rr(...R,20);g.fillStyle=C.panel;g.fill();g.strokeStyle=C.line;g.lineWidth=4;g.stroke();
    A(P(t,22.4,22.55),()=>{g.fillStyle=C.line;g.fillRect(R[0],R[1]+76,R[2],3);[C.amber,'#4A5566','#4A5566'].forEach((c,i)=>{g.fillStyle=c;g.beginPath();g.arc(R[0]+48+i*34,R[1]+39,10,0,7);g.fill()});txt('your-project',R[0]+160,R[1]+50,font(400,31,'JBM'),C.mute)});
    const x=R[0]+42,cmd=(s,y,a,b)=>{if(t<a-.08)return;const n=Math.floor(P(t,a,b)*s.length),F=font(600,39,'JBM');txt('$',x,y,F,C.sig);txt(s.slice(0,n),x+46,y,F,C.ink);if(t<b+.1){g.fillStyle=C.sig;g.fillRect(x+48+n*23.4,y-32,18,40)}};
    cmd('npm install -g @buildergarage/garage',R[1]+148,22.5,23);cmd('garage init',R[1]+226,23.25,23.45);
    A(P(t,23.55,23.65),()=>txt('created .garage/config.yaml',x+46,R[1]+280,font(400,34,'JBM'),C.sig));cmd('garage skills install',R[1]+362,24,24.3);
    SK.forEach((s,i)=>{const a=24.42+i*.0625,y=R[1]+424+i*50,p=P(t,a,a+.18);A(p,()=>{check(x+60,y-11,28,out(p),C.sig);txt(s,x+94+(1-out(p))*16,y,font(400,34,'JBM'),C.soft,'left',-.6)})});
  });
}
// ---- close
function close(t){
  if(t<28.4)return;const w=1000,h=w/3,y=720,e=P(t,28.45,29),d=(1-e*e)*560,sh=t>=29?Math.exp(-(t-29)*14)*Math.sin((t-29)*85)*9:0;
  g.drawImage(logo,0,0,1086,724,W/2-w/2-d,y+sh,w/2,h);g.drawImage(logo,1086,0,1086,724,W/2+d,y+sh,w/2,h);
  const q=P(t,29,29.45);if(q>0&&q<1)A((1-q)*.9,()=>{g.strokeStyle='#fff';g.lineWidth=5;g.lineCap='round';for(let i=2;i<8;i++){const an=-Math.PI*(i+.5)/10,r=lerp(190,360,out(q)),l=46*(1-q),cx=W/2,cy=y+h*.55;g.beginPath();g.moveTo(cx+Math.cos(an)*r,cy+Math.sin(an)*r);g.lineTo(cx+Math.cos(an)*(r+l),cy+Math.sin(an)*(r+l));g.stroke()}});
  head(t,['buildergarage.app'],1190,106,29.5,99);
  A(P(t,30,30.35),()=>txt('Free and open source',W/2,1280,font(500,48,'Inter'),C.mute,'center',-.6));
}
function scene(t){
  g.globalAlpha=1;g.drawImage(grid,0,0);flood(t);
  head(t,['Agents write','code fast.'],930,164,-.2,2.8);
  head(t,['Did anyone','check it?'],930,164,3,5.1,{hi:[-2]});
  head(t,['Builder Garage','adds the','missing steps.'],560,132,5.7,7.5,{hi:[0,1]});
  rail(t);
  [[['Understand it','before you change it.'],8,10.2],[['Settle the','unknowns first.'],10.5,12.72],[['Build only what','was agreed.'],13,15.22],[['A second agent','checks the work.'],15.5,19.22],[['You decide','what ships.'],19.5,21.72],[['Set it up in','your project.'],22,25.65]].forEach(([l,a,b],i)=>head(t,l,330,100,a,b,i===4?{hi:[0]}:{}));
  discover(t);ready(t);code(t);ship(t);term(t);
  head(t,['Build with','AI agents.'],720,160,26,28.4,{w:700});head(t,['Keep the','engineering.'],1090,160,27,28.42,{w:700,hi:[0,1,2]});
  close(t);
}
function draw(f,samples=1){const T=f/FPS;if(samples>1&&((T>5.3&&T<6.35)||(T>28.4&&T<29.05)))samples=12; // half-frame shutter, averaged; still areas stay pixel-sharp
  for(let i=0;i<samples;i++){scene((f+(samples>1?(i/samples)*.5:0))/FPS);main.globalAlpha=1/(i+1);main.drawImage(buf,0,0)}main.globalAlpha=1}
window.film={fps:FPS,frames:DUR*FPS,draw,ready:(async()=>{await Promise.all(['600 20px Archivo','700 20px Archivo','500 20px Inter','600 20px Inter','400 20px JBM','600 20px JBM'].map(f=>document.fonts.load(f)));logo=await createImageBitmap(await (await fetch('logo.png')).blob())})()};
if(!location.search.includes('render'))film.ready.then(()=>{const a=new Audio('build/score.wav');let t0;const go=n=>{t0??=n;draw(Math.floor((n-t0)/1000*FPS)%film.frames);requestAnimationFrame(go)};requestAnimationFrame(go);cv.onclick=()=>{a.currentTime=0;a.play();t0=undefined}});
