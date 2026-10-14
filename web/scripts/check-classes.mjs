import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";

const rules = [
  {
    pattern:
      /(?<![\w-])(?:-?m[lr]|p[lr]|left|right|border-[lr]|rounded-[lr]|rounded-[tb][lr])-[\w[\].%/-]+/g,
    why: "use logical utilities (ms/me/ps/pe/start/end) so right-to-left works",
  },
  { pattern: /(?<![\w-])text-(?:left|right)(?![\w-])/g, why: "use text-start or text-end" },
  {
    pattern: /(?<![\w-])font-(?:bold|extrabold|black)(?![\w-])/g,
    why: "weights are 400/500/600 only",
  },
];

const root = new URL("../src", import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, "$1");
const files = [];
const walk = (dir) => {
  for (const name of readdirSync(dir)) {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) walk(path);
    else if (/\.tsx?$/.test(name) && !name.endsWith(".gen.ts") && !name.endsWith(".d.ts"))
      files.push(path);
  }
};
walk(root);

let failures = 0;
for (const file of files) {
  const lines = readFileSync(file, "utf8").split("\n");
  lines.forEach((line, i) => {
    for (const { pattern, why } of rules) {
      for (const match of line.matchAll(pattern)) {
        failures++;
        process.stderr.write(`${relative(root, file)}:${i + 1}  ${match[0]}  — ${why}\n`);
      }
    }
  });
}
if (failures > 0) process.exit(1);
