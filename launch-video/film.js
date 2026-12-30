// Builder Garage launch film. Everything is a pure function of time in seconds.
const W=1920,H=1080,FPS=60,DUR=33;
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

// One centred headline, revealed word by word through a mask, leaving upward.
function head(t,s,y,size,a,b,{hi={},w=600}={}){
  if(t<a||t>b+.3)return;
  const f=font(w,size,'Archivo'),ls=-size*.022;g.font=f;g.letterSpacing=ls+'px';
  const ws=s.split(' '),tot=g.measureText(s).width,x0=W/2-tot/2;let pre='';
  g.save();g.beginPath();g.rect(0,y-size*.95,W,size*1.25);g.clip();
  ws.forEach((q,i)=>{g.font=f;g.letterSpacing=ls+'px';const x=x0+g.measureText(pre).width;pre+=q+' ';
    const e=out(P(t,a+i*.055,a+i*.055+.42)),l=inn(P(t,b+i*.018,b+i*.018+.2));
    txt(q,x,y+(1-e)*size*1.25-l*size*1.3,f,hi[i]||C.ink,'left',ls)});
  g.restore();
}

const grid=new OffscreenCanvas(W,H);{const d=grid.getContext('2d');d.fillStyle=C.navy;d.fillRect(0,0,W,H);d.fillStyle='#18243A';for(let y=20;y<H;y+=40)for(let x=20;x<W;x+=40){d.beginPath();d.arc(x,y,1.5,0,7);d.fill()}}

// ---- rail: five segments that the flood of code collapses into
const SX=i=>260+i*283.2,SW=267.2,NAMES=['Discover','Assess readiness','Implement','Inspect','Ship'],ST=[8,10.5,13,15.5,19.5],EN=[10.5,13,15.5,19.5,21];
const railY=t=>lerp(660,940,io(P(t,7.6,8.25)));
function rail(t){
  if(t<5.6||t>22.4)return;const y=railY(t),gone=1-P(t,21.95,22.25);
  A(gone,()=>{for(let i=0;i<5;i++){
    const born=out(P(t,5.95+i*.09,6.3+i*.09));if(!born)continue;
    A(born,()=>{g.fillStyle='#2A3A55';rr(SX(i),y,SW,10,5);g.fill()});
    const p=clamp((t-ST[i])/(EN[i]-ST[i]));
    if(p>0){g.fillStyle=C.sig;g.save();rr(SX(i),y,SW,10,5);g.clip();g.fillRect(SX(i),y,SW*p,10);g.restore()}
    const on=t>=ST[i]&&t<(ST[i+1]||99);
    const la=P(t,6.5+i*.12,6.8+i*.12);
    A(la,()=>txt(NAMES[i],SX(i),y+50,font(on?600:400,27,'JBM'),on?C.ink:t>=ST[i]?C.sig:C.mute,'left',-.6));
  }
  const fl=P(t,21,21.08)*(1-P(t,21.08,21.6));A(fl*.8,()=>{g.fillStyle='#fff';for(let i=0;i<5;i++){rr(SX(i),y,SW,10,5);g.fill()}});
  });
}

// ---- opening flood
const ROWS=[];{let k=0;for(let r=0;r<36;r++)for(let c=0;c<3;c++){const y=36+r*30;if(Math.abs(y-528)<100)continue;ROWS.push({x:34+c*640,y,s:'+ '+FLOOD[k++%FLOOD.length],o:rnd(k+3)})}
  [...ROWS].sort((a,b)=>a.o-b.o).forEach((r,i,a)=>{r.t=.05+2.6*Math.pow(i/a.length,.72);r.seg=i%5;r.j=rnd(i*3.3)})}
function flood(t){
  if(t>6.6)return;const f=font(400,22,'JBM'),dim=lerp(1,.34,P(t,3,3.12));
  for(const r of ROWS){if(t<r.t)continue;const n=Math.floor((t-r.t)*110)+2,e=io(P(t,5.35+r.j*.3,5.95+r.j*.3));
    if(e<=0){A(dim*.62,()=>{txt(r.s.slice(0,n),r.x,r.y,f,'#6FA9F5');if(t<3&&n<r.s.length){g.fillStyle=C.ink;g.fillRect(r.x+n*13.2,r.y-18,11,22)}})}
    else if(e<1){const w0=r.s.length*13.2,y1=660,x=lerp(r.x,SX(r.seg),e),y=lerp(r.y-12,y1,e),w=lerp(w0,SW,e);
      A(lerp(.3,1,e),()=>{g.fillStyle=e>.6?'#3568AB':'#2F5E9C';rr(x,y,w,lerp(12,10,e),5);g.fill()});
      A(dim*.62*(1-P(e,0,.12)),()=>txt(r.s,r.x,r.y,f,'#6FA9F5'))}
  }
}

// ---- step 1: discover what the change touches
const NODES=[['session',820,525,280],['login',450,385,220],['store',1240,385,220],['api',850,745,220],['billing',300,640,220],['email',1400,640,220],['search',1090,300,190],['audit',560,770,190]];
const LIT=[1,2,3],QR=i=>[410,320+i*170,1100,140];
function discover(t){
  if(t<8||t>11.4)return;const m=io(P(t,10.42,10.95)),gone=1-P(t,10.4,10.6);
  const c=i=>[NODES[i][1]+NODES[i][3]/2,NODES[i][2]+38];
  A(gone,()=>{[[0,1],[0,2],[0,3],[1,4],[2,5],[2,6],[3,7]].forEach(([a,b],k)=>{const lit=a===0,p=lit?out(P(t,8.75+k*.25,9.15+k*.25)):1;const A0=c(a),B=c(b);
    A(P(t,8.15,8.4)*(lit?1:.45)*(lit?1:1-.4*P(t,9.5,9.8)),()=>{g.strokeStyle='#33415A';g.lineWidth=3;g.beginPath();g.moveTo(...A0);g.lineTo(...B);g.stroke()});
    if(lit&&p>0){g.strokeStyle=C.sig;g.lineWidth=5;g.beginPath();g.moveTo(...A0);g.lineTo(lerp(A0[0],B[0],p),lerp(A0[1],B[1],p));g.stroke()}})});
  NODES.forEach((n,i)=>{const e=out(P(t,8.05+i*.04,8.4+i*.04));if(!e)return;const li=LIT.indexOf(i),lit=i===0?P(t,8.4,8.5):li>=0?P(t,9.02+li*.25,9.12+li*.25):0;
    let R=[n[1],n[2]+(1-e)*30,n[3],76];if(li>=0)R=mix(R,QR(li),m);else if(m>0&&gone<=0)return;
    if(li>=0&&m>=1)return;
    A(e*(li>=0?1:gone)*(li>=0||i===0?1:1-.6*P(t,9.5,9.9)),()=>{rr(...R,14);g.fillStyle=i===0&&lit?C.sig:C.panel;g.fill();g.strokeStyle=lit?C.sig:C.line;g.lineWidth=3;g.stroke();
      A(li>=0?1-P(m,0,.25):1,()=>txt(n[0],R[0]+R[2]/2,R[1]+49,font(i===0?600:400,31,'JBM'),i===0&&lit?C.navy:C.ink,'center'))})});
}
// ---- step 2: settle the unknowns
const QS=[['When does a session expire?','30 min idle'],['Who owns that rule?','session store'],['What stays out of scope?','billing, email']],QT=[11.5,12,12.5];
const CP=[410,300,1100,560],CP2=[260,300,860,560];
function ready(t){
  if(t<10.95||t>13.6)return;const m=io(P(t,12.95,13.4));if(m>=1)return;
  QS.forEach((q,i)=>{const R=mix(QR(i),CP,m),a=P(t,10.95+i*.07,11.2+i*.07)*(1-P(m,0,.25)),s=P(t,QT[i],QT[i]+.3),e=out(s);
    rr(...R,16);g.fillStyle=C.panel;g.fill();g.strokeStyle=s>0?C.sig:C.line;g.lineWidth=3;g.stroke();
    A(a,()=>{txt(q[0],R[0]+44,R[1]+84,font(500,40,'Inter'),C.ink,'left',-.6);
      g.save();g.beginPath();g.rect(R[0]+R[2]-420,R[1]+20,400,100);g.clip();
      txt('?',R[0]+R[2]-44,R[1]+90-e*110,font(600,54,'Archivo'),C.amber,'right');
      txt(q[1],R[0]+R[2]-44,R[1]+84+(1-e)*110,font(600,33,'JBM'),C.sig,'right');g.restore()})});
}
// ---- steps 3 and 4: the same change is built, inspected, corrected
const CODE=['func (s *Sessions) Refresh(id string) error {','  sess, err := s.store.Get(id)','  if err != nil {','    return err','  }','  sess.ExpiresAt = now().Add(ttl)','  return s.store.Save(sess)','}'];
const FIX=['  if sess.Expired() {','    return ErrExpired','  }'];
const LH=42;
function code(t){
  if(t<13.4||t>20.15)return;const m=io(P(t,15.45,15.95)),z=io(P(t,19.45,19.95));if(z>=1)return;
  let R=mix(CP,CP2,m);R=mix(R,CARD,z);const fade=1-P(z,0,.25);
  const strayOut=inn(P(t,14.55,15.05));
  if(t<15.1)for(let i=0;i<22;i++){const left=i%2===0,y=330+Math.floor(i/2)*50,a=P(t,13.5+i*.03,13.6+i*.03);const s=FLOOD[40+i].trim().slice(0,left?25:27);
    A(a*.6*(1-strayOut),()=>txt('+ '+s,left?20:1530,y+strayOut*(60+90*rnd(i)),font(400,21,'JBM'),C.mute))}
  rr(...R,18);g.fillStyle=C.panel;g.fill();g.strokeStyle=C.sig;g.lineWidth=3;g.stroke();
  g.save();rr(...R,18);g.clip();
  A(fade,()=>{const open=io(P(t,17.2,17.45)),x=R[0]+44,y0=R[1]+80;let n=Math.floor(P(t,13.5,14.55)*CODE.join('').length);
    const bad=P(t,16.75,16.85)*(1-P(t,17.75,17.95));
    CODE.forEach((l,i)=>{const y=y0+i*LH+(i>=5?open*3*LH:0);
      if(i===5)A(bad,()=>{g.fillStyle='rgba(242,178,51,.2)';g.fillRect(R[0],y-31,R[2],LH);g.fillStyle=C.amber;g.fillRect(R[0],y-31,8,LH)});
      txt(l.slice(0,Math.max(0,n)),x,y,font(400,27,'JBM'),i===5&&bad>.5?C.amber:C.ink);n-=l.length});
    let k=Math.floor(P(t,17.4,17.85)*FIX.join('').length);
    FIX.forEach((l,i)=>{const y=y0+(5+i)*LH;A(P(t,17.35,17.45),()=>{g.fillStyle='rgba(77,155,255,.17)';g.fillRect(R[0],y-31,R[2],LH*P(t,17.35,17.5))});txt(l.slice(0,Math.max(0,k)),x,y,font(400,27,'JBM'),'#9CC7FF');k-=l.length});
    // scan: the first pass stops on the defect, the second goes through
    const y1=y0+5*LH+11,s1=P(t,16.05,16.75),s2=P(t,17.95,18.3),v=s2>0?lerp(R[1],R[1]+R[3],s2):lerp(R[1],y1,out(s1));
    const vis=s2>0?1-P(t,18.25,18.32):P(t,16,16.05)*(1-P(t,17.1,17.2));
    A(vis,()=>{const gr=g.createLinearGradient(0,v-130,0,v);gr.addColorStop(0,'rgba(77,155,255,0)');gr.addColorStop(1,'rgba(77,155,255,.28)');g.fillStyle=gr;g.fillRect(R[0],Math.max(R[1],v-130),R[2],Math.min(130,v-R[1]));g.fillStyle=C.sig;g.fillRect(R[0],v-2,R[2],4)});
  });g.restore();
  A(fade*P(t,15.9,16.1),()=>{
    const X=1180;
    const who=t<17.2?['Agent #2','independent review']:t<17.95?['Agent #1','correction']:['Agent #2','re-review'];
    const sw=out(P(t,t<17.2?15.9:t<17.95?17.2:17.95,(t<17.2?15.9:t<17.95?17.2:17.95)+.22));
    A(sw,()=>{txt(who[0],X,368+(1-sw)*18,font(600,50,'Archivo'),C.ink,'left',-1);txt(who[1],X,414+(1-sw)*18,font(400,29,'JBM'),who[0]==='Agent #1'?C.soft:C.sig,'left',-.5)});
    A(P(t,16.75,16.9)*(1-P(t,17.75,17.95)),()=>{g.strokeStyle=C.amber;g.lineWidth=3;g.beginPath();const yy=R[1]+80+5*LH-10+io(P(t,17.2,17.45))*3*LH;g.moveTo(R[0]+R[2],yy);g.lineTo(X-24,yy);g.stroke();txt('Revives expired sessions',X,yy+11,font(600,34,'Inter'),C.amber,'left',-.7)});
    ['Meets the criteria','Breaks nothing new','Works as intended'].forEach((s,i)=>{const p=P(t,18.25+i*.25,18.5+i*.25);A(P(p,0,.3),()=>{check(X+20,520+i*90,40,out(p),C.sig);txt(s,X+66+(1-out(p))*24,534+i*90,font(500,40,'Inter'),C.ink,'left',-.8)})});
  });
}
// ---- step 5: a person decides
const CARD=[610,320,700,480],BTN=[654,650,612,106];
function ship(t){
  if(t<19.95||t>22.5)return;const m=io(P(t,21.95,22.4));if(m>=1)return;const R=mix(CARD,TERM,m),hit=t>=21,pr=P(t,20.94,21)*(1-P(t,21.04,21.2));
  rr(...R,18);g.fillStyle=C.panel;g.fill();g.strokeStyle=m>0?C.line:C.sig;g.lineWidth=3;g.stroke();
  A(out(P(t,19.95,20.2))*(1-P(m,0,.2)),()=>{
    txt('Keep active users signed in',654,408,font(600,43,'Archivo'),C.ink,'left',-.9);
    check(674,492,32,1,C.sig);txt('Independent review: approved',712,503,font(500,33,'Inter'),C.soft,'left',-.6);
    check(674,558,32,1,C.sig);txt('Scope: as agreed',712,569,font(500,33,'Inter'),C.soft,'left',-.6);
    const s=1-pr*.035,cx=BTN[0]+BTN[2]/2,cy=BTN[1]+BTN[3]/2;g.save();g.translate(cx,cy);g.scale(s,s);g.translate(-cx,-cy);
    rr(...BTN,14);g.fillStyle=hit?C.ink:C.sig;g.fill();
    if(hit){check(cx-88,cy,38,out(P(t,21,21.25)),C.navy);txt('Merged',cx+22,cy+15,font(600,43,'Archivo'),C.navy,'center',-.8)}else txt('Merge',cx,cy+15,font(600,43,'Archivo'),C.navy,'center',-.8);g.restore();
    if(hit){const q=P(t,21,21.5);A((1-q)*.8,()=>{g.strokeStyle=C.sig;g.lineWidth=4;const d=out(q)*46;rr(BTN[0]-d,BTN[1]-d,BTN[2]+2*d,BTN[3]+2*d,14+d);g.stroke()})}
    const c=io(P(t,20.2,20.85)),x=lerp(1560,1130,c),y=lerp(900,706,c)+pr*5;
    A(P(t,20.2,20.3),()=>{g.save();g.translate(x,y);g.scale(2.3,2.3);g.beginPath();[[0,0],[0,25],[6,19.5],[10,29],[14.5,27],[10.5,18],[18.5,18]].forEach((p,i)=>i?g.lineTo(...p):g.moveTo(...p));g.closePath();g.fillStyle='#fff';g.strokeStyle=C.navy;g.lineWidth=2;g.lineJoin='round';g.fill();g.stroke();g.restore()});
  });
}
// ---- setup: real commands and trimmed real output
const TERM=[210,290,1500,640];
const SK=['application-implementation-workflow','engineering-discovery-workflow','implementation-knowledge-workflow','implementation-readiness-workflow','independent-implementation-review','integration-pr-review','issue-authoring-workflow','project-spec-workflow','prompt-authoring-workflow'];
function term(t){
  if(t<22.4||t>26.3)return;const o=inn(P(t,25.72,26)),R=TERM;
  A(1-o,()=>{rr(...R,18);g.fillStyle=C.panel;g.fill();g.strokeStyle=C.line;g.lineWidth=3;g.stroke();
    A(P(t,22.4,22.55),()=>{g.fillStyle=C.line;g.fillRect(R[0],R[1]+66,R[2],2);[C.amber,'#4A5566','#4A5566'].forEach((c,i)=>{g.fillStyle=c;g.beginPath();g.arc(R[0]+42+i*28,R[1]+34,8,0,7);g.fill()});txt('your-project',R[0]+140,R[1]+43,font(400,25,'JBM'),C.mute)});
    const x=R[0]+44,cmd=(s,y,a,b)=>{if(t<a-.08)return;const n=Math.floor(P(t,a,b)*s.length);txt('$',x,y,font(600,33,'JBM'),C.sig);txt(s.slice(0,n),x+40,y,font(600,33,'JBM'),C.ink);if(t<b+.1){g.fillStyle=C.sig;g.fillRect(x+42+n*19.8,y-27,16,34)}};
    cmd('npm install -g @buildergarage/garage',R[1]+130,22.5,23);
    cmd('garage init',R[1]+196,23.25,23.45);A(P(t,23.55,23.65),()=>txt('created .garage/config.yaml',x+40,R[1]+244,font(400,28,'JBM'),C.sig));
    cmd('garage skills install',R[1]+314,24,24.3);
    SK.forEach((s,i)=>{const a=24.42+i*.0625,c=i<5?0:1,y=R[1]+370+(i%5)*50,xx=x+40+c*700;const p=P(t,a,a+.18);A(p,()=>{check(xx+12,y-9,24,out(p),C.sig);txt(s,xx+42+(1-out(p))*16,y,font(400,27,'JBM'),C.soft,'left',-.6)})});
  });
}
// ---- close: two halves of the tool lock together
function close(t){
  if(t<28.4)return;const w=1240,h=w/3,y=250,e=P(t,28.45,29),k=e*e,d=(1-k)*980,sh=t>=29?Math.exp(-(t-29)*14)*Math.sin((t-29)*85)*9:0;
  const x=W/2-w/2;
  g.drawImage(logo,0,0,1086,724,x-d,y+sh,w/2,h);g.drawImage(logo,1086,0,1086,724,W/2+d,y+sh,w/2,h);
  const q=P(t,29,29.45);if(q>0&&q<1)A((1-q)*.9,()=>{g.strokeStyle='#fff';g.lineWidth=4;g.lineCap='round';for(let i=2;i<8;i++){const an=-Math.PI*(i+.5)/10,r=lerp(190,360,out(q)),l=46*(1-q);const cx=W/2,cy=y+h*.55;g.beginPath();g.moveTo(cx+Math.cos(an)*r,cy+Math.sin(an)*r);g.lineTo(cx+Math.cos(an)*(r+l),cy+Math.sin(an)*(r+l));g.stroke()}});
  head(t,'buildergarage.app',800,84,29.5,99);
  A(P(t,30,30.35),()=>txt('Free and open source',W/2,880,font(500,36,'Inter'),C.mute,'center',-.4));
}

function scene(t){
  g.globalAlpha=1;g.drawImage(grid,0,0);
  flood(t);
  head(t,'Agents write code fast.',562,108,-.2,2.85);
  head(t,'Did anyone check it?',562,108,3,5.15,{hi:{2:C.amber}});
  head(t,'Builder Garage adds the missing steps.',540,88,5.7,7.6,{hi:{0:C.sig,1:C.sig}});
  rail(t);
  const S=[['Understand it before you change it.',8,10.25],['Settle the unknowns first.',10.5,12.75],['Build only what was agreed.',13,15.25],['A second agent checks the work.',15.5,19.25],['You decide what ships.',19.5,21.75],['Set it up in your project.',22,25.65]];
  S.forEach(([s,a,b])=>head(t,s,205,80,a,b,s[0]==='Y'?{hi:{0:C.sig}}:{}));
  discover(t);ready(t);code(t);ship(t);term(t);
  head(t,'Build with AI agents.',510,122,26,28.42,{w:700});
  head(t,'Keep the engineering.',650,122,27,28.45,{w:700,hi:{0:C.sig,1:C.sig,2:C.sig}});
  close(t);
}
function draw(f,samples=1){const T=f/FPS;if(samples>1&&((T>5.3&&T<6.35)||(T>28.4&&T<29.05)))samples=12; // half-frame shutter, averaged; still areas stay pixel-sharp
  for(let i=0;i<samples;i++){scene((f+(samples>1?(i/samples)*.5:0))/FPS);main.globalAlpha=1/(i+1);main.drawImage(buf,0,0)}main.globalAlpha=1}
window.film={fps:FPS,frames:DUR*FPS,draw,ready:(async()=>{await Promise.all(['600 20px Archivo','700 20px Archivo','500 20px Inter','600 20px Inter','400 20px JBM','600 20px JBM'].map(f=>document.fonts.load(f)));logo=await createImageBitmap(await (await fetch('logo.png')).blob())})()};
if(!location.search.includes('render'))film.ready.then(()=>{const a=new Audio('build/score.wav');let t0;const go=n=>{t0??=n;draw(Math.floor((n-t0)/1000*FPS)%film.frames);requestAnimationFrame(go)};requestAnimationFrame(go);cv.onclick=()=>{a.currentTime=0;a.play();t0=undefined}});
