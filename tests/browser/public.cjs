const assert = require("node:assert/strict");
const { chromium } = require("playwright-core");

async function check() {
  const browser = await chromium.launch({ channel: "chrome" });
  try {
    for (const width of [1280, 390, 320]) {
      const page = await browser.newPage({
        viewport: { width, height: width > 600 ? 800 : 900 },
        colorScheme: "dark",
      });
      const errors = [];
      page.on("pageerror", error => errors.push(error.message));
      const theme = page.getByLabel("Color theme");
      const scheme = () => page.evaluate(() => getComputedStyle(document.documentElement).colorScheme);
      const layout = async () => {
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
        assert.ok(await page.locator("h1").isVisible());
      };
      await page.goto("http://127.0.0.1:8040/");
      await layout();
      assert.equal(await theme.inputValue(), "system");
      assert.equal(await scheme(), "dark");
      await page.keyboard.press("Tab");
      await page.keyboard.press("Tab");
      assert.equal(await theme.evaluate(el => el === document.activeElement), true);
      await page.emulateMedia({ colorScheme: "light" });
      assert.equal(await scheme(), "light");
      await theme.selectOption("dark");
      await page.reload();
      assert.equal(await scheme(), "dark");
      await theme.selectOption("light");
      await page.emulateMedia({ colorScheme: "dark" });
      assert.equal(await scheme(), "light");
      await page.getByRole("link", { name: /Sign in/ }).click();
      await page.waitForURL("**/login");
      await layout();
      assert.equal(await scheme(), "light");
      await theme.selectOption("system");
      assert.equal(await scheme(), "dark");
      assert.equal(await page.evaluate(() => localStorage.getItem("adminport.theme")), null);
      assert.deepEqual(errors, []);
      await page.close();
    }
  } finally {
    await browser.close();
  }
}
check().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
