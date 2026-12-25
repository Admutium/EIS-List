"""Run from the repository root with Python Playwright and Chromium."""
from pathlib import Path
from playwright.sync_api import sync_playwright


def test_history():
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path="/usr/bin/chromium")
        page = browser.new_page()
        page.set_default_timeout(3000)
        page.on("dialog", lambda dialog: dialog.accept())
        page.evaluate("""() => {
            window.native = () => {}
            window.syncDB = (id, rev, data) => receive(id, {db:{
                Rev: data ? rev+1 : Math.max(0,rev),
                Data: rev < 0 ? {users:[],rows:[],hidden:[],aliases:{},epoch:0} : null
            }})
        }""")
        page.set_content(Path("index.html").read_text())
        for name in ["Администратор", "Елена Волкова"]:
            page.fill("#newName", name)
            page.click("text=Создать профиль")
            if name == "Администратор":
                page.evaluate("switchUser()")

        for number in ["201", "202"]:
            page.click("text=Новая запись")
            page.fill("#enum", number)
            page.fill("#efirm", "А")
            page.fill("#elpu", "ГКБ № 7")
            page.keyboard.press("Control+Enter")
            page.click("tbody .flat")
            page.click("text=В корзину")
        page.evaluate("delete db.rows[0].deletionLog")  # legacy history
        page.click("#who")
        assert not page.locator("#deletions").count()
        page.evaluate("enter(1)")
        page.check("#mine")
        page.click("#who")
        page.click("button[data-tab=admin]")
        page.click("#deletions")
        assert page.locator("#audit article").count() == 2
        assert "Елена Волкова #2" in page.inner_text("#audit")
        page.fill("#auditSearch", "201")
        assert "Елена Волкова" in page.inner_text("#audit")
        page.click("#audit button")
        assert "Администратор #1" in page.inner_text("#audit")
        assert "Восстановлено" in page.inner_text("#audit")
        page.fill("#auditSearch", "Волкова")
        assert page.locator("#audit article").count() == 2
        page.check("#onlyTrash")
        assert page.locator("#audit article").count() == 1
        assert "202" in page.inner_text("#audit")
        browser.close()


if __name__ == "__main__":
    test_history()
