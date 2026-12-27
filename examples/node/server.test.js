const test = require("node:test");
const assert = require("node:assert");
const { answer } = require("./server.js");

test("answers", () => assert.deepStrictEqual(["/", "/health", "/x"].map((p) => answer(p)[0]), [200, 200, 404]));
