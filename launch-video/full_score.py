"""Original score and effects, synthesised from scratch for the full 71.5 s film (garage.js). Effects of the shared story are written on its old clock and moved by new() (120 BPM)."""
import numpy as np, wave
SR=48000; D=71.5; N=int(SR*D); rng=np.random.default_rng(7)
def bus(): return np.zeros((N,2))
mus,fx,drm=bus(),bus(),bus()
def put(b,t,x,g=1,pan=0):
    i=int(round(t*SR)); 
    if i<0 or i>=N: return
    x=x[:N-i]; a=(pan+1)*np.pi/4; b[i:i+len(x),0]+=x*g*np.cos(a)*1.414; b[i:i+len(x),1]+=x*g*np.sin(a)*1.414
def T(d): return np.arange(int(d*SR))/SR
def filt(x,lo=None,hi=None):
    X=np.fft.rfft(x,2*len(x)); f=np.fft.rfftfreq(2*len(x),1/SR)
    if hi: X/=np.sqrt(1+(f/hi)**4)
    if lo: X*=(f/lo)**2/np.sqrt(1+(f/lo)**4)
    return np.fft.irfft(X)[:len(x)]
hz=lambda m:440*2**((m-69)/12)
def fade(x,a=.003,r=.01):
    n,m=int(a*SR),int(r*SR); x=x.copy(); x[:n]*=np.linspace(0,1,n); x[-m:]*=np.linspace(1,0,m); return x
def pluck(m,d=.5,br=5):
    t=T(d); f=hz(m); return fade(sum(np.sin(2*np.pi*f*k*t+k)*np.exp(-t*(5+br*k*.8))/k for k in range(1,8)),.002)
def pad(ms,d,cut=1400):
    t=T(d); x=np.zeros((2,len(t)))
    for m in ms:
        for c in (0,1):
            for det in (-.07,.06): 
                f=hz(m+det*(1+.4*c)); x[c]+=sum(np.sin(2*np.pi*f*k*t+rng.random()*6)/k for k in range(1,9))
    e=np.minimum(1,t/.25)*np.minimum(1,(d-t)/.35); return np.stack([filt(q,hi=cut)*e for q in x],1)
def addpad(t,ms,d,g,cut=1400):
    p=pad(ms,d,cut); i=int(t*SR); p=p[:N-i]; mus[i:i+len(p)]+=p*g
def bass(m,d): t=T(d); f=hz(m); return fade(np.tanh(1.6*(np.sin(2*np.pi*f*t)+.35*np.sin(4*np.pi*f*t)))*np.exp(-t*2.2),.005,.03)
def kick(): t=T(.32); return fade(np.sin(2*np.pi*(48*t+9*(1-np.exp(-t*28))/1))*np.exp(-t*11),.001)
def noise(d): return rng.standard_normal(int(d*SR))
def hat(d=.05): return fade(filt(noise(d+.02),lo=7500)*np.exp(-T(d+.02)*70),.001)
def clap(): return fade(filt(noise(.2),lo=1100,hi=6000)*np.exp(-T(.2)*24),.001)
def key(): x=filt(noise(.03),lo=1800,hi=7000)*np.exp(-T(.03)*190); return fade(x+.4*np.sin(2*np.pi*(190+rng.random()*60)*T(.03))*np.exp(-T(.03)*130),.0005)
def whoosh(d,peak=.7,lo=300,hi=3500):
    t=T(d); p=t/d; e=np.where(p<peak,(p/peak)**2.5,((1-p)/(1-peak))**1.6); return filt(noise(d),lo=lo,hi=hi)*e
def tick(f=1900): t=T(.09); return fade((np.sin(2*np.pi*f*t)+.5*np.sin(2*np.pi*f*1.5*t))*np.exp(-t*55),.001)
def thud(f=62,d=.5): t=T(d); return fade(np.sin(2*np.pi*(f*t+5*(1-np.exp(-t*30))))*np.exp(-t*8),.001)
def metal(d=1.4):
    t=T(d); return fade(sum(a*np.sin(2*np.pi*f*t+f)*np.exp(-t*r) for f,a,r in [(523,1,5),(1187,.7,7),(1866,.5,9),(2790,.35,13),(4210,.25,18)])+filt(noise(d),lo=2500)*np.exp(-t*60)*.8,.0005)
HOLDS=[(9.45,1),(14,.5),(17.9,.5),(21.1,1),(24.4,.5),(31.4,1),(31.99,27),(34.2,1)]
new=lambda o:o+sum(h for a,h in HOLDS if a<o)
# --- music
CH={'Dm':(38,[62,65,69,72]),'Bb':(34,[62,65,70,74]),'F':(41,[60,65,69,72]),'C':(36,[60,64,67,74]),'Gm':(43,[62,67,70,74]),'Am':(45,[60,64,69,76])}
addpad(0,[50,57],3,.03,900)
for i in range(12): put(mus,i*.25,pluck([62,69,74,69][i%4],.3),.05+.004*i,(-1)**i*.3)
put(fx,3,thud(50,.9),.32); addpad(3.05,[38,50],2.8,.022,500)
# one phrase per scene: (start, end, chords)
SC=[(6,8,['Dm']),(8,11,['Bb']),(11,16,['F','C','Dm']),(16,20.5,['Dm','Bb']),(20.5,24.5,['F','C']),(24.5,28.5,['Gm','Dm']),(28.5,31.5,['C','F']),(31.5,36.5,['Bb','F','C']),
    (36.5,42,['Dm','Bb','F']),(42,47,['F','Am']),(47,51.5,['Bb','C']),(51.5,58,['Gm','Dm','C']),(58,63.5,['Bb','F','C']),(63.5,65,['Dm']),(65,66,['Bb']),(66,67.4,['C'])]
for a,b,cs in SC:
    n=int(round((b-a)*2)); cuts=[int(round(n*i/len(cs)/2))*2 for i in range(len(cs))]+[n]
    quiet=a>=63.5; thin=42<=a<47 or a>=58
    for c,u,v2 in zip(cs,cuts,cuts[1:]):
        t0=a+u/2; d=(v2-u)/2; r,v=CH[c]
        addpad(t0,v,d+.3,.026 if quiet else .019,1700)
        if quiet: put(mus,t0,bass(r,.9),.2); continue
        for k in range(int(round(d*4))):
            if a>=8 and k%8 in (0,3,6): put(mus,t0+k*.25,bass(r,.34),.2 if not thin else .13)
            pat=[0,2,1,3,2,1,3,2] if a<36.5 or a>=51.5 else [0,1,2,3,0,2,3,1]
            put(mus,t0+k*.25,pluck(v[pat[k%8]]+12,.45,7 if a<16 or thin else 4),.055 if a>=8 else .035,[-.45,.45][k%2])
beat=lambda t: 9<=t<63.5 and not 30<=t<30.5 and not 41<=t<42 and not 62.5<=t      # rests before the gate, the dashboard and the close
full=lambda t: t>=11 and not 42<=t<44
for b in range(18,127):
    t=b*.5
    if not beat(t): continue
    if full(t) or b%2==0: put(drm,t,kick(),.27)
    if t>=16 and b%2 and full(t): put(drm,t,clap(),.16)
    if full(t):
        put(drm,t+.25,hat(),.085,.2)
        if 20.5<=t<36.5 or 47<=t<58: put(drm,t+.125,hat(),.035,-.3); put(drm,t+.375,hat(),.035,-.3)
addpad(67.5,[53,60,65,69,72],4,.024,2400); put(mus,67.5,bass(41,2.4),.34)
for i,m in enumerate([77,81,84,89]): put(mus,68+i*.25,pluck(m,1.4,3),.06,[-.4,.4,-.2,.2][i])
# --- effects at picture contacts
pf=lambda t,x,g=1,pan=0: put(fx,new(t),x,g,pan)
t=.08
while t<2.95: pf(t,key(),.10+.05*t/3,rng.uniform(-.7,.7)); t+=.085-.05*(t/3)
pf(5.2,whoosh(.85,.8),.16); pf(6.02,thud(46,.8),.34); pf(6.02,metal(.7),.05)
for i in range(11): pf(7.78+i*.07,key(),.13+.02*(i%2),-.3+.06*i)          # slats over the track
pf(7.75,whoosh(.9,.55,120,1600),.2)
for i in range(5): pf(8.38+i*.12,tick(900+i*130),.08,-.6+.3*i)
for a in (9.6,14.3,18.3,21.3,24.8,27.85,31.65): pf(a,whoosh(.5,.6,400,4000),.055)
for i in range(9): pf(11.76+i*.2,tick([1175,1397,1568,1760,2093][i%5]),.07,-.4+.1*i)
for i in range(6): pf(15.72+i*.1,tick(1175+i*90),.06,-.5+.2*i)
pf(16.35,whoosh(.6,.7,900,5000),.05); 
for m in (74,77,81): pf(17.12,pluck(m,.8,3),.05)
for i in range(9): pf(19.5+i*.13,pluck([62,65,69,72,74,77,81,84,86][i],.4,6),.06,-.5+.125*i)
for i in range(3): pf(22.27+i*.4,tick([1397,1760,2093][i]),.12,.3)
pf(23.58,key(),.3); 
for i,a in enumerate((25.75,26.1)): pf(a,tick(1397+i*363),.11,-.3+.3*i); pf(a,whoosh(.3,.3,300,2500),.06)
pf(26.97,key(),.5,.3); pf(27,thud(70,.4),.26)
for m in (77,81,84): pf(27.02,pluck(m,1,3),.06)
for i in range(3): pf(28.8+i*.25,tick(1175+i*200),.08,.4)
for i in range(5): pf(30.08+i*.17,tick([1397,1568,1760,2093,2349][i]),.08,-.5+.25*i)
pf(34.35,whoosh(.68,.93,250,5000),.26); pf(35,metal(),.17); pf(35,thud(48,1),.46); pf(35.03,key(),.4)
# command-line section, already on the film's clock
for a in (36.45,41.75,51.25,57.75,63.05): put(fx,a,whoosh(.5,.6,400,4000),.055)
for a,b,n in ((37,37.5,11),(37.95,38.15,4),(39,39.35,7),(52,52.35,6),(54.6,54.95,6),(58.4,58.8,7)):
    for z in np.linspace(a,b,n): put(fx,z,key(),.12,rng.uniform(-.2,.2))
put(fx,38.28,tick(1397),.08)
for i in range(12): put(fx,39.57+i*.1,tick([1175,1397,1568,1760][i%4]+(400 if i>8 else 0)),.05,-.4+.07*i)
for a in (43.6,45.2,46.5): put(fx,a,whoosh(.6,.6,300,2200),.05)
put(fx,47.38,key(),.42,-.3); put(fx,48.2,key(),.25,.2); put(fx,48.26,key(),.22,.2); put(fx,48.32,key(),.22,.2); put(fx,49.53,key(),.45,.3); put(fx,49.56,tick(1568),.09); put(fx,49.62,whoosh(.4,.4,500,3500),.06)
for i,a in enumerate((52.72,53.02,53.32,55.32)): put(fx,a,tick([1175,1397,1760,1175][i]),.08,-.2)
for m in (74,77,81): put(fx,55.95,pluck(m,1,3),.055)
for i in range(7): put(fx,59.02+i*.22,tick([1175,1397,1568,988,1568,1760,2093][i]),.07,-.3+.1*i)
put(fx,60.62,key(),.4); put(fx,60.66,thud(90,.25),.16)
# --- side-chain, short room, master
duck=np.ones(N)
for b in range(18,127):
    t=b*.5
    if beat(t) and (full(t) or b%2==0): i=int(t*SR);k=T(.28);duck[i:i+len(k)]=np.minimum(duck[i:i+len(k)],.55+.45*(k/.28))
mus*=duck[:,None]
L=int(1.3*SR); ir=np.stack([filt(rng.standard_normal(L),lo=250,hi=5200)*np.exp(-T(1.3)*4.6) for _ in (0,1)],1); ir/=np.sqrt((ir**2).sum(0))
def rev(x): n=2*N; return np.fft.irfft(np.fft.rfft(x,n,axis=0)*np.fft.rfft(ir,n,axis=0),n,axis=0)[:N]
mix=mus*1.35+drm+fx+rev(mus*.3+fx*.22+drm*.04)
mix=np.tanh(mix*1.9); mix/=abs(mix).max()/.8
e=np.ones(N); q=int(1.1*SR); e[-q:]=np.cos(np.linspace(0,np.pi/2,q))**2; mix*=e[:,None]
w=wave.open('build/score-full.wav','wb'); w.setnchannels(2); w.setsampwidth(2); w.setframerate(SR); w.writeframes((mix*32767).astype('<i2').tobytes()); w.close()
