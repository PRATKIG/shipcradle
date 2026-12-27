const http = require("node:http");

const answer = (path) => (path === "/health" ? [200, "ok"] : path === "/" ? [200, "hello from version 1"] : [404, "not found"]);

if (require.main === module) {
  const server = http.createServer((request, response) => {
    const [status, text] = answer(request.url);
    response.writeHead(status).end(text);
  });
  server.listen(process.env.PORT || 8000);
  process.on("SIGTERM", () => server.close());
}

module.exports = { answer };
