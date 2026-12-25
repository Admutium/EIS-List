"""Test delayed sync, concurrent changes and filtered trash actions in Chromium."""
from pathlib import Path
from playwright.sync_api import sync_playwright


def test_queue():
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path="/usr/bin/chromium")
        p = browser.new_page()
        p.set_default_timeout(4000)
        errors = []
        p.on("pageerror", lambda e: errors.append(str(e)))
        p.evaluate("""() => {
          window.native=()=>{}
          const rows=Array.from({length:6},(_,i)=>({id:i+1,num:String(100+i),
            firm:i===5?'Б':'А',lpu:'ГКБ',contract:'123',comment:'hidden',
            people:[1],notes:{1:'mine'},history:[],author:1,created:Date.now()}))
          window.store={rows,users:[{id:1,name:'Admin',scale:100}],aliases:{},hidden:[]}
          window.calls=[];window.revision=1
          window.syncDB=(id,r,change)=>{
            setTimeout(()=>{
              if(change){
                if(r!==revision)return receive(id,{error:'База изменилась'})
                calls.push(change)
                store=JSON.parse(change.replace(/^purge:(backup|skip):/,''))
                revision++
              }
              receive(id,{remember:1,db:{Rev:revision,Data:!change&&revision!==r?structuredClone(store):null}})
            },100)
          }
        }""")
        p.set_content(Path("index.html").read_text())
        p.wait_for_selector("tbody tr")
        p.evaluate("""()=>{poll();toggle(1);toggle(1);toggle(2);toggle(3);
            store.rows[2].by=2;store.rows[2].when=123;revision++}""")
        p.wait_for_function("()=>!busy")
        assert p.evaluate("store.rows.map(t=>t.by||0)") == [1,1,2,0,0,0]
        assert p.evaluate("calls.length")==2
        p.evaluate("""()=>{store.rows[3].by=2;revision++;toggle(4)}""")
        p.wait_for_function("()=>!busy")
        assert p.evaluate("row(4).by")==2
        for i in [3,4,5,6]:
            p.evaluate("i=>change(i,'deleted')", i)
            p.wait_for_function("()=>!busy")
        p.evaluate("deletionHistory('',true)")
        p.fill("#auditSearch", "А")
        p.check("#selectVisible")
        assert p.locator(".trashItem:checked").count()==3
        p.click("#purgeBatch")
        assert p.is_checked("#safetyCopy")
        p.evaluate("store.rows[2].deleted=false;revision++")
        p.click("#confirmBatch")
        p.wait_for_function("()=>!busy")
        assert "отменена" in p.inner_text("#err")
        assert not p.evaluate("store.rows.some(t=>t.purged)")
        p.click("#cancelBatch")
        p.check("#selectVisible")
        p.click("#purgeBatch")
        p.click("#confirmBatch")
        p.wait_for_function("()=>!busy")
        assert p.evaluate("calls.at(-1).startsWith('purge:backup:')")
        assert p.evaluate("store.rows.filter(t=>t.purged).map(t=>t.id)")==[4,5]
        assert p.evaluate("Object.keys(row(4)).sort()")==['deleted','history','id','purged']
        assert p.evaluate("row(6).deleted && row(6).comment==='hidden'")
        p.fill("#auditSearch","")
        p.check("#selectVisible")
        p.click("#restoreBatch")
        p.click("#confirmBatch")
        p.wait_for_function("()=>!busy")
        assert not p.evaluate("row(6).deleted")
        p.check("#auditTab")
        assert p.locator("#audit article:has-text('Удалено окончательно')").count()==2
        assert not errors,errors
        browser.close()


if __name__=="__main__":
    test_queue()
