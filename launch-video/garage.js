// Builder Garage overview film: the whole garage, not one workflow.
// A pure function of time in seconds. ?vertical selects the 9:16 layout, ?short the 39 s edit.
const V=location.search.includes('vertical'),W=V?1080:1920,H=V?1920:1080,FPS=60,SHORT=location.search.includes('short'),DUR=SHORT?39:71.5;
const L=(land,vert)=>V?vert:land;
const cv=document.getElementById('c');cv.width=W;cv.height=H;const main=cv.getContext('2d');
const buf=new OffscreenCanvas(W,H);let g=buf.getContext('2d');
const C={navy:'#0A1426',panel:'#060D1A',card:'#1F2734',line:'#33415A',ink:'#E8ECF1',soft:'#C9D1DC',mute:'#8896AA',sig:'#4D9BFF',amber:'#F2B233'};
const clamp=(x,a=0,b=1)=>Math.min(b,Math.max(a,x)),lerp=(a,b,p)=>a+(b-a)*p;
const P=(t,a,b)=>clamp((t-a)/(b-a));
const out=x=>1-Math.pow(1-x,4),inn=x=>x*x*x,io=x=>x<.5?8*x**4:1-Math.pow(-2*x+2,4)/2;
const font=(w,s,f)=>`${w} ${s}px ${f}`;
const rnd=i=>{const x=Math.sin(i*127.1+11.7)*43758.5453;return x-Math.floor(x)};
const mix=(A,B,p)=>A.map((v,i)=>lerp(v,B[i],p));
let logo,shots={};

function A(a,fn){if(a<=.002)return;g.save();g.globalAlpha*=a;fn();g.restore()}
function rr(x,y,w,h,r){g.beginPath();g.roundRect(x,y,w,h,Math.min(r,w/2,h/2))}
function txt(s,x,y,f,c,al='left',ls=0){g.font=f;g.letterSpacing=(ls||.01)+'px';/* nonzero spacing keeps != unligated */g.fillStyle=c;g.textAlign=al;g.textBaseline='alphabetic';g.fillText(s,x,y);g.letterSpacing='0px'}
function check(x,y,s,p,c){if(p<=0)return;g.save();g.strokeStyle=c;g.lineWidth=s*.2;g.lineCap='round';g.lineJoin='round';
  const a=[x-s*.45,y],b=[x-s*.1,y+s*.35],d=[x+s*.5,y-s*.4],q=clamp(p*2.6),r=clamp((p-.385)*1.63);
  g.beginPath();g.moveTo(...a);g.lineTo(lerp(a[0],b[0],q),lerp(a[1],b[1],q));if(r>0)g.lineTo(lerp(b[0],d[0],r),lerp(b[1],d[1],r));g.stroke();g.restore()}

// '|' marks the line break used in the vertical cut.
function head(t,s0,y,size,a,b,{hi=[],w=600,brk=V}={}){const lines=brk?s0.split('|'):[s0.replaceAll('|',' ')];
  if(t<a||t>b+.35)return;const f=font(w,size,'Archivo'),ls=-size*.022;let k=0;
  lines.forEach((s,j)=>{const Y=y+j*size*1.1;g.font=f;g.letterSpacing=ls+'px';const x0=W/2-g.measureText(s).width/2;let pre='';
    g.save();g.beginPath();g.rect(0,Y-size*.85,W,size*1.1);g.clip();
    s.split(' ').forEach(q=>{const i=k++;g.font=f;g.letterSpacing=ls+'px';const x=x0+g.measureText(pre).width;pre+=q+' ';
      const e=out(P(t,a+i*.055,a+i*.055+.42)),l=inn(P(t,b+i*.018,b+i*.018+.2));
      txt(q,x,Y+(1-e)*size*1.2-l*size*1.2,f,hi.includes(i)?C.sig:hi.includes(-i)&&i?C.amber:C.ink,'left',ls)});
    g.restore()});
}
const grid=new OffscreenCanvas(W,H);{const d=grid.getContext('2d');d.fillStyle=C.navy;d.fillRect(0,0,W,H);d.fillStyle='#18243A';for(let y=20;y<H;y+=40)for(let x=20;x<W;x+=40){d.beginPath();d.arc(x,y,1.5,0,7);d.fill()}}


const F=(w,s)=>font(w,s,'Inter'),D=(w,s)=>font(w,s,'Archivo'),M=(w,s)=>font(w,s,'JBM');
function box(R,fill,stroke,r=16,lw=3){rr(...R,r);if(fill){g.fillStyle=fill;g.fill()}if(stroke){g.strokeStyle=stroke;g.lineWidth=lw;g.stroke()}}

// ---- the flood: everything agents produce, not only code
const WORK=[['plan','split checkout into two steps'],['code','func Refresh(id string) error'],['docs','how sessions expire'],['issue','login fails on slow networks'],['spec','what "active" means'],['code','return s.store.Save(sess)'],['review','looks good to me'],['prompt','fix the flaky test'],['code','if err != nil { return err }'],['test','expired session is refused'],['release','v2.4 notes, draft 3'],['issue','slow search on mobile'],['plan','move billing to a queue'],['code','type Session struct {'],['docs','setup guide, updated'],['prompt','explain this module'],['spec','who can approve refunds'],['code','for _, u := range users {'],['review','3 comments, 1 open'],['test','retry keeps the order'],['docs','why we chose Postgres'],['issue','dark mode contrast'],['release','hotfix for sign-in'],['plan','retire the old API'],['code','defer rows.Close()'],['spec','limits for free accounts'],['prompt','draft the migration']];
const NS=12,SH=H/NS,ROWS=[];{let k=0;const rh=L(30,41),cols=V?[34,560]:[36,680,1320],band=L([425,610],[765,1160]);
  for(let y=rh*1.2;y<H+rh;y+=rh)for(const x of cols){if(y>band[0]&&y<band[1])continue;const w=WORK[(k*7+3)%WORK.length];ROWS.push({x,y,k:w[0],s:w[1],o:rnd(++k+3)})}
  [...ROWS].sort((a,b)=>a.o-b.o).forEach((r,i,a)=>{r.t=.05+2.6*Math.pow(i/a.length,.72);r.j=rnd(i*3.3);r.slat=Math.min(NS-1,Math.floor(r.y/SH))})}
const KC={code:'#6FA9F5',spec:'#F2B233',issue:'#C9D1DC',docs:'#9CC7FF',plan:'#F2B233',review:'#C9D1DC',prompt:'#9CC7FF',test:'#6FA9F5',release:'#C9D1DC'};
function flood(t){if(t>6.25)return;const z=L(22,24),cw=z*.6,dim=lerp(1,.34,P(t,3,3.12));
  for(const r of ROWS){if(t<r.t)continue;const n=Math.floor((t-r.t)*95)+1,e=io(P(t,5.4+r.j*.25,5.9+r.j*.25)),full=r.s.length;
    A(dim*.75*(1-P(e,0,.15)),()=>{txt(r.k,r.x,r.y,M(600,z),KC[r.k]);A(.75,()=>txt(r.s.slice(0,V?22:n),r.x+cw*8,r.y,M(400,z),C.soft));if(t<3&&n<full){g.fillStyle=C.ink;g.fillRect(r.x+cw*(8+Math.min(n,V?22:99)),r.y-z*.8,cw*.8,z)}});
    if(e>0&&e<1)A(lerp(.25,1,e),()=>{const w=lerp(cw*(8+full),W,e);g.fillStyle='#17345F';g.fillRect(lerp(r.x,0,e),lerp(r.y-z*.6,r.slat*SH+2,e),w,lerp(z*.6,SH-4,e))});
  }}
// ---- the door those rows become. It rolls up on the garage.
function door(t){if(t<5.85||t>8.7)return;const up=io(P(t,7.75,8.6)),a=P(t,5.9,6.12);
  A(a,()=>{const dy=-up*(H+40);for(let i=0;i<NS;i++){const y=i*SH+dy;const gr=g.createLinearGradient(0,y,0,y+SH);gr.addColorStop(0,'#1C4175');gr.addColorStop(.5,'#17345F');gr.addColorStop(1,'#10264A');g.fillStyle=gr;g.fillRect(0,y,W,SH);g.fillStyle='#0A1830';g.fillRect(0,y+SH-5,W,5);g.fillStyle='rgba(255,255,255,.07)';g.fillRect(0,y,W,2)}
    g.fillStyle=C.amber;g.fillRect(0,H+dy-14,W,14);g.fillStyle='#C9D1DC';rr(W/2-70,H+dy-58,140,22,11);g.fill();
    g.save();g.translate(0,dy);head(t,'Builder|Garage',L(585,900),L(190,250),6.05,99,{w:700});g.restore()});
}

// ---- five bays. Everything later rolls out of its bay and back in.
const BAYS=['Workbench','Crew','Manuals','Inspection','Shipping'],SUB=['Skills for every stage','Clear roles','Guides for your stack','Independent review','Human approval'];
const SW=L(267.2,178.4),SX=i=>L(260+i*283.2,70+i*190.4),RY=L(940,1470),RH=L(10,12),BT=[10,14.5,18.5,21.5,25,28];
const TILE=i=>L([120+i*344,330,304,440],[70,520+i*186,940,164]);
function icon(i,x,y,s,c){g.save();g.translate(x,y);g.scale(s/100,s/100);g.strokeStyle=c;g.fillStyle=c;g.lineWidth=8;g.lineCap='round';g.lineJoin='round';g.beginPath();
  if(i===0){g.moveTo(-34,34);g.lineTo(8,-8);g.moveTo(40,-22);g.arc(20,-20,22,-.1,-1.5,false)}
  if(i===1){g.arc(-18,-16,15,0,7);g.moveTo(-44,34);g.arc(-18,34,26,Math.PI,0);g.moveTo(37,-10);g.arc(24,-10,13,0,7);g.moveTo(22,14);g.arc(24,34,22,-1.6,0)}
  if(i===2){g.roundRect(-38,-36,22,72,4);g.roundRect(-10,-36,22,72,4);g.moveTo(24,-30);g.lineTo(42,34)}
  if(i===3){g.arc(-8,-8,28,0,7);g.moveTo(13,13);g.lineTo(38,38)}
  if(i===4){g.roundRect(-36,-20,72,56,6);g.moveTo(-36,2);g.lineTo(36,2);g.moveTo(0,-20);g.lineTo(0,2)}
  g.stroke();g.restore()}
function bays(t){if(t<7.7||t>32)return;const m=io(P(t,9.55,10.05)),gone=1-P(t,31.6,31.85);
  A(gone,()=>{for(let i=0;i<5;i++){const T=TILE(i),R=mix(T,[SX(i),RY,SW,RH],m),on=P(t,BT[i],BT[i]+.2)*(1-P(t,BT[i+1]-.1,BT[i+1]+.1)),all=P(t,28+i*.08,28.2+i*.08),lit=Math.max(on,all);
    const l0=P(t,8.35+i*.12,8.5+i*.12);
    if(m<1){box(R,C.panel,l0>.5?C.sig:C.line,lerp(18,5,m));A(l0*(1-P(m,0,.2)),()=>{
      if(V){icon(i,T[0]+92,T[1]+82,92,C.sig);txt(BAYS[i],T[0]+180,T[1]+76,D(600,56),C.ink,'left',-1);txt(SUB[i],T[0]+180,T[1]+124,F(500,37),C.mute,'left',-.6)}
      else{icon(i,T[0]+T[2]/2,T[1]+150,150,C.sig);txt(BAYS[i],T[0]+T[2]/2,T[1]+318,D(600,48),C.ink,'center',-1);txt(SUB[i],T[0]+T[2]/2,T[1]+368,F(500,26),C.mute,'center',-.3)}})}
    else{box([SX(i),RY,SW,RH],'#2A3A55',null,5);if(lit)A(lit,()=>box([SX(i),RY,SW,RH],C.sig,null,5));
      if(!V)A(P(t,10.05,10.25),()=>txt(BAYS[i],SX(i),RY+50,M(lit>.5?600:400,27),lit>.5?C.ink:C.mute,'left',-.5));
      else A(on*(1-all),()=>{g.font=M(600,38);const w=g.measureText(BAYS[i]).width;txt(BAYS[i],Math.min(SX(i),1010-w),RY+66,M(600,38),C.sig,'left',-.5)})}
  }});
}
// A card that rolls out of bay i at time a and returns to it at time b.
function card(t,i,k,R,a,b,fn,{fill=C.panel,stroke=C.line,st=.04,r=16,noclip=false,org}={}){
  if(t<a+k*st||t>b+.3)return;const p=out(P(t,a+k*st,a+k*st+.42)),q=inn(P(t,b-.28,b+.02));if(q>=1)return;
  const B=org||[SX(i)+SW*.2,RY,SW*.6,RH],Z=q>0?mix(R,B,q):mix(B,R,p);
  A(Math.min(1,p*3)*(1-P(q,.7,1)),()=>{box(Z,fill,stroke,r);A(P(p,.6,.95)*(1-P(q,0,.2)),()=>{g.save();rr(...Z,r);if(!noclip)g.clip();g.translate(Z[0]-R[0],Z[1]-R[1]);fn();g.restore()})})}

// ---- Workbench: nine skills, idea to explanation. Shorthands are the real ones.
const SKILLS=[['Write the spec','spec-design'],['Frame the issue','author-issue'],['Shape the prompt','prompt-author'],['Investigate','eng-discovery'],['Check readiness','readiness-workflow'],['Implement','implement-workflow'],['Review','indep-review'],['Integrate','pr-review'],['Explain what was built','impl-knowledge']];
function workbench(t){SKILLS.forEach((s,i)=>{const R=L([260+(i%3)*474,290+Math.floor(i/3)*196,452,172],[70,545+i*99,940,86]),l=P(t,11.75+i*.2,11.87+i*.2);
  card(t,0,i,R,10.05,14.5,()=>{if(l>0)A(l,()=>box(R,i===8||i===0?'#12305C':'#0D2342',C.sig));
    if(V){txt(s[0],R[0]+36,R[1]+58,F(600,45),C.ink,'left',-1);txt(s[1],R[0]+R[2]-32,R[1]+56,M(400,31),l>.5?'#9CC7FF':C.mute,'right',-.4)}
    else{txt(s[0],R[0]+32,R[1]+78,F(600,38),C.ink,'left',-.8);txt(s[1],R[0]+32,R[1]+128,M(400,28),l>.5?'#9CC7FF':C.mute,'left',-.3)}})})}

// ---- Crew: evidence rises from technicians to the people who decide
const PEOPLE=['Workflow Owner','Change acceptor','Product-intent acceptor'],TECH=['discovery','readiness','planner','implementer','reviewer','knowledge'];
const PR=i=>L([260+i*474,300,452,150],[70,555+i*122,940,104]),TR=i=>L([260+i*237,650,215,130],[70+(i%2)*480,1080+Math.floor(i/2)*118,460,98]);
function crew(t){const pe=P(t,17.1,17.25),te=i=>P(t,15.7+i*.1,15.82+i*.1);
  const lv=P(t,16.35,16.6)*(1-P(t,18.15,18.3));
  if(!V)A(lv,()=>{for(let i=0;i<6;i++){const a=TR(i),x=a[0]+a[2]/2,to=PR(i>>1),X=to[0]+to[2]/2+(i%2?60:-60),y0=a[1],y1=to[1]+to[3],p=out(P(t,16.4+i*.06,16.95+i*.06));g.strokeStyle=C.sig;g.lineWidth=4;g.beginPath();g.moveTo(x,y0);g.bezierCurveTo(x,y0-90,X,y1+90,X,y1);g.setLineDash([400]);g.lineDashOffset=400*(1-p);g.stroke();g.setLineDash([])}});
  else A(lv,()=>{const p=out(P(t,16.4,17));[300,540,780].forEach(x=>{g.strokeStyle=C.sig;g.lineWidth=6;g.lineCap='round';g.beginPath();const y=lerp(1068,925,p);g.moveTo(x,1066);g.lineTo(x,y);g.moveTo(x-18,y+20);g.lineTo(x,y);g.lineTo(x+18,y+20);g.stroke()})});
  PEOPLE.forEach((s,i)=>{const R=PR(i);card(t,1,i,R,14.55,18.5,()=>{if(pe)A(pe,()=>box(R,C.ink,null));const c=pe>.5?C.navy:C.ink;const x=R[0]+L(54,76),y=R[1]+R[3]/2;g.fillStyle=pe>.5?'#0060C8':C.sig;g.beginPath();g.arc(x,y-12,14,0,7);g.fill();g.beginPath();g.arc(x,y+34,26,Math.PI,0);g.fill();
    txt(s,x+L(42,58),y+L(11,16),F(600,L(30,46)),c,'left',L(-.9,-1))})});
  TECH.forEach((s,i)=>{const R=TR(i),l=te(i);card(t,1,i+3,R,14.55,18.5,()=>{if(l)A(l,()=>box(R,'#0D2342',C.sig));txt(s,R[0]+R[2]/2,R[1]+R[3]/2+11,M(l>.5?600:400,L(28,38)),l>.5?'#9CC7FF':C.soft,'center',-.6)})});
}
// ---- Manuals: nine spines on a shelf
const MAN=['Go','Python','TypeScript','JavaScript','React','Next.js','C# / .NET','ASP.NET Core','FastAPI'],MC=['#4D9BFF','#E8ECF1','#0060C8','#F2B233','#1D4E8F','#C9D1DC','#4D9BFF','#0060C8','#E8ECF1'],MI=['#0A1426','#0A1426','#fff','#0A1426','#fff','#0A1426','#0A1426','#fff','#0A1426'];
function manuals(t){const w=L(132,88),gp=L(18,16),x0=(W-9*w-8*gp)/2,base=L(850,1370),hh=L(520,770);
  A(P(t,18.6,18.8)*(1-P(t,21.2,21.4)),()=>{g.fillStyle='#33415A';rr(x0-40,base+4,W-2*x0+80,12,6);g.fill()});
  MAN.forEach((s,i)=>{const h=hh-[0,46,18,60,30,8,52,22,40][i],pop=Math.sin(Math.PI*P(t,19.3+i*.13,19.8+i*.13))*L(38,52),R=[x0+i*(w+gp),base-h-pop,w,h];
    card(t,2,i,R,18.5,21.5,()=>{g.fillStyle=MI[i];A(.35,()=>{g.fillRect(R[0]+18,R[1]+34,w-36,5);g.fillRect(R[0]+18,R[1]+h-40,w-36,5)});g.save();g.translate(R[0]+w/2,R[1]+h/2);g.rotate(-Math.PI/2);txt(s,0,L(17,19),D(600,L(50,54)),MI[i],'center',-1);g.restore()},{fill:MC[i],stroke:null,r:8})})}

// ---- Inspection: the real three-question contract, kept on the issue
const QA=[['Were the acceptance criteria met?','Yes'],['Any new bug or regression?','No'],['Does it work?','Yes']];
function inspection(t){const R=L([360,290,1200,570],[70,560,940,800]);card(t,3,0,R,21.5,25,()=>{
    txt('[AGENT #2 — INDEPENDENT REVIEW]',R[0]+L(50,44),R[1]+L(76,84),M(600,L(34,44)),C.sig,'left',L(-.4,-1.2));g.fillStyle=C.line;g.fillRect(R[0],R[1]+L(112,128),R[2],3);
    QA.forEach((q,i)=>{const a=22.25+i*.4,p=out(P(t,a,a+.25)),y=R[1]+L(200+i*96,215+i*168);txt(q[0],R[0]+L(50,44),y,F(500,L(43,51)),C.ink,'left',-1);
      A(p,()=>txt(q[1],L(R[0]+R[2]-50,R[0]+44)+(1-p)*20,V?y+64:y,D(700,L(50,58)),C.sig,L('right','left'),-1))});
    A(P(t,23.55,23.75),()=>{const y=R[1]+R[3]-L(46,56);check(R[0]+L(68,64),y-12,L(34,42),out(P(t,23.55,23.85)),C.amber);txt('The evidence stays on the issue',R[0]+L(104,108),y,F(600,L(34,46)),C.amber,'left',-.8)});
  },{stroke:C.sig})}

// ---- Shipping: two gates open on evidence, the last one waits for a person
const GATES=['Independent review','Required checks','Your approval'],GT=[25.75,26.1,27];
function shipping(t){const a=P(t,25.1,25.35)*(1-P(t,27.8,27.98));if(a<=0)return;
  const g0=i=>L(700+i*330,760+[0,230,480][i]),mv=t<27?lerp(L(330,612),L(1210,1157),io(P(t,25.35,26.55))):lerp(L(1210,1157),L(2150,1700),inn(P(t,27.1,27.75)));
  A(a,()=>{g.strokeStyle='#263550';g.lineWidth=6;g.setLineDash([4,20]);g.lineCap='round';g.beginPath();if(V){g.moveTo(540,560);g.lineTo(540,1240)}else{g.moveTo(230,560);g.lineTo(1700,560)}g.stroke();g.setLineDash([]);
    const S=L([mv-85,475,170,170],[455,mv-65,170,130]),vis=V?1-P(mv,1230,1310):1;
    GATES.forEach((s,i)=>{const o=out(P(t,GT[i],GT[i]+.3)),you=i===2,c=o>0?C.sig:you?C.amber:'#64748B',G=g0(i);g.fillStyle=c;
      if(V){const d=o*150;rr(330-d,G-8,206,16,8);g.fill();rr(544+d,G-8,206,16,8);g.fill();if(!you){check(800+o*0,G-46,38,o,C.sig);}txt(s,540,G-L(0,0)+58,F(600,42),o>0||you?C.ink:C.mute,'center',-.9)}
      else{const d=o*70;rr(G-8,430-d,16,126,8);g.fill();rr(G-8,564+d,16,126,8);g.fill();txt(s,G,812,F(600,33),o>0||you?C.ink:C.mute,'center',-.7);if(!you)check(G,862,40,o,C.sig)}
    });
    A(vis,()=>{box(S,C.sig,null,18);icon(4,S[0]+85,S[1]+S[3]/2-6,105,C.navy)});
    // the button and the hand
    const hit=t>=27,pr=P(t,26.94,27)*(1-P(t,27.04,27.2)),B=L([1240,836,240,68],[0,0,0,0]);
    if(V){const Q=[340,1326,400,88];A(P(t,26.2,26.4),()=>{box(Q,hit?C.ink:C.amber,null,16);txt(hit?'Approved':'Approve',540,Q[1]+59,D(600,48),C.navy,'center',-1)});cur(t,650,1390,pr)}
    else{A(P(t,26.2,26.4),()=>{box(B,hit?C.ink:C.amber,null,12);txt(hit?'Approved':'Approve',B[0]+120,B[1]+46,D(600,36),C.navy,'center',-.6)});cur(t,1435,880,pr)}
  })}
function cur(t,x,y,pr){const c=io(P(t,26.25,26.88));A(P(t,26.25,26.35),()=>{g.save();g.translate(lerp(x+260,x,c),lerp(y+150,y,c)+pr*6);g.scale(L(2.3,3),L(2.3,3));g.beginPath();[[0,0],[0,25],[6,19.5],[10,29],[14.5,27],[10.5,18],[18.5,18]].forEach((p,i)=>i?g.lineTo(...p):g.moveTo(...p));g.closePath();g.fillStyle='#fff';g.strokeStyle=C.navy;g.lineWidth=2;g.lineJoin='round';g.fill();g.stroke();g.restore()})}

// ---- Shape it: settings change, the floor does not; then the agents it installs skills for
const SET=[['Discovery',['implementer judgment','triggers']],['Who accepts a change',['maintainer','team lead']],['Release branch',['none','main']]],AG=['Claude Code','Codex','Copilot','Cursor','Warp'];
function shape(t){
  SET.forEach((s,i)=>{const R=L([260,290+i*112,1400,96],[70,555+i*118,940,102]);card(t,i,i,R,28.02,31.8,()=>{const y=R[1]+L(62,66);txt(s[0],R[0]+36,y,F(500,L(39,43)),C.ink,'left',-.9);
      const a=28.75+i*.25,e=out(P(t,a,a+.28));g.save();g.beginPath();g.rect(R[0]+R[2]-520,R[1]+8,500,R[3]-16);g.clip();txt(s[1][0],R[0]+R[2]-36,y-e*80,M(400,L(33,37)),C.mute,'right');txt(s[1][1],R[0]+R[2]-36,y+(1-e)*80,M(600,L(33,37)),C.sig,'right');g.restore()})});
  const K=L([260,626,1400,96],[70,909,940,102]);card(t,3,3,K,28.02,31.8,()=>{const x=K[0]+56,y=K[1]+K[3]/2;g.strokeStyle=C.amber;g.lineWidth=5;g.beginPath();g.arc(x,y-8,12,Math.PI,0);g.stroke();box([x-18,y-8,36,28],C.amber,null,5);
    txt(L('Core rules stay fixed: no one reviews their own work','No one reviews their own work'),K[0]+98,K[1]+L(61,65),F(600,L(39,43)),C.amber,'left',-.9)},{stroke:C.amber});
  AG.forEach((s,i)=>{const R=V?(i<2?[70+i*480,1080,460,110]:[70+(i-2)*320,1208,300,110]):[260+i*284,770,264,96],l=P(t,30.05+i*.17,30.17+i*.17);card(t,i,i+2,R,28.1,31.8,()=>{if(l)A(l,()=>box(R,C.ink,null));txt(s,R[0]+R[2]/2,R[1]+R[3]/2+14,D(600,L(38,46)),l>.5?C.navy:C.mute,'center',-.8)})});
}
// ---- close
function close(t){if(t<34.4)return;const w=L(1240,1000),h=w/3,y=L(215,660),e=P(t,34.45,35),d=(1-e*e)*L(980,560),sh=t>=35?Math.exp(-(t-35)*14)*Math.sin((t-35)*85)*9:0;
  g.drawImage(logo,0,0,1086,724,W/2-w/2-d,y+sh,w/2,h);g.drawImage(logo,1086,0,1086,724,W/2+d,y+sh,w/2,h);
  const q=P(t,35,35.45);if(q>0&&q<1)A((1-q)*.9,()=>{g.strokeStyle='#fff';g.lineWidth=5;g.lineCap='round';for(let i=2;i<8;i++){const an=-Math.PI*(i+.5)/10,r=lerp(190,360,out(q)),l=46*(1-q),cx=W/2,cy=y+h*.55;g.beginPath();g.moveTo(cx+Math.cos(an)*r,cy+Math.sin(an)*r);g.lineTo(cx+Math.cos(an)*(r+l),cy+Math.sin(an)*(r+l));g.stroke()}});
  head(t,'buildergarage.app',L(760,1130),L(88,106),35.55,99);
  A(P(t,36.2,36.5),()=>{const s='npm install -g @buildergarage/garage',z=L(33,37);g.font=M(400,z);const tw=s.length*z*.6+z*1.6,R=[W/2-tw/2-34,L(806,1190),tw+68,L(74,92)];box(R,C.panel,C.line,14);txt('$',R[0]+34,R[1]+R[3]/2+12,M(600,z),C.sig);txt(s,R[0]+34+z*1.6,R[1]+R[3]/2+12,M(400,z),C.ink)});
  A(P(t,36.7,37),()=>txt('Free and open source',W/2,L(950,1350),F(500,L(34,46)),C.mute,'center',-.5));
}
function story(t){
  g.globalAlpha=1;g.drawImage(grid,0,0);
  const HY=L(205,330),HZ=L(80,100),hy=L(556,930),hz=L(112,164);
  bays(t);
  head(t,'An engineering system|for your project.',HY,L(80,92),8.3,9.6);
  flood(t);
  head(t,'AI agents can|do the work.',hy,L(112,150),-.2,2.8);
  head(t,'Who keeps the|engineering?',hy,L(112,150),3,5.3,{hi:[-3]});
  door(t);
  [['Skills for|the whole job.',10,14.25],['Agents do the work.|People decide.',14.5,18.25],['Manuals for|your stack.',18.5,21.25],['Inspected|independently.',21.5,24.75],['You decide|what ships.',25,27.75],['Shape it to|your project.',28,29.75],['Use the agents|you know.',30,31.55]].forEach(([s,a,b],i)=>head(t,s,HY,HZ,a,b,i===4?{hi:[0]}:{}));
  workbench(t);crew(t);manuals(t);inspection(t);shipping(t);shape(t);
  if(V){head(t,'Build with|AI agents.',720,160,32,34.42,{w:700});head(t,'Keep the|engineering.',1090,160,33,34.45,{w:700,hi:[0,1,2]})}
  else{head(t,'Build with AI agents.',510,122,32,34.42,{w:700});head(t,'Keep the engineering.',650,122,33,34.45,{w:700,hi:[0,1,2]})}
  close(t);
}

// ==== Full edit. The five-bay story keeps its own clock; holds give each bay time to be read,
// and the command-line section is inserted before the tagline.
const HOLDS=[[9.45,1],[14,.5],[17.9,.5],[21.1,1],[24.4,.5],[31.4,1],[31.99,27],[34.2,1]],CLI=[36.5,63.5];
const old=t=>{let o=t;for(const [k,h] of HOLDS){if(o<=k)return o;o=Math.max(k,o-h)}return o};
const TN=['garage init','garage web','garage status','garage history'],TT=[36.5,42,51.5,58,63.5],TW=L(338,226),TX=i=>L(260+i*354,70+i*238);
function tools(t){const a=P(t,36.55,36.85)*(1-P(t,63.05,63.35));A(a,()=>{for(let i=0;i<4;i++){const on=P(t,TT[i],TT[i]+.2)*(1-P(t,TT[i+1]-.1,TT[i+1]+.1));box([TX(i),RY,TW,RH],'#2A3A55',null,5);A(on,()=>box([TX(i),RY,TW,RH],C.sig,null,5));
  if(!V)txt(TN[i],TX(i),RY+50,M(on>.5?600:400,27),on>.5?C.ink:C.mute,'left',-.5);else A(on,()=>{g.font=M(600,38);const w=g.measureText(TN[i]).width;txt(TN[i],Math.min(TX(i),1010-w),RY+66,M(600,38),C.sig,'left',-.5)})}})}
const org=i=>[TX(i)+TW*.2,RY,TW*.6,RH];
function titlebar(R,name,h){g.fillStyle='#0D1930';g.fillRect(R[0],R[1],R[2],h);g.fillStyle=C.line;g.fillRect(R[0],R[1]+h,R[2],2);[C.amber,'#4A5566','#4A5566'].forEach((c,i)=>{g.fillStyle=c;g.beginPath();g.arc(R[0]+L(38,44)+i*L(26,32),R[1]+h/2,L(8,10),0,7);g.fill()});txt(name,R[0]+L(130,156),R[1]+h/2+L(9,11),M(400,L(25,31)),C.mute)}
function cmd(t,s,x,y,a,b,z){if(t<a-.08)return;const n=Math.floor(P(t,a,b)*s.length),cw=z*.6;txt('$',x,y,M(600,z),C.sig);txt(s.slice(0,n),x+cw*2,y,M(600,z),C.ink);if(t<b+.12){g.fillStyle=C.sig;g.fillRect(x+cw*(2+n)+2,y-z*.8,cw*.8,z)}}

// ---- garage init and skills install: real commands, trimmed real output
const INST=['application-implementation-workflow','engineering-discovery-workflow','implementation-knowledge-workflow','implementation-readiness-workflow','independent-implementation-review','integration-pr-review','issue-authoring-workflow','project-spec-workflow','prompt-authoring-workflow','builder-garage-manual-go','builder-garage-manual-react','builder-garage-manual-typescript'];
function setup(t){const R=L([210,280,1500,620],[50,540,980,890]);card(t,0,0,R,36.6,42,()=>{titlebar(R,'your-project',L(62,72));const x=R[0]+L(44,38),z=L(33,38);
  cmd(t,'npm install -g @buildergarage/garage',x,R[1]+L(122,130),37,37.5,z);cmd(t,'garage init',x,R[1]+L(178,192),37.95,38.15,z);A(P(t,38.25,38.35),()=>txt('created .garage/config.yaml',x+z*1.2,R[1]+L(224,240),M(400,L(28,32)),C.sig));
  cmd(t,'garage skills install',x,R[1]+L(290,306),39,39.35,z);
  INST.forEach((s,i)=>{const a=39.55+i*.1,X=x+z*1.2+(V?0:Math.floor(i/6)*700),y=R[1]+L(342+(i%6)*46,360+i*44),p=P(t,a,a+.18),man=i>8;A(p,()=>{check(X+10,y-9,L(24,26),out(p),man?C.amber:C.sig);txt(s,X+L(40,42)+(1-out(p))*16,y,M(400,L(27,31)),man?C.amber:C.soft,'left',-.6)})})},{org:org(0)})}

// ---- garage web: captures of the released v0.9.0 dashboard on a sample project
// camera keys: [time, x, y, width] in page pixels
const CAML=[[42,0,0,1440],[43.6,0,0,1440],[44.2,0,140,800],[45.2,0,140,800],[45.8,490,140,950],[46.5,490,140,950],[46.9,0,0,1440],[47.45,0,0,1440],[47.95,400,130,1040],[48.7,400,130,1040],[49.1,560,330,880],[49.55,560,330,880],[50,280,155,880],[52,280,155,880]];
const CAMV=[[42,0,0,540],[43.2,0,0,540],[44.2,0,335,540],[44.9,0,335,540],[45.8,0,1090,540],[46.4,0,1090,540],[46.95,0,0,540],[47.4,0,0,540],[47.41,0,100,540],[48.7,0,100,540],[48.71,0,360,540],[49.55,0,360,540],[49.56,0,190,540],[52,0,190,540]];
function cam(t){const K=V?CAMV:CAML;let i=0;while(i<K.length-2&&t>=K[i+1][0])i++;return mix(K[i].slice(1),K[i+1].slice(1),io(P(t,K[i][0],K[i+1][0])))}
function dash(t){const R=L([311,185,1298,730],[70,535,940,870]),bar=L(0,0);if(t<41.9||t>51.9)return;
  card(t,1,0,R,42.05,51.5,()=>{const c=cam(t),k=R[2]/c[2],im=t<47.42?'overview':t<48.2?'config':t<(V?48.71:49.55)?'edited':t<49.55?'review':'preview',I=shots[im];
    g.save();g.translate(R[0],R[1]);g.scale(k,k);g.translate(-c[0],-c[1]);g.imageSmoothingQuality='high';g.drawImage(I,0,0,I.width/2,I.height/2);
    if(im==='preview'&&t<49.75)A(1-P(t,49.55,49.75),()=>{const J=shots[V?'review':'edited'];g.drawImage(J,0,0,J.width/2,J.height/2)});
    const ring=(b,a,d)=>A(P(t,a,a+.12)*(1-P(t,a+d,a+d+.2)),()=>{g.strokeStyle='#F2B233';g.lineWidth=3;rr(b[0]-6,b[1]-6,b[2]+12,b[3]+12,10);g.stroke()});
    if(im==='edited')ring(L([867,272,380,42],[29,330,482,42]),48.2,.45);
    // the pointer lives in page coordinates, so it stays on what it presses
    const go=(x0,y0,x,y,a,hit)=>{if(t<a||t>hit+.25)return;const p=io(P(t,a,hit-.05)),pr=P(t,hit-.05,hit)*(1-P(t,hit+.02,hit+.15));A(P(t,a,a+.1)*(1-P(t,hit+.1,hit+.25)),()=>{g.save();g.translate(lerp(x0,x,p),lerp(y0,y,p)+pr*3);const q=L(2.2,2.8)/k;g.scale(q,q);g.beginPath();[[0,0],[0,25],[6,19.5],[10,29],[14.5,27],[10.5,18],[18.5,18]].forEach((p,i)=>i?g.lineTo(...p):g.moveTo(...p));g.closePath();g.fillStyle='#fff';g.strokeStyle=C.navy;g.lineWidth=2;g.lineJoin='round';g.fill();g.stroke();g.restore()})};
    if(V){go(430,300,310,34,46.7,47.4);go(480,560,410,735,48.9,49.55)}else{go(760,320,390,34,46.7,47.4);go(1050,520,1310,703,48.9,49.55)}
    g.restore();box([R[0]+1,R[1]+1,R[2]-2,R[3]-2],null,'#33415A',16,3)},{org:org(1),fill:'#EDF2FA'})}

// ---- garage status: trimmed real output for two of this repository's own issues
function status(t){const R=L([210,280,1500,620],[50,540,980,890]);card(t,2,0,R,51.6,58,()=>{titlebar(R,'builder-garage',L(62,72));const x=R[0]+L(44,38),z=L(33,38),f=L(29,33);
  const row=(lab,s,y,a)=>{const p=out(P(t,a,a+.22)),c=lab.includes('asserted')?C.amber:lab.includes('checked')?C.sig:C.soft;A(p,()=>{const X=x+z*1.2;txt(lab,X,y,M(400,L(29,30)),c,'left',-.3);if(V)txt(s,X,y+44,M(600,f),C.ink,'left',-.6);else txt(s,X+375,y,M(600,f),C.ink,'left',-.4)})};
  cmd(t,'garage status 292',x,R[1]+L(124,130),52,52.35,z);
  row('[GitHub, checked]','issue is closed',R[1]+L(182,190),52.7);
  row('[GitHub, checked]','pull request #294 is merged',R[1]+L(230,286),53);
  row('[GitHub, asserted]','review verdict approved',R[1]+L(278,382),53.3);
  cmd(t,'garage status 270',x,R[1]+L(376,520),54.6,54.95,z);
  row('[GitHub, checked]','issue is open',R[1]+L(434,580),55.3);
  A(P(t,55.9,56.1),()=>{const y=R[1]+L(490,690),h=L(94,150);box([R[0]+L(40,30),y,R[2]-L(80,60),h],'#0D2342',C.sig,12);txt('Next eligible action',R[0]+L(74,62),y+L(59,58),F(600,L(36,40)),C.sig,'left',-.7);txt('Agent #1 implementation',V?R[0]+62:R[0]+R[2]-74,y+L(59,112),M(600,L(33,38)),C.ink,L('right','left'),-.5)});
  },{org:org(2)})}

// ---- garage history: the sample project's events, kept on this computer
const EV=[['issue #18','discovery','complete'],['issue #18','readiness','ready'],['issue #18','implementation','ready'],['issue #18','review','changes-required'],['issue #18','correction','ready'],['issue #18','review','approved'],['PR #21','finalization','merged']];
function hist(t){const R=L([360,280,1200,510],[50,540,980,690]);card(t,3,0,R,58.1,63.35,()=>{titlebar(R,'your-project',L(62,72));const x=R[0]+L(44,38),z=L(33,38);cmd(t,'garage history list',x,R[1]+L(120,132),58.4,58.8,z);
    EV.forEach((e,i)=>{const a=59+i*.22,p=out(P(t,a,a+.22)),y=R[1]+L(178+i*48,206+i*68),am=e[2]==='changes-required',f=L(30,34);A(p,()=>{const X=x+z*L(1.2,0)+(1-p)*24;txt(e[0],X,y,M(400,f),C.mute,'left',-.5);txt(e[1],X+L(270,220),y,M(600,f),C.ink,'left',-.5);txt(e[2],R[0]+R[2]-L(50,38),y,M(600,f),am?C.amber:C.sig,'right',-.8)})})},{org:org(3)});
  const Q=L([360,814,1200,86],[50,1262,980,112]);card(t,3,4,Q,58.1,63.35,()=>{const p=P(t,60.6,60.8),x=Q[0]+58,y=Q[1]+Q[3]/2,c=p>.5?C.amber:C.mute;g.strokeStyle=c;g.lineWidth=5;g.beginPath();g.arc(x,y-8,12,Math.PI,0);g.stroke();box([x-18,y-8,36,28],c,null,5);txt('Stays on your computer. Never sent anywhere.',Q[0]+98,y+L(13,14),F(600,L(37,39)),c,'left',-.9)},{org:org(3),stroke:C.amber})}

function scene(t){
  if(SHORT)return story(t);
  if(t<CLI[0]||t>=CLI[1])return story(old(t));
  g.globalAlpha=1;g.drawImage(grid,0,0);const HY=L(205,330),HZ=L(80,100);
  tools(t);
  head(t,'One tool|sets it up.',HY,HZ,36.55,41.7);
  head(t,'See the|whole project.',L(130,330),L(74,100),42,46.65);head(t,'Preview|every change.',L(130,330),L(74,100),46.95,51.2);
  head(t,'See where|any issue stands.',HY,HZ,51.5,57.7);head(t,'Keep a|private history.',HY,HZ,58,63.05);
  setup(t);dash(t);status(t);hist(t);
}
function draw(f,samples=1){const T=SHORT?f/FPS:old(f/FPS);if(samples>1&&((T>5.3&&T<6.3)||(T>7.7&&T<8.6)||(T>34.4&&T<35.05)))samples=12; // half-frame shutter, averaged; still areas stay pixel-sharp
  for(let i=0;i<samples;i++){scene((f+(samples>1?(i/samples)*.5:0))/FPS);main.globalAlpha=1/(i+1);main.drawImage(buf,0,0)}main.globalAlpha=1}
window.film={fps:FPS,frames:DUR*FPS,draw,ready:(async()=>{await Promise.all(['600 20px Archivo','700 20px Archivo','500 20px Inter','600 20px Inter','400 20px JBM','600 20px JBM'].map(f=>document.fonts.load(f)));const pic=async u=>createImageBitmap(await (await fetch(u)).blob());logo=await pic('logo.png');if(!SHORT)for(const n of ['overview','config','edited','preview',...(V?['review']:[])])shots[n]=await pic(`captures/${V?'v':'l'}-${n}.png`)})()};
if(!location.search.includes('render'))film.ready.then(()=>{const a=new Audio('build/score-'+(SHORT?'garage':'full')+'-vo.wav');let t0;const go=n=>{t0??=n;draw(Math.floor((n-t0)/1000*FPS)%film.frames);requestAnimationFrame(go)};requestAnimationFrame(go);cv.onclick=()=>{a.currentTime=0;a.play();t0=undefined}});
