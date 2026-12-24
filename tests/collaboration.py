"""Run from the checkout with Playwright and Chromium. Two clients share a mock revision store."""
import json
from pathlib import Path
from playwright.sync_api import sync_playwright


def test_collaboration():
    data = dict(users=[], rows=[], hidden=[], aliases={}, epoch=0)
    revision = 0
    editing = {}
    errors = []

    def synchronize(host, rev, change, profile, card):
        nonlocal data, revision
        editing[host] = [host, profile, "v0.1.5", str(card)]
        if change:
            if rev != revision:
                return {"error": "База изменилась"}
            data = json.loads(change)
            revision += 1
        return dict(db=dict(Rev=revision, Data=data if not change and rev != revision else None),
                    online=[v for k, v in editing.items() if host != k], version="v0.1.5")

    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path="/usr/bin/chromium")
        pages = []
        for name in ["Администратор", "Сотрудник"]:
            p = browser.new_page(viewport={"width": 1920, "height": 1080})
            pages.append(p)
            p.set_default_timeout(4000)
            p.on("pageerror", lambda e: errors.append(str(e)))
            p.expose_function("exchange", synchronize)
            p.evaluate("""name=>{
                window.native=()=>{};
                window.syncDB=async(id,...args)=>receive(id,await exchange(name,...args))
            }""", name)
            p.set_content(Path("index.html").read_text())
            p.fill("#newName", name)
            p.click("text=Создать профиль")
            p.wait_for_function("()=>uid>0&&!busy")
        a,b = pages

        def sync(page):
            page.wait_for_function("()=>!busy")
            page.evaluate("poll()")

        def save(page):
            page.wait_for_function("()=>!busy")
            page.keyboard.press("Control+Enter")
            page.wait_for_selector("dialog", state="hidden")

        sync(a)
        for i in [1,2]:
            a.click("text=Новая запись")
            a.fill("#enum", str(i))
            a.fill("#efirm","Медицинская компания")
            a.fill("#elpu",f"ГКБ № {i}")
            a.check("#urgent")
            save(a)
        assert a.locator(".urgentRow").count()==2
        a.dblclick("th[data-col=firm] i")
        a.wait_for_function("()=>me().widths?.firm>0")
        a.evaluate("edit(1)")
        a.fill("#elpu","ГКБ")
        a.click("#elpuList .choice:last-child .star")
        a.wait_for_function("()=>me().favorites?.length===1")
        assert "№ 2" in a.inner_text("#elpuList .choice:first-child")
        a.fill("#elpu","Изменено")
        sync(a)
        sync(b)
        b.uncheck("#mine")
        b.evaluate("edit(1)")
        assert "Администратор" in b.inner_text("#presence")
        b.fill("#econtract","К-444")
        save(a)
        save(b)
        assert data["rows"][0]["contract"]=="К-444"
        assert data["rows"][0]["lpu"]=="Изменено"
        sync(a)
        for p in pages:
            p.evaluate("edit(1)")
        a.fill("#econtract","К-111")
        b.fill("#econtract","К-222")
        save(a)
        sync(b)
        messages=[]
        b.once("dialog",lambda x:(messages.append(x.message),x.dismiss()))
        save(b)
        assert messages and data["rows"][0]["contract"]=="К-111"
        sync(a)
        b.evaluate("edit(1)")
        b.fill("#esubject","Проверка")
        a.click(".done >> nth=0")
        a.wait_for_function("()=>!busy")
        sync(b)
        assert "Выгружено" in b.inner_text("#presence")
        b.once("dialog",lambda x:x.accept())
        save(b)
        assert data["rows"][0]["by"] == 1
        assert data["rows"][0]["subject"] == "Проверка"
        sync(a)
        a.click("#full")
        assert a.locator(".uploaded").count()==1 and a.locator(".urgentRow").count()==1
        a.evaluate("stats()")
        assert "Медицинская компания" in a.inner_text("#report")
        a.keyboard.press("Escape")
        a.evaluate("window.native=(k,v)=>window.copied=v;diagnostic()")
        assert "К-111" not in a.evaluate("window.copied")
        assert "Администратор" not in a.evaluate("window.copied")
        a.evaluate("sessions()")
        assert "v0.1.5" in a.inner_text("#panel")
        a.keyboard.press("Escape")
        b.evaluate("edit(2)")
        a.evaluate("change(2,'deleted')")
        a.wait_for_function("()=>!busy")
        sync(b)
        b.keyboard.press("Control+Enter")
        assert "удалена" in b.inner_text("#err")
        assert not errors, errors
        browser.close()


if __name__=="__main__":
    test_collaboration()
