// #0771: the entry chunk must not statically import the guide catalog. When
// one eager module (router.ts, pageTitle.ts, routeViews.ts, GuidesIndex or
// WorkshopDetail) imported lib/guides.ts, the whole of guides.json rode in
// the entry: about 10.7 KB gzipped, and +213 B on every page per added guide.
// The entry reads slugs from guideSlugs.ts instead. This walks main.ts's
// static import graph (type-only imports and dynamic import() excluded) and
// asserts the catalog is not in it.
import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const WEB = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..');

// `import x from 'spec'`, `import { a,\n b } from 'spec'`, `export … from 'spec'`,
// and bare `import 'spec'`. Statements starting `import type` are skipped below.
const STATIC_IMPORT = /(?:^|[;\n])\s*(import|export)\s+(type\s+)?(?:[^'";]*?\sfrom\s+)?['"]([^'"]+)['"]/g;

function readable(path: string): boolean {
  try {
    readFileSync(path, 'utf-8');
    return true;
  } catch {
    return false; // missing, or a directory
  }
}

function resolveSpec(from: string, spec: string): string | null {
  const base = resolve(dirname(from), spec);
  for (const p of [base, base + '.ts', base + '.svelte', base + '.js']) {
    if (readable(p)) return p;
  }
  return null;
}

function staticGraph(entry: string): Set<string> {
  const seen = new Set<string>();
  const queue = [entry];
  while (queue.length > 0) {
    const file = queue.pop()!;
    if (seen.has(file)) continue;
    seen.add(file);
    if (file.endsWith('.json')) continue;
    const src = readFileSync(file, 'utf-8');
    for (const m of src.matchAll(STATIC_IMPORT)) {
      if (m[2]) continue; // import type / export type
      const spec = m[3];
      if (!spec.startsWith('.')) continue;
      const target = resolveSpec(file, spec);
      if (target) queue.push(target);
    }
  }
  return new Set([...seen].map((f) => relative(WEB, f).split('\\').join('/')));
}

describe('entry chunk and the guide catalog (#0771)', () => {
  it('the entry chunk does not statically import the guide catalog (#0771)', () => {
    const graph = staticGraph(join(WEB, 'src', 'main.ts'));
    // The walk must have found something, or the absence checks prove nothing.
    for (const must of ['src/App.svelte', 'src/lib/router.ts', 'src/lib/guideSlugs.ts']) {
      expect(graph, `expected ${must} in the entry's static graph`).toContain(must);
    }
    for (const banned of ['src/lib/guides.ts', 'src/content/guides/guides.json', 'src/lib/topics/topics.ts']) {
      expect(graph, `${banned} is statically reachable from main.ts`).not.toContain(banned);
    }
  });
});
