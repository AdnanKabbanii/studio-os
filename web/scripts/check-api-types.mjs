import { readFileSync } from "node:fs";
import openapiTS, { astToString } from "openapi-typescript";

const spec = new URL("../../openapi.json", import.meta.url);
const committed = new URL("../src/api/schema.d.ts", import.meta.url);

const fresh = astToString(await openapiTS(spec));
const normalize = (s) =>
  s
    .replace(/\r\n/g, "\n")
    .replace(/^\/\*\*[\s\S]*?\*\/\n\n?/, "")
    .trim();

if (normalize(fresh) !== normalize(readFileSync(committed, "utf8"))) {
  process.stderr.write("src/api/schema.d.ts is out of date: run just gen\n");
  process.exit(1);
}
