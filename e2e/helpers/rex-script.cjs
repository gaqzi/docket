// The path of the stand-in rex's script. A CommonJS module, as rex.ts is loaded
// both by Playwright, which gives it no import.meta, and by node --test, as an
// ES module, which gives it no __dirname.
module.exports = require("node:path").resolve(__dirname, "..", "..", "internal", "server", "testdata", "rex");
