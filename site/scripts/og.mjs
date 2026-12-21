// Writes public/og.png (1200x630), the link preview image: the hero's piece field with the headline.
// Run from site/ with CHROMIUM set: node scripts/og.mjs
import { writeFileSync, readFileSync } from 'node:fs';
import { chromium } from 'playwright-core';
import { B4, HEADLINE, seeded, SEED } from '../src/lib/hero-art.mjs';

const root = new URL('..', import.meta.url);
const font = readFileSync(new URL('node_modules/@fontsource-variable/azeret-mono/files/azeret-mono-latin-wght-normal.woff2', root)).toString('base64');
const mono = readFileSync(new URL('public/fonts/jetbrains-mono-2.304/JetBrainsMono-Regular.woff2', root)).toString('base64');

const page = `<style>
@font-face{font-family:A;font-weight:100 900;src:url(data:font/woff2;base64,${font}) format('woff2')}
@font-face{font-family:J;src:url(data:font/woff2;base64,${mono}) format('woff2')}
body{margin:0;width:1200px;height:630px;background:#121016;overflow:hidden}
canvas{position:absolute;inset:0}
h1{position:absolute;left:72px;top:186px;margin:0;font:600 84px/1 A;letter-spacing:-.035em;color:#ece9f2}
.mark{position:absolute;left:72px;top:64px;font:700 30px/1 J;color:#ece9f2}
.mark i{color:#8b6cff;font-style:normal}
.sub{position:absolute;left:72px;bottom:64px;font:400 26px/1 J;color:#b8b3c4}
.sub b{color:#8b6cff;font-weight:400}
</style>
<canvas id="c" width="1200" height="630"></canvas>
<div class="mark">lazyaria<i>_</i></div>
<h1>${HEADLINE.join('<br>')}</h1>
<div class="sub"><b>$</b> laria add https://example.org/file.iso</div>
<script>
const B4=${JSON.stringify(B4)}, rng=(${seeded.toString()})(${SEED});
const cx=document.getElementById('c').getContext('2d'), P=12, S=10, cols=100, rows=53;
for(let y=0;y<rows;y++)for(let x=0;x<cols;x++){
  const nx=x/cols, ny=y/rows;
  const d1=Math.hypot((nx-0.97)*1.15,ny-1.08), d2=Math.hypot((nx-1.05)*1.5,ny+0.05);
  let v=1.25*Math.pow(Math.max(0,1-d1/0.8),1.7)+0.5*Math.pow(Math.max(0,1-d2/0.4),2)+(rng()-0.5)*0.05;
  const th=(B4[(y&3)*4+(x&3)]+0.5)/16;
  const t=v>th?2:v>th*0.45?1:0;
  if((x+y)%2===0){cx.fillStyle='#4c4658';cx.fillRect(x*P+4,y*P+4,2,2);}
  if(t){cx.fillStyle=t===2?'rgb(63,202,134)':'rgb(30,70,60)';if(t===2&&rng()<0.08)cx.fillStyle='#8b6cff';cx.globalAlpha=t===2?0.9:1;cx.fillRect(x*P,y*P,S,S);cx.globalAlpha=1;}
}
const g=cx.createLinearGradient(0,0,720,0);g.addColorStop(0,'rgba(18,16,22,1)');g.addColorStop(.7,'rgba(18,16,22,.92)');g.addColorStop(1,'rgba(18,16,22,0)');
cx.fillStyle=g;cx.fillRect(0,0,720,630);
</script>`;

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM });
try {
  const p = await browser.newPage({ viewport: { width: 1200, height: 630 }, deviceScaleFactor: 1 });
  await p.setContent(page);
  await p.evaluate(() => document.fonts.ready);
  writeFileSync(new URL('public/og.png', root), await p.screenshot());
} finally {
  await browser.close();
}
