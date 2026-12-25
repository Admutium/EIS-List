"""Exercise the actual UI and mock the Windows bridge and shared journal."""
from pathlib import Path
from playwright.sync_api import sync_playwright


def test_notifications():
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path="/usr/bin/chromium")
        p = browser.new_page(viewport={"width":1920,"height":1080})
        errors = []
        p.on("pageerror", lambda e: errors.append(str(e)))
        p.set_default_timeout(3000)
        js = p.evaluate
        js("""() => {
          window.nativeCalls=[];window.native=(action)=>nativeCalls.push(action)
          window.notices=[]
          window.showNotice=n=>notices.push(n)
          window.loginSettings=()=>({Enabled:false,Tray:true,Delay:30})
          window.setLogin=s=>{window.savedLogin=s;return ""}
          window.revision=1
          window.store={rows:[],users:[{id:1,name:'Admin',scale:100,notify:true},
            {id:2,name:'Other'}],aliases:{},hidden:[]}
          window.appendRow=(extra={})=>{
            const id=store.rows.length+1
            store.rows.push({id,num:String(100+id),day:'2026-01-01',lpu:'ГКБ 7',
              firm:'А',people:[2],notes:{},history:[],author:2,created:Date.now(),...extra})
            revision++
          }
          appendRow()
          window.syncDB=(id,r,change)=>{
            if(change){store=JSON.parse(change);revision++}
            setTimeout(()=>receive(id,{remember:1,draft:JSON.stringify({uid:1,fields:{enum:"999"}}),db:{Rev:revision,
              Data:!change&&revision!==r?structuredClone(store):null}}),1)
          }
        }""")
        p.set_content(Path("index.html").read_text())
        p.wait_for_selector("tbody tr")
        assert "Контракт" in p.inner_text('th[data-col="contract"]')
        js("openNew()")
        assert p.get_by_label("Номер контракта", exact=True).count()==1
        assert "Восстановить черновик" not in p.inner_text("#panel")
        p.fill("#enum","1234")
        p.fill("#econtract","00123")
        p.keyboard.press("Escape")
        js("openNew()")
        assert not p.input_value("#enum") and not p.input_value("#econtract")
        assert js("!nativeCalls.includes('draft')")
        js("dismiss()")
        js("appendRow();poll()")
        assert js("notices.length===0 && row(1).scan===false")
        js("settings()")
        p.click("button[data-tab=startup]")
        p.check("#loginStart")
        p.get_by_text("Применить автозапуск").click()
        assert js("savedLogin")==dict(Enabled=True,Tray=True,Delay=30)
        p.click("button[data-tab=bell]")
        assert not p.is_checked("#alerts")
        p.check("#alerts")
        js("saveForm()")
        p.wait_for_function("()=>!busy")
        assert js("me().alerts && me().blink && me().popup && !me().sound")
        js("appendRow({author:1});poll()")
        assert not js("notices.length")
        js("appendRow({urgent:true,scan:true});appendRow();poll()")
        assert js("notices.length===1 && notices[0].Urgent && alertIDs.length===2")
        js("store.rows[3].by=1;revision++;poll()")
        assert js("!notices.at(-1).Urgent && alertIDs[0]===5")
        js("acknowledge(ticket,true)")
        assert js("activeEdit()===5")
        p.check("#scan")
        p.check("#eisDraft")
        js("appendRow({urgent:true});poll()")
        js("acknowledge(ticket,true)")
        assert js("activeEdit()===5 && flag('scan')")
        js("saveForm()")
        p.wait_for_function("()=>!busy")
        assert js("row(5).scan && row(5).eisDraft && row(5).history.join('').includes('Есть скан')")
        js("edit(5,true)")
        assert not js("flag('scan')||flag('eisDraft')")
        js("dismiss();filters()")
        p.select_option("#fscan","yes")
        p.select_option("#feisDraft","yes")
        js("saveForm()")
        assert p.locator("tbody tr").count()==1
        js("more(5)")
        p.get_by_text("Создан черновик · снять",exact=False).click()
        p.wait_for_function("()=>!busy")
        assert not js("row(5).eisDraft")
        js("store.rows[5].deleted=true;revision++;poll()")
        js("store.rows[5].deleted=false;revision++;poll()")
        assert js("notices.length===3")
        js("appendRow({urgent:true});poll()")
        js("store.rows[6].deleted=true;revision++;poll()")
        assert js("alertIDs.length===0 && !notices.at(-1).Ticket")
        assert not errors, errors
        browser.close()


if __name__ == "__main__":
    test_notifications()
