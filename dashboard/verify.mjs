import { readdirSync } from "node:fs";
import assert from "node:assert/strict";
assert.deepEqual(readdirSync("../web/ui/dist").sort(), [
  "app.css",
  "app.js",
  "index.html",
]);
