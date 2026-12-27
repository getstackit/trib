// Puts the library that draws diffs in one file for the page, web/vendor/diffs.js, with the
// licenses of all that is in it beside that. Run it with mise run build:viewer.
import { createHash } from "node:crypto";
import { readFileSync, readdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";
import { bundledLanguagesInfo } from "shiki/langs";

const here = dirname(fileURLToPath(import.meta.url)), out = join(here, "../web/vendor");

// The languages that get colors. All of them would be three times as large. Others are plain text.
const languages = `bash c cpp csharp css diff docker elixir go graphql hcl html ini java javascript json jsonc jsx
  kotlin lua make markdown php proto python ruby rust scala scss sql swift terraform toml tsx typescript xml yaml`.split(/\s+/);
const known = languages.map(id => {
  const info = bundledLanguagesInfo.find(l => l.id === id || l.aliases?.includes(id));
  if (!info) throw new Error(`there is no language ${id}`);
  return info;
});
const loaders = known.flatMap(l => [l.id, ...l.aliases ?? []].map(name => `${JSON.stringify(name)}: () => import("@shikijs/langs/${l.id}")`));

// Code has to be as easy to read as the rest of the page, also where a line was added or cut. So
// colors of a theme that are too close to what is behind them get darker, or lighter in the dark.
const readable = 4.5, behind = { light: ["#ffffff", "#e6f3ea", "#ffe6e3"], dark: ["#191919", "#22372b", "#412322"] };
const parts = color => [1, 3, 5].map(i => parseInt(color.slice(i, i + 2), 16));
const light = color => {
  const [r, g, b] = parts(color).map(v => (v /= 255) <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4);
  return .2126 * r + .7152 * g + .0722 * b;
};
const contrast = (a, b) => (Math.max(light(a), light(b)) + .05) / (Math.min(light(a), light(b)) + .05);
function clear(color, kind) {
  const end = kind === "light" ? 0 : 255;
  for (let share = 0; ; share += .02) {
    const mixed = `#${parts(color).map(v => Math.round(v + (end - v) * share).toString(16).padStart(2, "0")).join("")}`;
    if (behind[kind].every(b => contrast(mixed, b) >= readable)) return mixed;
  }
}
async function themeAt(path) {
  const { default: theme } = await import(path);
  for (const { settings } of theme.tokenColors) if (settings.foreground) settings.foreground = clear(settings.foreground, theme.type);
  return `export default ${JSON.stringify(theme)};`;
}

// What the page never uses isn't in the file: other themes, and what needs WebAssembly, which
// the page's security header forbids.
const left = /^(@pierre\/highlights(\/.*)?|shiki\/(wasm|themes|engine\/oniguruma)|@pierre\/theme\/.*)$/;
const smaller = { name: "smaller", setup(b) {
  b.onResolve({ filter: /^shiki\/langs$/ }, () => ({ path: "languages", namespace: "made" }));
  b.onResolve({ filter: left }, a => /\/pierre-(light|dark)$/.test(a.path) ? null : { path: a.path, namespace: "left-out" });
  b.onResolve({ filter: /collections\/shiki\.js$/ }, () => ({ path: "themes", namespace: "made" }));
  // The page's security header stops styles in HTML, see entry.mjs.
  b.onResolve({ filter: /\/hastToHtml\.js$/ }, a => a.importer.endsWith("/to-html.mjs") ? null : { path: join(here, "to-html.mjs") });
  b.onLoad({ filter: /\/hostTheme\.js$/ }, a => {
    const text = readFileSync(a.path, "utf8"), made = 'document.createElement("style")';
    if (!text.includes(made)) throw new Error(`${a.path} has no ${made} any more`);
    return { contents: text.replace(made, 'document.createElement("template")') };
  });
  b.onLoad({ filter: /\/pierre-(light|dark)\.mjs$/ }, async a => ({ contents: await themeAt(a.path) }));
  b.onLoad({ filter: /^languages$/, namespace: "made" }, () => ({ resolveDir: here, contents: `export const bundledLanguages = {${loaders}};` }));
  b.onLoad({ filter: /^themes$/, namespace: "made" }, () => ({ contents: "export const shikiThemes = [];" }));
  b.onLoad({ filter: /.*/, namespace: "left-out" }, () => ({ contents:
    "const none = () => { throw new Error('left out by build.mjs'); }; export { none as codeToTokens, none as isSupportedLanguage, none as registerLanguages, none as LiveTokenizer, none as createOnigurumaEngine, none as default };" }));
} };

const { metafile } = await build({ entryPoints: [join(here, "entry.mjs")], absWorkingDir: here, bundle: true, format: "esm", target: "es2023", minify: true, legalComments: "none",
  metafile: true, plugins: [smaller], outfile: join(out, "diffs.js"), banner: { js: `// Made by internal/server/viewer from ${madeFrom()}. Licenses are in licenses.txt.` } });

// madeFrom tells whether somebody changed what the file is made of and forgot to make it again. A
// test in internal/server/design does the same.
function madeFrom() {
  const sum = createHash("sha256");
  for (const name of ["build.mjs", "entry.mjs", "package-lock.json", "to-html.mjs"]) sum.update(readFileSync(join(here, name)));
  return sum.digest("hex").slice(0, 16);
}

const [{ inputs }] = Object.values(metafile.outputs);
const used = new Set(Object.entries(inputs).filter(([, i]) => i.bytesInOutput).map(([path]) => path.match(/^(.*node_modules\/(?:@[^/]+\/)?[^/]+)\//)?.[1]).filter(Boolean));
const licenses = [...used].sort().map(path => {
  const { name, version, license } = JSON.parse(readFileSync(join(here, path, "package.json")));
  const files = readdirSync(join(here, path)).filter(f => /^(licen[cs]e|notice)/i.test(f)).sort();
  return `${name} ${version} (${license})\n\n${files.map(f => readFileSync(join(here, path, f), "utf8").trim()).join("\n\n") || "It comes without a license file."}\n`;
});
writeFileSync(join(out, "licenses.txt"), `What diffs.js is made of.\n\n${licenses.join(`\n${"-".repeat(80)}\n\n`)}`);
