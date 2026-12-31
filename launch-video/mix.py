"""Place the narration over score.wav, lower the music under it, write build/score-vo.wav."""
import json, sys, wave, numpy as np
CUT=sys.argv[1] if len(sys.argv)>1 else 'garage'; V=f'build/vo-{CUT}'; S='build/score' if CUT=='first' else f'build/score-{CUT}'
SR=48000
def rd(p):
    w=wave.open(p); return np.frombuffer(w.readframes(w.getnframes()),'<i2').reshape(-1,w.getnchannels())/32768, w.getframerate()
mus,_=rd(S+'.wav'); N=len(mus); vo=np.zeros(N); gate=np.zeros(N)
for i,(t,d) in enumerate(json.load(open(V+'/cues.json'))):
    x,sr=rd(f'{V}/{i:02d}.wav'); x=x[:,0]; n=len(x)*SR//sr
    x=np.fft.irfft(np.fft.rfft(x),n)*n/len(x)                         # 24 -> 48 kHz
    X=np.fft.rfft(x); f=np.fft.rfftfreq(n,1/SR); X*=(f/85)**2/np.sqrt(1+(f/85)**4)*(1+.3*np.exp(-(np.log2(np.maximum(f,1)/3500)**2)))
    x=np.fft.irfft(X,n)
    e=np.sqrt(np.convolve(x**2,np.ones(1440)/1440,'same'))+1e-6; x*=np.minimum(1,(.09/e))**.45  # gentle levelling
    x*=.125/np.sqrt((x[e>.02]**2).mean()); a=int(t*SR); vo[a:a+n]+=x[:N-a]
    gate[max(0,a-int(.10*SR)):a+n+int(.12*SR)]=1
k=np.hanning(int(.22*SR)); g=np.convolve(gate,k/k.sum(),'same')
bed=mus*(10**(-11.5*g/20))[:,None]*.8
out=bed+vo[:,None]; out=np.tanh(out*1.1)/1.1
db=lambda q:20*np.log10(np.sqrt((q**2).mean())+1e-9); m=gate>0
print('voice over music while speaking: %.1f dB'%(db(vo[m])-db(bed.mean(1)[m])))
for i,(t,d) in enumerate(json.load(open(V+'/cues.json'))):
    s=slice(int(t*SR),int((t+d)*SR)); print(i,'%.1f'%(db(vo[s])-db(bed.mean(1)[s])),end='  ')
print('\npeak',round(abs(out).max(),3))
w=wave.open(S+'-vo.wav','wb'); w.setnchannels(2); w.setsampwidth(2); w.setframerate(SR); w.writeframes((np.clip(out,-1,1)*32767).astype('<i2').tobytes()); w.close()
