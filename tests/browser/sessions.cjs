// Loopback-only HTTPS test proxy. A disposable certificate and the temporary
// database user's synthetic login are supplied by the test harness.
const https = require("node:https");
const http = require("node:http");
const fs = require("node:fs");
const assert = require("node:assert/strict");
const { chromium, firefox } = require("playwright-core");

const {
  AP_TEST_PORT: port,
  AP_TEST_EMAIL: email,
  AP_TEST_PASSWORD: password,
} = process.env;
const origin = "https://admin.example.invalid";
const proxy = https.createServer(
  {
    cert: fs.readFileSync("browser.crt"),
    key: fs.readFileSync("browser.key"),
  },
  (req, res) => {
    const headers = { ...req.headers, host: "admin.example.invalid" };
    if (headers.origin === "https://127.0.0.1:" + proxy.address().port)
      headers.origin = origin;
    const forward = http.request(
      {
        hostname: "127.0.0.1",
        port,
        path: req.url,
        method: req.method,
        headers,
      },
      (upstream) => {
        res.writeHead(upstream.statusCode, upstream.headers);
        upstream.pipe(res);
      },
    );
    forward.on("error", () => {
      res.writeHead(502);
      res.end();
    });
    req.pipe(forward);
  },
);

async function check() {
  for (const engine of [chromium, firefox]) {
    const browser = await engine.launch(
      engine === chromium ? { channel: "chrome" } : {},
    );
    try {
      const site = "https://127.0.0.1:" + proxy.address().port;
      for (const width of [390, 1280]) {
        const page = await browser.newPage({
          ignoreHTTPSErrors: true,
          viewport: { width, height: 880 },
          colorScheme: width === 390 ? "dark" : "light",
        });
        page.setDefaultTimeout(10000);
        page.on("response", (res) => {
          if (res.status() >= 400)
            console.error(
              "Unexpected HTTP status",
              res.status(),
              new URL(res.url()).pathname,
            );
        });
        const errors = [];
        page.on("pageerror", (error) => {
          errors.push(error.message);
          console.error(engine.name(), error.message);
        });
        page.on("requestfailed", (request) => {
          console.error(
            engine.name(),
            new URL(request.url()).pathname,
            request.failure()?.errorText,
          );
        });
        await page.goto(site + "/dashboard");
        assert.equal(page.url(), site + "/login");
        await page.getByLabel("Email").fill(email);
        await page.getByLabel("Password").fill(password);
        await page.getByRole("button", { name: "Sign in" }).click();
        await page.waitForURL(site + "/dashboard");
        await page.goto(site + "/");
        assert.equal(page.url(), site + "/dashboard");
        await page.goto(site + "/login");
        assert.equal(page.url(), site + "/dashboard");
        await page
          .getByText(/This device/)
          .first()
          .waitFor();
        await page.getByRole("link", { name: "Sites" }).click();
        await page.waitForURL(site + "/dashboard/sites");
        await page
          .getByRole("heading", { name: "Sites", exact: true })
          .waitFor();
        await page
          .getByRole("button", { name: "Add site", exact: true })
          .click();
        const dialog = page.getByRole("dialog");
        await dialog.getByLabel("Site name").fill("Browser fixture");
        await dialog
          .getByLabel(/HTTPS origins/)
          .fill("https://browser.example");
        await dialog.getByRole("button", { name: "Add site" }).click();
        await page
          .getByRole("article")
          .getByText("Disabled", { exact: true })
          .waitFor();
        await page.getByRole("button", { name: "Edit", exact: true }).click();
        await dialog.getByLabel("Tracking policy").selectOption("consent");
        await dialog.getByRole("button", { name: "Save changes" }).click();
        await page
          .getByRole("article")
          .getByText("With consent", { exact: true })
          .waitFor();
        await dialog.waitFor({ state: "hidden" });
        assert.equal(
          await page.evaluate(
            () => document.documentElement.scrollWidth <= innerWidth,
          ),
          true,
        );
        await page
          .getByRole("button", { name: "Delete Browser fixture" })
          .click();
        await dialog
          .getByRole("button", { name: "Delete permanently" })
          .click();
        await page.getByText("Add your first website").waitFor();
        await page.getByRole("link", { name: "Analytics" }).click();
        await page.getByText(/to see its visitor reports/).waitFor();
        await page.getByRole("link", { name: "Account" }).click();
        await page
          .getByText(/This device/)
          .first()
          .waitFor();
        assert.equal(await page.evaluate(() => document.cookie), "");
        await page.getByLabel("Confirm your password").fill(password);
        await page
          .getByRole("button", { name: "Set up authenticator" })
          .click();
        await page.waitForFunction(
          () => document.querySelector("#setup-qr").naturalWidth === 240,
        );
        assert.equal(
          await page.evaluate(
            () => document.documentElement.scrollWidth <= innerWidth,
          ),
          true,
        );
        await page.getByRole("button", { name: "Sign out everywhere" }).click();
        await page.waitForURL(site + "/login");
        assert.equal((await page.context().cookies()).length, 0);
        await page.goto(site + "/");
        assert.equal(page.url(), site + "/");
        assert.deepEqual(errors, []);
        await page.close();
      }
    } finally {
      await browser.close();
    }
  }
}
proxy.listen(0, "127.0.0.1", () => {
  check()
    .catch((error) => {
      console.error(
        error.message.split("\n")[0],
        error.stack?.split("\n").find((line) => line.includes("sessions.cjs:")),
      );
      process.exitCode = 1;
    })
    .finally(() => proxy.close());
});
