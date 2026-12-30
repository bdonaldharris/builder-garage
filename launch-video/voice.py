"""Speak the narration with Kokoro (Apache 2.0), one trimmed WAV per line, and report the fit.
Each line: start time, latest end, text. Times are on the picture's clock."""
import sys, wave, json, numpy as np
from kokoro_onnx import Kokoro
CUT=sys.argv[1] if len(sys.argv)>1 else 'garage'; VOICE=sys.argv[2] if len(sys.argv)>2 else 'af_heart'
FIRST=[(.25,2.9,'AI agents write code fast.'),
(3.2,5.3,'But did anyone check it?'),
(5.8,7.9,'Builder Garage adds the missing steps.'),
(8.15,10.4,'Understand the system before you change it.'),
(10.75,12.9,'Settle the unknowns first.'),
(13.25,15.4,'Build only what was agreed.'),
(15.65,19.3,"Then a second agent checks the work, and sends back what's wrong."),
(19.65,21.8,'And you decide what ships.'),
(22.2,25.6,'Set it up, right inside your project.'),
(25.9,27.32,'Build with AI agents.'),
(27.38,28.7,'Keep the engineering.'),
(29.6,32.3,'Get started at builder garage dot app.')]
GARAGE=[(.25,2.9,'AI agents can do the work.'),
(3.2,5.9,'But who keeps the engineering?'),
(6.2,9.9,'Builder Garage is an engineering system that lives in your project.'),
(10.1,14.4,'Skills for the whole job, from the first spec, to explaining what was built.'),
(14.65,18.4,'Clear roles. Agents do the work, and people make the decisions.'),
(18.65,21.4,'Manuals for the technologies you build with.'),
(21.65,24.9,'Independent inspection, with the evidence on record.'),
(25.15,27.9,'And shipping stays in human hands.'),
(28.15,31.75,'Shape it to your project. Use the agents you already know.'),
(31.92,33.33,'Build with AI agents.'),
(33.38,34.7,'Keep the engineering.'),
(35.7,38.2,'Get started at builder garage dot app.')]
FULL=[(.25,2.9,'AI agents can do the work.'),
(3.2,5.9,'But who keeps the engineering?'),
(6.2,10.6,'Builder Garage is an engineering system that lives in your project.'),
(11.1,15.7,'Skills for the whole job, from the first spec, to explaining what was built.'),
(16.15,20.2,'Clear roles. Agents do the work, and people make the decisions.'),
(20.65,24.2,'Manuals for the technologies you build with.'),
(24.65,28.2,'Independent inspection, with the evidence on record.'),
(28.65,31.3,'And shipping stays in human hands.'),
(31.65,36.2,'Shape it to your project. Use the agents you already know.'),
(36.8,41.8,'One command-line tool sets it up: your choices, your skills, and your manuals.'),
(42.3,46.7,'See your whole project in a local dashboard, on your own machine.'),
(47.1,51.3,'Change a setting, and preview it before anything is saved.'),
(51.8,57.8,'Ask where any issue stands. Garage reads the records on GitHub, and shows what can happen next.'),
(58.3,63.2,'And keep a history of the work, private to your computer.'),
(63.65,65.25,'Build with AI agents.'),
(65.35,67.2,'Keep the engineering.'),
(68.2,71.0,'Get started at builder garage dot app.')]
CUTS={'first':FIRST,'garage':GARAGE,'full':FULL}
def trim(x,sr):
    e=np.convolve(abs(x),np.ones(240)/240,'same'); i=np.where(e>.006)[0]; a=max(0,i[0]-int(.02*sr)); b=min(len(x),i[-1]+int(.07*sr))
    x=x[a:b].copy(); n=int(.008*sr); x[:n]*=np.linspace(0,1,n); x[-n:]*=np.linspace(1,0,n); return x
if __name__=='__main__':
    k=Kokoro('models/kokoro-v1.0.fp16.onnx','models/voices-v1.0.bin'); cues=[]; import os; os.makedirs(f'build/vo-{CUT}',exist_ok=True)
    for i,(a,b,s) in enumerate(CUTS[CUT]):
        sp=1.0
        while True:
            x,sr=k.create(s,voice=VOICE,speed=sp,lang='en-us'); x=trim(np.asarray(x,dtype=float),sr); d=len(x)/sr
            if d<=b-a or sp>=1.25: break
            sp=round(sp+.05,2)
        x/=abs(x).max()/.9
        w=wave.open(f'build/vo-{CUT}/{i:02d}.wav','wb'); w.setnchannels(1); w.setsampwidth(2); w.setframerate(sr); w.writeframes((x*32767).astype('<i2').tobytes()); w.close()
        cues.append((a,d)); print(f'{i:02d} {a:5.2f}-{a+d:5.2f} limit {b:5.2f} speed {sp} {"OK" if d<=b-a else "LONG"}  {s}')
    json.dump(cues,open(f'build/vo-{CUT}/cues.json','w'))
