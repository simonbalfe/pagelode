import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";

const root = resolve(import.meta.dir, "..");
const linkPattern = /\]\(([^)\s]+)\)/g;

function markdownFiles(directory: string): string[] {
  return readdirSync(directory).flatMap((name) => {
    const path = join(directory, name);
    if (statSync(path).isDirectory()) return markdownFiles(path);
    return path.endsWith(".md") ? [path] : [];
  });
}

const errors: string[] = [];
const areaReadmes = ["dashboard", "browser-service", "internal/detect"].map((area) => join(root, area, "README.md"));
const files = [join(root, "README.md"), ...areaReadmes, ...markdownFiles(join(root, "docs")), ...markdownFiles(join(root, ".rulesync"))];
for (const file of files) {
  for (const match of readFileSync(file, "utf8").matchAll(linkPattern)) {
    const target = match[1].split("#")[0];
    if (!target || /^[a-z]+:/i.test(target)) continue;
    if (!existsSync(resolve(dirname(file), target))) errors.push(`${relative(root, file)}: broken link ${match[1]}`);
  }
}

if (errors.length > 0) {
  console.error(errors.join("\n"));
  process.exit(1);
}
console.log(`docs ok: ${files.length} files`);
