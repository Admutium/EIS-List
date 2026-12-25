"""Test long scrolling, updates, delayed transport, tab navigation and column overrides."""
from performance import fixture
from pathlib import Path
from playwright.sync_api import sync_playwright


def run():
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path="/usr/bin/chromium")
        p = browser.new_page(viewport={"width":1920,"height":1080})
        errors = []
        p.on("pageerror",lambda e: errors.append(str(e)))
        p.set_default_timeout(3500)
        js=p.evaluate
        js(fixture,20000)
        js("""()=>{
        window.delay=0;window.fail=false;
        fixture.rows[11111].subject="Длинное описание ".repeat(30);
        fixture.rows[10000].manager="Проверка длинного имени менеджера за пределами экрана";
        window.syncDB=(id,r,change)=>setTimeout(()=>{
          if(change){
            if(fail)return receive(id,{error:'Сеть недоступна'});
            if(r!==revision)return receive(id,{error:'База изменилась'});
            fixture=JSON.parse(change);revision++
          }
          receive(id,{remember:1,db:{Rev:revision,Data:r===revision?null:structuredClone(fixture)},online:[]})
        },delay)
        }""")
        p.set_content(Path("index.html").read_text())
        p.wait_for_selector("tbody tr")
        assert p.locator("[data-save]").count()==5
        p.click("#full")
        assert js("view.items.length===20000 && view.nodes.size<100")
        for scale in [100,75,175]:
            js("z=>{me().scale=z;draw()}",scale)
            for pos in [0,.5,.98,.2,1,0]:
                js("f=>{list.scrollTop=list.scrollHeight*f}",pos)
                p.wait_for_timeout(120)
                state=js("""()=>{
                  const box=list.getBoundingClientRect()
                  const hits=[.25,.75].map(f=>document.elementFromPoint(box.x+50,box.top+f*box.height)?.closest('tr')?.querySelector('[data-save]')?.dataset.save);
                  return [hits,view.start,view.end,list.scrollTop,list.scrollHeight,list.clientHeight]
                }""")
                assert all(state[0]),(pos,scale,state)
                if pos==1: assert state[2]==20000,(scale,state)
                if pos==0: assert state[1]==0,(scale,state)
        js("me().scale=100;draw()")
        assert js("measuredWidth(document.querySelector('th[data-col=manager]'))>300")
        js("list.scrollTop=view.offset[11111]")
        p.wait_for_timeout(150)
        assert p.locator('[data-save="11112"]').count()
        js("window.keep=view.nodes.get(11111);window.y=keep.getBoundingClientRect().top;fixture.rows[11111].comment='Важное';revision++;poll()")
        assert js("keep===view.nodes.get(11111)&&Math.abs(y-keep.getBoundingClientRect().top)<2&&view.nodes.get(11112).title==='Важное'")
        js("settings();window.keep=view.nodes.get(11112);fixture.rows[11111].comment='Второе';revision++;poll()")
        assert js("row(11112).comment==='Второе'&&keep.title==='Важное'")
        p.keyboard.press("Escape")
        p.wait_for_function("()=>view.nodes.get(11112)?.title==='Второе'")
        js("trayVisibility(true);fixture.rows[11111].comment='Третье';revision++;poll()")
        assert js("view.nodes.get(11112).title==='Второе'")
        js("trayVisibility(false)")
        assert js("view.nodes.get(11112).title==='Третье'")
        p.fill("#q","б7")
        p.wait_for_function("()=>view.rows.length<20000")
        assert js("view.rows.every(r=>r.lpu.includes('7'))")
        p.fill("#q","")
        p.select_option("#group","firm")
        p.locator("tr.group").first.click()
        assert js("view.items.length===16005")
        p.locator("tr.group").first.click()
        p.select_option("#group","")
        js("order('num');order('num')")
        assert js("view.items[0].id===20000")
        p.click("#pending")
        js("window.fail=true;toggle(20000)")
        assert not p.locator('[data-save="20000"]').is_disabled()
        js("fail=false;delay=100;toggle(20000)")
        assert js("!!row(20000).by")
        js("delay=0;toggle(20000)")
        assert js("!row(20000).by")
        p.click("#full")
        p.click("button[title='Мини-режим поверх окон']")
        p.set_viewport_size({"width":390,"height":780})
        p.wait_for_timeout(100)
        js("list.scrollTop=list.scrollHeight")
        p.wait_for_timeout(120)
        assert js("view.end===20000 && view.nodes.size<100")
        p.set_viewport_size({"width":1920,"height":1080})
        js("miniMode();settings()")
        for tab, fn in [('admin','stats'),('admin','sessions'),('profile','sessions'),('admin','folderSettings'),('profile','help')]:
            p.click('[data-tab='+tab+']')
            p.locator('#panel button[onclick^="'+fn+'("]:visible').click()
            assert p.locator('#panel [data-back]').is_visible()
            p.keyboard.press('Escape')
            p.wait_for_selector('#prefNav')
            assert js("document.querySelector('#prefNav .active').dataset.tab")==tab
        p.click('.prefHead .flat')
        assert js("!panel.open")
        assert not errors,errors
        browser.close()

if __name__=="__main__":
    run()
