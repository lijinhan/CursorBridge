"""Smoke-test the Vite UI with simulated Wails services. No live providers."""
import os
import re
import shutil
from playwright.sync_api import expect, sync_playwright


BINDINGS = """
const info = {currentTag: "v1.0.1", latestTag: "v1.1.0", hasUpdate: true};
export const ProxyService = {
  GetState: async () => ({running: false, caFingerprint: ""}),
  LoadUserConfig: async () => ({modelAdapters: []}),
  GetCursorSettingsStatus: async () => ({}),
  GetUsageStats: async () => ({
    last7Days: [], perModel: [], totalTokens: 0, totalPromptTokens: 0,
    totalCompletionTokens: 0, conversationCount: 0, turnCount: 0
  }),
};
export const UpdateService = {
  CheckForUpdates: async () => ({available: true, info}),
  DownloadUpdate: async () => {
    await new Promise(resolve => window.finishDownload = resolve);
    return {available: true, info, progress: {percent: 100}};
  },
  GetState: async () => ({available: true, info, downloading: true, progress: {percent: 42}}),
  DismissUpdate: async () => ({available: false}),
};
"""

NOTES = """
const Call = {ByName: async (name, previous, title, text) => {
  const notes = JSON.parse(localStorage.getItem("notes") || "{}");
  if (previous) delete notes[previous];
  if (name.endsWith(".SaveNote")) notes[title] = text;
  localStorage.setItem("notes", JSON.stringify(notes));
  return notes;
}};
"""


def notes_module(route):
    if "type=style" in route.request.url:
        route.continue_()
        return
    response = route.fetch()
    body, count = re.subn(r'import \{ Call \} from "[^"]+";', NOTES, response.text())
    if count != 1:
        raise RuntimeError("Unexpected Vite import for Wails Call")
    route.fulfill(response=response, body=body)


def exercise(page):
    page.set_default_timeout(15000)
    page.route("**/bindings/cursorbridge/internal/bridge/index.ts*", lambda route:
               route.fulfill(content_type="application/javascript", body=BINDINGS))
    page.route("**/src/components/NotesTab.vue*", notes_module)
    page.on("dialog", lambda dialog: dialog.accept())
    page.goto(os.getenv("VITE_TEST_URL", "http://127.0.0.1:5173/"))
    tabs = page.locator(".tab")
    for code, label in [("en", "Overview"), ("ko", "개요"), ("ja", "概要"), ("zh-CN", "总览")]:
        page.select_option(".locale-select", code)
        expect(tabs.first).to_have_text(label)
        page.reload()
        expect(tabs.first).to_have_text(label)
        tabs.nth(2).click()
        expect(page.locator(".stat-card")).to_have_count(4)
        tabs.first.click()
    print("PASS language persistence and statistics")

    banner = page.locator(".update-banner")
    expect(banner).to_contain_text("v1.1.0")
    banner.locator(".btn-ghost").click()
    expect(banner).to_be_hidden()
    page.get_by_text("检查更新", exact=True).click()
    banner.locator(".btn-primary").click()
    expect(banner).to_contain_text("42%")
    page.evaluate("window.finishDownload()")
    expect(banner).to_contain_text("安装并重启")
    print("PASS update check, dismissal, progress and install prompt")

    tabs.nth(3).click()
    notes = page.locator(".notes")
    notes.locator("input").fill("构建")
    notes.locator("textarea").fill("运行测试")
    tabs.first.click()
    tabs.nth(3).click()
    expect(notes.locator("textarea")).to_have_value("运行测试")
    notes.locator("form .btn-primary").click()
    expect(notes.locator("aside .btn-ghost")).to_be_visible()
    page.reload()
    tabs.nth(3).click()
    notes.locator("aside .btn-ghost").click()
    expect(notes.locator("textarea")).to_have_value("运行测试")
    notes.locator("form .btn-ghost").click()
    expect(notes.locator("aside .btn-ghost")).to_have_count(0)
    print("PASS note draft, save, reload and deletion")

    tabs.nth(1).click()
    expect(page.locator(".prov")).to_have_count(8)
    page.locator(".prov").filter(has_text="Gemini").click()
    page.locator(".provider-bar .btn-primary").click()
    expect(page.locator('input[placeholder*="googleapis.com"]')).to_have_value(re.compile(".*googleapis.com.*"))
    key = page.locator("input[type=password]")
    key.fill("test-only")
    page.locator(".prov").filter(has_text="LM Studio").click()
    expect(key).to_have_value("")
    expect(page.locator('input[placeholder*="localhost:1234"]')).to_have_value("http://localhost:1234/v1")
    print("PASS provider switching and credential reset")


if __name__ == "__main__":
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(executable_path=shutil.which("chromium"))
        errors = []
        page = browser.new_page()
        page.on("pageerror", lambda error: errors.append(str(error)))
        exercise(page)
        browser.close()
        if errors:
            raise RuntimeError(errors)
