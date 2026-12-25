// Writes stories that do nothing but change the viewport size, as fast as they can.
import { mkdirSync, writeFileSync } from 'node:fs';

mkdirSync('src/stress', { recursive: true });
for (let file = 1; file <= 6; file += 1) {
  const stories = Array.from({ length: 8 }, (_, n) => `export const Resize${n}: StoryObj = { play: resize };`).join('\n');
  writeFileSync(
    `src/stress/Stress${file}.stories.tsx`,
    `import type { Meta, StoryObj } from '@storybook/react-vite';
import { page } from 'vitest/browser';
const rows = Array.from({ length: 60 }, (_, n) => n);
const meta = {
  title: 'Stress/${file}',
  render: () => (
    <div className="grid grid-cols-1 gap-2 md:grid-cols-3">
      {rows.map((n) => (
        <button key={n} type="button" className="animate-pulse rounded border p-2 transition-all md:p-4">Row {n} of the stress story</button>
      ))}
    </div>
  ),
} satisfies Meta;
export default meta;
const sizes: [number, number][] = [[390, 844], [768, 1024], [1200, 900], [414, 896]];
const resize = async (): Promise<void> => {
  const end = Date.now() + 7000;
  let n = 0;
  while (Date.now() < end) {
    const [w, h] = sizes[n % sizes.length] ?? [1200, 900];
    await page.viewport(w, h);
    n += 1;
  }
  console.log('resized ' + n);
};
${stories}
`,
  );
}
