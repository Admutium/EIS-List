from performance import fixture
from playwright.sync_api import sync_playwright
from pathlib import Path
with sync_playwright() as pw:
 b=pw.chromium.launch(executable_path='/usr/bin/chromium')
 p=b.new_page(viewport={'width':1280,'height':800})
 errors=[]
 p.on('pageerror',lambda e: errors.append(str(e)))
 js=p.evaluate
 js(fixture,100)
 js("""()=>{fixture.users[0].name='Альберт'; window.events=[];window.windowAction=k=>events.push(k);window.native=(k,v)=>events.push(k+v)}""")
 p.set_content(Path("index.html").read_text())
 p.wait_for_selector("tbody tr")
 p.set_default_timeout(1700)
 def check(w,h,mode):
  p.set_viewport_size(dict(width=w,height=h))
  p.wait_for_timeout(100)
  issue=js("""()=>{let a=[];for(let el of document.querySelectorAll((panel.open?'#panel':'body >')+' .frame > button, '+(panel.open?'#panel':'body >')+' .edge')){
    let r=el.getBoundingClientRect(),x=r.x+r.width/2,y=r.y+r.height/2;
    if(!el.contains(document.elementFromPoint(x,y)))a.push([el.dataset,x,y]);
  }return [a,document.body.scrollWidth,innerWidth,document.querySelector("main").clientHeight]}""")
  assert not issue[0] and issue[3]>=60, (w,h,mode,issue)
  if (mode,w) in [('normal',1280),('mini',390),('prefs',1024),('edit',800)]:Path('/tmp/frame-'+mode+'.png').write_bytes(p.screenshot())

 check(1280,800,'normal')
 assert not errors,errors
 for k in ['minimize','maximize','close']:p.click('body > .frame [data-win='+k+']')
 p.dblclick('header .grow')
 p.mouse.move(405,22)
 p.mouse.down()
 p.mouse.move(420,25)
 p.mouse.up()
 for x,y in [(2,2),(1278,2),(2,797),(1278,797),(600,2),(600,798),(2,300),(1279,300)]:p.mouse.click(x,y)
 assert js('events.slice(-13)') == 'minimize maximize close maximize move nw ne sw se n s w e'.split()
 js('frameState(true)')
 assert p.locator('.edge:visible').count()==0
 assert p.get_by_title('Восстановить',exact=True).count()==1
 js('frameState(false)')
 p.keyboard.press('Control+q')
 assert js('events.at(-1)')=='quit'
 js("settings()")
 check(1024,710,'prefs')
 js('dismiss();edit()')
 check(800,600,'edit')
 js('dismiss();miniMode()')
 check(390,750,'mini')
 p.click('#miniToggle')
 assert js("!mini && events.includes('minitrue') && events.includes('minifalse')")
 for scale in [75,100,125,175]:
  js('s=>{me().scale=s;draw()}',scale)
  for w,h in [(620,460),(800,600),(1280,800),(1920,1080)]:
   check(w,h,'scale'+str(scale))
  js('miniMode()')
  check(350,420,'small')
  js('miniMode()')
 js("me().light=true;draw()")
 check(1280,800,'light')
 js("me().scale=100;draw()")
 check(1280,800,'light')
 Path('/tmp/frame-light.png').write_bytes(p.screenshot())
 assert not errors,errors
 b.close()
