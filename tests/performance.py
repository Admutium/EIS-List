"""Read-only UI benchmark: python tests/performance.py index.html > results.jsonl"""
from pathlib import Path
from statistics import median
import json
import sys
from playwright.sync_api import sync_playwright

fixture="""n=>{
 window.native=()=>{};window.setInterval=()=>0;
 window.loginSettings=()=>({Tray:true,Delay:30})
 const users=Array.from({length:5},(_,i)=>({id:i+1,name:'Сотрудник '+i,scale:100,mine:false}));
 const rows=Array.from({length:n},(_,i)=>({id:i+1,num:String(1000+i),created:1700000000000+i*60000,day:'2026-01-01',firm:'АБВГД'[i%5],lpu:'ГКБ № '+(1+i*31%70),contract:String(13000+i),manager:'Менеджер '+(i%4),subject:'Поставка расходных материалов',people:[2,1],author:2,by:i<n-5?1:0,when:i<n-5?1700001000000+i*60000:0,urgent:i%7===0,scan:i%3===0,close:i%19===0,eisDraft:false,comment:i%4?'':'Проверить комплект',notes:{},history:['Создание записи сотрудником','Редактирование записи','Выгрузка документа']}))
 window.fixture={users,rows,hidden:[],aliases:{},epoch:0}
 window.revision=1;window.syncDB=(id,r)=>receive(id,{remember:1,db:{Rev:revision,Data:r===revision?null:structuredClone(fixture)},online:[]})
}"""

def run(browser,html,n,rate):
    page=browser.new_page(viewport={'width':1920,'height':1080})
    page.on('pageerror',lambda e: print(e,file=sys.stderr))
    js=page.evaluate
    js(fixture,n)
    page.set_content(html)
    page.wait_for_selector("tbody tr")
    c=page.context.new_cdp_session(page)
    c.send("Emulation.setCPUThrottlingRate",{"rate":rate})
    data=dict(size=n,rate=rate)
    def measure(name,cmd,reps=5,setup=''):
        result=js("""async()=>{let samples=[];for(let i=0;i<%d;i++){
        %s;document.body.offsetHeight;await new Promise(requestAnimationFrame);
        const t=performance.now();%s;document.body.offsetHeight;
        samples.push(+(performance.now()-t).toFixed(2))}return samples}"""%(reps,setup,cmd))
        data[name]=median(result)
    measure('open5','settings()',setup='$("panel").close()')
    js('$("panel").close()')
    reps=5 if n<=1000 else 3 if n<=5000 else 1
    measure('full',"$('full').click()",reps,"$('pending').click()")
    data['rendered']=js("document.querySelectorAll('tbody tr').length")
    measure('sort',"order('lpu')",reps)
    measure('search',"""$('q').value='г';draw()""",reps)
    js("$('q').value=''")
    measure('openFull','settings()',reps,'$("panel").close()')
    measure('tab',"""document.querySelector('[data-tab='+(['table','appearance','profile','books','admin'][i])+']').click()""")
    measure('syncBehind','fixture.rows[0].comment=String(i);revision++;await poll()',reps)
    js('$("panel").close()')
    page.wait_for_timeout(200)
    measure('sync','fixture.rows[0].comment=String(i);revision++;await poll()',reps)
    print(json.dumps(data),flush=True)
    page.close()

if __name__=="__main__":
    with sync_playwright() as pw:
        browser=pw.chromium.launch(executable_path='/usr/bin/chromium')
        for n,rate in [(n,1) for n in (100,500,1000,3000,5000,10000,20000)]+[(1000,r) for r in (2,4,6)]:
            run(browser,Path(sys.argv[1]).read_text(),n,rate)
        browser.close()
