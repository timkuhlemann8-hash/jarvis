"use strict";
/* Die Lichtform: übereinanderliegende Schleier, gezeichnet auf der Grafikkarte.
   form.state   "idle" | "listening" | "thinking" | "speaking"
   form.voice   Lautstärke von 0 bis 1 (Mikrofon)
   place        der Bereich, in dessen Mitte die Form steht
   form.word(n) ein gesprochenes Wort mit n Buchstaben: Stoß durch die Form */
function createForm(canvas, place) {
  const form = { state: "idle", voice: 0, word: (n) => hit(Math.min(1, 0.45 + n * 0.06)) };
  const calm = matchMedia("(prefers-reduced-motion: reduce)");
  const gl = canvas.getContext("webgl", { antialias: false, alpha: false, powerPreference: "low-power" });
  if (!gl) { document.body.classList.add("nogl"); return form; }

  const frag = `
precision highp float;
uniform vec2 size, mid; uniform float unit, t, spin, level, beat, warm, think; uniform vec4 rings;
float hash(vec3 p){ p=fract(p*vec3(.1031,.1030,.0973)); p+=dot(p,p.yxz+33.33); return fract((p.x+p.y)*p.z); }
float noise(vec3 p){
  vec3 i=floor(p), f=fract(p); f=f*f*f*(f*(f*6.-15.)+10.);
  return mix(mix(mix(hash(i),hash(i+vec3(1,0,0)),f.x),mix(hash(i+vec3(0,1,0)),hash(i+vec3(1,1,0)),f.x),f.y),
             mix(mix(hash(i+vec3(0,0,1)),hash(i+vec3(1,0,1)),f.x),mix(hash(i+vec3(0,1,1)),hash(i+vec3(1,1,1)),f.x),f.y),f.z)*2.-1.;
}
float arc(float r,float R,float w,float px){ return smoothstep(w+px,w-px*.2,abs(r-R)); }
void main(){
  vec2 p=(gl_FragCoord.xy-mid)/unit;
  float r=length(p), px=1.5/unit;
  vec3 ground=vec3(.012,.039,.071);
  vec3 col=ground+vec3(.0,.085,.17)*exp(-r*r*.7)*(.5+level*.9);
  vec3 bone=vec3(.90,.985,1.), red=vec3(.04,.40,.98), rose=vec3(.28,.84,1.), blue=vec3(.02,.10,.40);
  // Messringe: drei Bögen, die gegeneinander laufen, und ein Strichkranz, der die Stimme zeigt.
  float a=atan(p.y,p.x), hud=0.;
  hud+=arc(r,1.36,.0035,px)*step(.18,abs(sin(a*1.5+t*.10)));
  hud+=arc(r,1.27,.011,px)*smoothstep(.80,.82,sin(a-t*.33))*1.3;
  hud+=arc(r,1.27,.011,px)*smoothstep(.90,.92,sin(a*2.+t*.21+1.))*.8;
  hud+=arc(r,1.44,.0035,px)*smoothstep(.2,.22,sin(a-t*.17+think*t*.9))*.8;
  float seg=(a/6.2831853+.5)*120., id=floor(seg), cell=abs(fract(seg)-.5);
  float len=.022+(.02+level*.30)*pow(.5+.5*noise(vec3(cos(id/19.0986)*4.,sin(id/19.0986)*4.,t*(1.1+level*3.))),1.6);
  hud+=smoothstep(.20,.14,cell)*smoothstep(1.08-px,1.08+px,r)*smoothstep(1.08+len+px,1.08+len-px,r)*(.55+level*.9);
  col+=mix(red,rose,.75+level*.25)*hud*(.42+.25*think+.35*level);
  float ring=0.;
  for(int k=0;k<4;k++){
    float age=k==0?rings.x:k==1?rings.y:k==2?rings.z:rings.w;
    float R=.95+age*.8+.05*noise(vec3(p*1.6,age*2.+float(k)));
    ring+=exp(-abs(r-R)*(150.-60.*min(age,1.)))*exp(-age*2.6)*step(0.,age);
  }
  col+=mix(rose,bone,.4)*ring*.5*smoothstep(2.1,1.3,r);
  for(int i=0;i<9;i++){
    float f=1.-float(i)/8.;
    float turn=spin*(.25+f*.75)+f*2.4;
    vec2 d=mat2(cos(turn),-sin(turn),sin(turn),cos(turn))*(p/sqrt(r*r+.012+.02*(1.-f)));
    float slow=noise(vec3(d*(.75+f*.35),t*.16+f*1.9));
    float fine=noise(vec3(d*(1.9+f),t*(.35+level*.5)+f*4.1));
    float push=beat*.13*(.3+.7*f)*noise(vec3(d*3.4,t*1.3+f*2.));
    float R=.17+.66*f+(.20+.05*think)*slow*(.45+f*.55)+fine*(.035+level*.17)*(.35+.65*f)+push+level*.06*f-think*.05;
    float e=R-r;
    float inside=smoothstep(-px,px,e);
    float fold=exp(-max(e,0.)*(5.2-level*1.6));
    float light=.5+.5*dot(p/sqrt(r*r+R*R*.16+.004),normalize(vec2(-.45,.9)));
    light=mix(.25,1.,light*light)*(.75+.25*slow);
    vec3 warmC=mix(red,rose,smoothstep(-.5,.7,slow+fine*.4));
    vec3 c=mix(blue,warmC,smoothstep(.05,.75,light+warm*.45-think*.35+level*.12));
    c=mix(c,bone,smoothstep(.55,1.05,light*.75+f*.22+beat*.18+warm*.1));
    col=mix(col,ground*.6,inside*.34);
    col=mix(col,c*(.35+.85*light+level*.25),inside*fold*.82);
    col+=bone*exp(-abs(e)*90.)*light*(.16+beat*.25)*(.4+f*.6);
  }
  col+=(hash(vec3(gl_FragCoord.xy,fract(t)*61.))-.5)*.022;
  gl_FragColor=vec4(col,1.);
}`;
  const make = (type, src) => { const s = gl.createShader(type); gl.shaderSource(s, src); gl.compileShader(s); gl.attachShader(prog, s); };
  let prog, at;
  function build() {
    prog = gl.createProgram(); at = {};
    make(gl.VERTEX_SHADER, "attribute vec2 v;void main(){gl_Position=vec4(v,0.,1.);}");
    make(gl.FRAGMENT_SHADER, frag);
    gl.linkProgram(prog);
    if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) { document.body.classList.add("nogl"); return false; }
    gl.useProgram(prog);
    gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
    gl.enableVertexAttribArray(0); gl.bindAttribLocation(prog, 0, "v");
    gl.vertexAttribPointer(gl.getAttribLocation(prog, "v"), 2, gl.FLOAT, false, 0, 0);
    for (const n of ["size", "mid", "unit", "t", "spin", "level", "beat", "warm", "think", "rings"]) at[n] = gl.getUniformLocation(prog, n);
    return true;
  }
  if (!build()) return form;
  canvas.addEventListener("webglcontextlost", (e) => e.preventDefault());
  canvas.addEventListener("webglcontextrestored", build);

  let level = 0, beat = 0, kick = 0, warm = 0, think = 0, spin = 0, clock = 20, last = 0, next = 0;
  const rings = [-1, -1, -1, -1];
  function hit(power) {
    kick = Math.max(kick, power);
    if (rings[next] < 0 || rings[next] > 0.5) { rings[next] = 0; next = (next + 1) % 4; }
  }
  let seat = null, wide = 0;
  let quality = Math.min(1.5, devicePixelRatio || 1), slow = 0;
  function draw(now) {
    requestAnimationFrame(draw);
    const gap = now - last;
    if (form.state === "idle" && gap < 30) return; // in Ruhe reicht die halbe Bildrate
    const dt = Math.min(0.06, gap / 1000); last = now;
    // Auf schwachen Grafikkarten lieber gröber als ruckelig.
    slow = gap > 45 && gap < 400 ? slow + 1 : Math.max(0, slow - 0.5);
    if (slow > 20 && quality > 0.6) { quality *= 0.75; slow = 0; }

    const move = calm.matches ? 0.15 : 1, to = (v, goal, speed) => v + (goal - v) * (1 - Math.exp(-dt * speed));
    beat = to(beat, kick, 28); kick *= Math.exp(-dt * 7);
    const goal = { idle: 0.05, listening: 0.2 + form.voice * 0.9, thinking: 0.12, speaking: 0.34 + beat * 0.6 }[form.state];
    level = to(level, goal * (calm.matches ? 0.4 : 1), form.state === "idle" ? 2.5 : 10);
    warm = to(warm, form.state === "listening" ? 1 : 0, 4);
    think = to(think, form.state === "thinking" ? 1 : 0, 4);
    spin += dt * move * (0.05 + think * 1.5 + level * 0.12);
    clock += dt * move * (1 + think * 1.2 + level * 1.4);
    for (let i = 0; i < 4; i++) if (rings[i] >= 0) { rings[i] += dt; if (rings[i] > 2.2 || calm.matches) rings[i] = -1; }

    const box = canvas.getBoundingClientRect(), w = Math.max(1, Math.round(box.width * quality)), h = Math.max(1, Math.round(box.height * quality));
    if (canvas.width !== w || canvas.height !== h) { canvas.width = w; canvas.height = h; gl.viewport(0, 0, w, h); }
    gl.uniform2f(at.size, w, h);
    const at2 = place.getBoundingClientRect(), k = w / box.width;
    // Wächst der Text darunter, macht die Form weich Platz.
    const goalAt = [at2.left + at2.width / 2, at2.top + at2.height / 2, Math.max(40, Math.min(at2.width, at2.height) * 0.335)];
    seat = seat && innerWidth === wide ? seat.map((v, i) => to(v, goalAt[i], 6)) : goalAt; wide = innerWidth;
    gl.uniform2f(at.mid, seat[0] * k, h - seat[1] * k);
    gl.uniform1f(at.unit, seat[2] * k);
    for (const [n, v] of [["t", clock], ["spin", spin], ["level", level], ["beat", beat], ["warm", warm], ["think", think]]) gl.uniform1f(at[n], v);
    gl.uniform4f(at.rings, ...rings);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
  }
  requestAnimationFrame(draw);
  return form;
}
