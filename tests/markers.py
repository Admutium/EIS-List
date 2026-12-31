"""UI regression checks. Run with python -B tests/markers.py."""
from pathlib import Path
from playwright.sync_api import sync_playwright
from performance import fixture

with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path='/usr/bin/chromium')
    p = browser.new_page(viewport={'width':960,'height':750})
    p.set_default_timeout(3000)
    errors = []
    p.on('pageerror', lambda error: errors.append(str(error)))
    js = p.evaluate
    js(fixture,1000)
    js("""()=>{
        for (const [i,r] of fixture.rows.slice(-5).entries()) {
            Object.assign(r,{num:['2381','600','45','7','13325'][i],urgent:!i,close:true,
                scan:i%2===0,eisDraft:!i,comment:'Тест',notes:{1:'Личное'}})
        }
        window.syncDB=(id,r,change)=>{
            if(change){fixture=JSON.parse(change);revision++}
            receive(id,{remember:1,db:{Rev:revision,Data:!change&&revision!==r?structuredClone(fixture):null}})
        }
    }""")
    p.set_content(Path("index.html").read_text())
    p.wait_for_selector("tbody tr")
    def aligned(cols):
        state=js("""()=>{
            const nodes=[...list.querySelectorAll('tbody .aligned')]
            const left=selector=>nodes.map(el=>el.querySelector(selector)?.getBoundingClientRect().x)
            return [getComputedStyle(nodes[0]).gridTemplateColumns.split(' ').length,
                left('.mark-close'),left('.ico-chat'),list.scrollWidth,list.clientWidth]
        }""")
        assert state[0]==cols and all(len(set(xs))==1 for xs in state[1:3]),state
        return state
    assert aligned(3)[3:]==[960,960]
    js("meta.online=[['ПК','Коллега','v1','996']];presence()")
    assert js("!!list.querySelector('[data-viewer] svg')")
    aligned(3)
    for w in [1280,1920,960,1280]:
        p.set_viewport_size(dict(width=w,height=800))
        p.wait_for_timeout(80)
        aligned(3 if w<1120 else 6)
    js("settings()")
    p.click('[data-tab=table]')
    p.select_option('#markLayout','two')
    p.select_option('#markSize','24')
    p.uncheck('#visible-scan')
    p.uncheck('#visible-note')
    assert not p.locator('#markSample .mark-scan').count()
    p.keyboard.press('Control+Enter')
    p.wait_for_function('()=>!busy && !panel.open')
    assert js("fixture.users[0].hiddenMarks.join()==='scan,note' && fixture.users[0].markLayout==='two' && !fixture.users[1].hiddenMarks")
    assert js("row(996).scan && row(996).notes[1] && !list.querySelector('.mark-scan,.ico-note')")
    aligned(2)
    js("settings()")
    p.click('#resetTable')
    p.keyboard.press('Control+Enter')
    p.wait_for_function('()=>!busy && !panel.open')
    aligned(6)
    assert js("me().markLayout==='auto' && !me().hiddenMarks.length && me().markSize===20")
    def resize(dx):
        box=p.locator('th[data-col=num] i').bounding_box()
        x,y=box['x']+3,box['y']+7
        p.mouse.move(x,y)
        p.mouse.down()
        p.mouse.move(x+dx,y,steps=6)
        p.mouse.up()
        p.wait_for_function('()=>!busy')
    resize(-95)
    aligned(3)
    resize(145)
    aligned(6)
    for scale in [75,100,125,175]:
        for size in [16,20,24]:
            for layout in ['one','two','auto']:
                js("""params=>{Object.assign(me(),params,{widths:{},copyButtons:true});row(999).num='12345678';draw()}""",
                   dict(scale=scale,markSize=size,markLayout=layout))
                aligned(3 if layout=='two' or layout=='auto' and scale>=125 else 6)
                assert js("""[...list.querySelectorAll('td')].every(td=>td.scrollWidth<=td.clientWidth+1)"""),(scale,size,layout)
    js("Object.assign(me(),{scale:100,hiddenMarks:markerKeys,copyButtons:false});draw()")
    assert not p.locator('#list .recordMarks').count()
    js("Object.assign(me(),{hiddenMarks:[],customColumns:true,columns:['created','firm','manager']});draw()")
    assert p.locator('.actions .aligned').count()==5
    js("me().customColumns=false;me().columns=null;draw();miniMode()")
    assert p.locator('article .aligned').count()==5
    js("miniMode();$('full').click()")
    assert js("list.querySelectorAll('tbody tr').length<100")
    assert not errors,errors
    browser.close()
