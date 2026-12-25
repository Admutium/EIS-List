"""Profile administration, stale reviews and staged preferences in the embedded page."""
from pathlib import Path
from playwright.sync_api import sync_playwright


def test_profiles():
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path="/usr/bin/chromium")
        p = browser.new_page(viewport={"width": 1280, "height": 800})
        errors = []
        p.on("pageerror", lambda e: errors.append(str(e)))
        p.on("dialog", lambda d: d.accept())
        p.set_default_timeout(3500)
        js = p.evaluate
        js("""() => {
          window.native=()=>{}
          const users=['Администратор','Миронов','М','Лишний'].map((name,i)=>({
            name,id:i+1,scale:i===1?110:100,epoch:0
          }))
          window.store={rows:[{id:1,num:'101',author:3,people:[2,3],firm:'A',
            history:['первое событие'],notes:{2:'один',3:'два'},created:1},
            {id:2,num:'102',deleted:true,by:3,author:2,people:[3],notes:{},history:[]},
            {id:3,deleted:true,purged:{num:'777',events:[{user:3,name:'М'}]},history:[]}],
            users,aliases:{},hidden:[],epoch:0}
          window.calls=[]
          window.revision=1
          window.syncDB=(id,r,change)=>{
            if(change){
              if(revision!==r)return receive(id,{error:'База изменилась'})
              calls.push(change.split(':')[0])
              store=JSON.parse(change.replace(/^(users|merge):/,''))
              revision++
            }
            receive(id,{remember:1,db:{Rev:revision,Data:!change&&revision!==r?structuredClone(store):null}})
          }
        }""")
        p.set_content(Path("index.html").read_text())
        p.wait_for_selector("tbody tr")
        p.click("#who")
        p.click("[data-tab=appearance]")
        p.click("[data-theme=light]")
        p.click("[data-tab=table]")
        p.select_option("#markSize", "24")
        p.click("#fitAll")
        p.click("[data-tab=admin]")
        p.keyboard.press("Control+Enter")
        p.wait_for_function("()=>!busy")
        assert js("me().light && me().markSize===24 && me().widths.num>0")
        p.click("#who")
        p.get_by_text("Пользователи", exact=True).click()
        js("userActions(1)")
        assert not p.locator("#removeProfile,#archiveProfile,#mergeProfile").count()
        js("userActions(3)")
        assert p.is_disabled("#removeProfile")
        p.select_option("#targetUser", "2")
        js("revision++")
        p.click("#mergeProfile")
        p.wait_for_function("()=>!busy")
        assert js("!store.users[2].archived && !calls.includes('merge')")
        js("userActions(3)")
        p.select_option("#targetUser", "2")
        p.click("#mergeProfile")
        p.wait_for_function("()=>!busy")
        assert js("calls.at(-1)==='merge' && store.users[2].mergedInto===2")
        assert js("row(1).author===2 && row(2).by===2 && row(2).deleted")
        assert js("row(1).people.join()==='2' && row(1).history[0]==='первое событие'")
        assert js("row(1).notes[2]==='один\\n\\nдва' && !row(1).notes[3]")
        assert js("row(3).purged.events[0].user===3 && db.users[1].scale===110")
        js("userActions(4)")
        p.click("#archiveProfile")
        p.wait_for_function("()=>!busy")
        assert js("!activeUser(db.users[3])")
        js("userActions(4)")
        p.click("#archiveProfile")
        p.wait_for_function("()=>!busy")
        assert js("activeUser(db.users[3])")
        js("userActions(4)")
        p.click("#removeProfile")
        p.wait_for_function("()=>!busy")
        assert js("db.users[3].removed && db.userHistory.length===4")
        js("switchUser()")
        assert p.locator("#panel button.line").count()==2
        p.fill("#newName","Новый")
        p.click("text=Создать профиль")
        p.wait_for_function("()=>uid===5")
        js("settings()")
        assert not p.locator("[data-tab=admin]").count()
        js("store.users[4].archived=true; revision++; poll()")
        p.wait_for_selector("#newName")
        assert js("uid===0")
        assert not errors, errors
        browser.close()


if __name__ == "__main__":
    test_profiles()
